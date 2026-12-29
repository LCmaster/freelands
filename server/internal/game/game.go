package game

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/items"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

const (
	defaultTickRateHz         = 20
	defaultInboxBufferSize    = 256
	defaultTickLagWarnPercent = 0.5
	defaultGracePeriod        = 30 * time.Second
)

var ErrLifecycleOverflow = errors.New("game: lifecycle inbox overflow, disconnect could not be admitted")

type Options struct {
	TickRateHz          int
	DataDir             string
	DefaultStage        string
	InboxBufferSize     int
	MaxSessionInboxSize int
	LifecycleInboxSize  int
	TickLagWarnPercent  float64
	ItemStore           character.ItemStore
	CharacterRepo       character.CharacterRepository
	ProgressionStore    character.ProgressionStore
	ProgressionCatalog  *progression.Catalog
	QuestStore          character.QuestStore
	QuestCatalog        *quest.Catalog
	AwardTable          progression.AwardTable
	UnarmedNoviceBase   float64
	UnarmedEliteBase    float64
	Logger              *logger.Logger
}

type proficiencyAwardKey struct {
	actorID    ecs.EntityID
	discipline progression.DisciplineID
	actionID   uuid.UUID
}

const maxTrackedAwardActions = 512

type gameState uint8

const (
	gameStateIdle gameState = iota
	gameStateStarted
	gameStateRunning
	gameStateStopped
)

type tickSystem interface {
	Name() string
	Tick(s *stage.Stage, dt float64)
}

type Game struct {
	dataDir            string
	defaultStage       string
	tickRateHz         int
	tickLagWarnPercent float64
	tick               uint64
	logger             *logger.Logger
	bus                *events.Bus

	stages             map[stage.StageID]*stage.Stage
	defaultStageID     stage.StageID
	respawnStageID     stage.StageID
	items              *item.Catalog
	itemStore          character.ItemStore
	characterRepo      character.CharacterRepository
	progressionStore   character.ProgressionStore
	progressionCatalog *progression.Catalog
	questStore         character.QuestStore
	questCatalog       *quest.Catalog
	awardTable         progression.AwardTable
	unarmedNoviceBase  float64
	unarmedEliteBase   float64
	awardedActions     map[proficiencyAwardKey]struct{}
	sessions           *sessionRegistry
	events             *stage.EventBus
	router             *router
	tickSystems        []tickSystem
	attackSys          *combat.Attack
	aiSys              *combat.AI
	npcRoutineSys      *npc.NPCRoutine
	damageSys          *combat.Damage
	dialogueSys        *npc.Dialogue
	questSys           *npc.Quest
	lootSys            *items.Loot
	merchantSys        *npc.Merchant
	consumableSys      *items.Consumable
	techniqueSys       *combat.Technique
	resourceRegen      *combat.ResourceRegen
	inbox              *gameInbox

	mu                   sync.Mutex
	state                gameState
	runCalled            bool
	unsubs               []func()
	fatalErr             error
	drainedDisconnects   int
	discardedDisconnects int
	stopCh               chan struct{}
	runningCh            chan struct{}
	stoppedCh            chan struct{}
	fatalCh              chan struct{}
	faultedWakeCh        chan struct{}
	stopOnce             sync.Once
	finalizeOnce         sync.Once
	fatalOnce            sync.Once
	emergencyStop        atomic.Bool
	faulted              atomic.Bool
}

func New(opts Options, bus *events.Bus) *Game {
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}
	tickRateHz := opts.TickRateHz
	if tickRateHz <= 0 {
		tickRateHz = defaultTickRateHz
	}
	inboxBufferSize := opts.InboxBufferSize
	if inboxBufferSize <= 0 {
		inboxBufferSize = defaultInboxBufferSize
	}
	lagWarnPercent := opts.TickLagWarnPercent
	if math.IsNaN(lagWarnPercent) || lagWarnPercent <= 0 || lagWarnPercent > 1 {
		lagWarnPercent = defaultTickLagWarnPercent
	}

	sessions := newSessionRegistry()
	gameEvents := stage.NewEventBus()
	stages := make(map[stage.StageID]*stage.Stage)
	attackSys := &combat.Attack{
		UnarmedNoviceBase: opts.UnarmedNoviceBase,
		UnarmedEliteBase:  opts.UnarmedEliteBase,
	}
	progCatalog := opts.ProgressionCatalog
	if progCatalog == nil {
		progCatalog = progression.DefaultCatalog()
	}
	movementSys := world.NewMovement()
	npcRoutineSys := npc.NewNPCRoutine(movementSys)
	doorSys := world.NewDoor()
	dialogueSys := npc.NewDialogue(nil)
	pickupSys := items.NewPickup()
	lootSys := items.NewLoot()
	consumableSys := items.NewConsumable()
	techniqueSys := combat.NewTechnique()
	resourceRegen := combat.NewResourceRegen(progCatalog)
	damageSys := combat.NewDamage()
	respawnSys := world.NewRespawn(log)
	aiSys := combat.NewAI(attackSys)
	attackSys.Catalog = progCatalog
	attackSys.TechniqueSys = techniqueSys

	g := &Game{
		dataDir:            opts.DataDir,
		defaultStage:       opts.DefaultStage,
		tickRateHz:         tickRateHz,
		tickLagWarnPercent: lagWarnPercent,
		logger:             log,
		bus:                bus,
		stages:             stages,
		items:              nil,
		itemStore:          opts.ItemStore,
		characterRepo:      opts.CharacterRepo,
		progressionStore:   opts.ProgressionStore,
		progressionCatalog: progCatalog,
		questStore:         opts.QuestStore,
		questCatalog:       opts.QuestCatalog,
		awardTable:         opts.AwardTable,
		unarmedNoviceBase:  opts.UnarmedNoviceBase,
		unarmedEliteBase:   opts.UnarmedEliteBase,
		awardedActions:     make(map[proficiencyAwardKey]struct{}),
		sessions:           sessions,
		events:             gameEvents,
		tickSystems: []tickSystem{
			aiSys, npcRoutineSys, movementSys, attackSys, techniqueSys, resourceRegen, respawnSys, lootSys,
		},
		attackSys:     attackSys,
		aiSys:         aiSys,
		npcRoutineSys: npcRoutineSys,
		damageSys:     damageSys,
		dialogueSys:   dialogueSys,
		lootSys:       lootSys,
		consumableSys: consumableSys,
		techniqueSys:  techniqueSys,
		resourceRegen: resourceRegen,
		inbox:         newGameInbox(inboxBufferSize, opts.MaxSessionInboxSize, opts.LifecycleInboxSize),
		stopCh:        make(chan struct{}),
		runningCh:     make(chan struct{}),
		stoppedCh:     make(chan struct{}),
		fatalCh:       make(chan struct{}),
		faultedWakeCh: make(chan struct{}, 1),
	}
	techniqueSys.OnProgressionChanged = g.publishProgressionForEntity
	resourceRegen.OnSustainedDeactivated = func(s *stage.Stage, entityID ecs.EntityID, _ progression.TechniqueID) {
		g.publishProgressionForEntity(s, entityID)
	}
	attackSys.OnQueuedTechniqueConsumed = func(s *stage.Stage, attackerID ecs.EntityID) {
		g.publishProgressionForEntity(s, attackerID)
		g.publishResourcesForEntity(s, attackerID, true)
	}
	attackSys.OnQueuedTechniqueFailed = func(s *stage.Stage, attackerID ecs.EntityID, _ progression.TechniqueID, reason string) {
		g.publishProgressionForEntity(s, attackerID)
		if sess := g.sessionByEntity(s, attackerID); sess != nil {
			g.router.reject(sess.sessionID, "", gameevents.RejectionNotInteractable, reason)
		}
	}
	g.router = &router{
		bus:                bus,
		sessions:           sessions,
		stages:             stages,
		tick:               &g.tick,
		attack:             attackSys,
		movement:           movementSys,
		npcRoutine:         npcRoutineSys,
		door:               doorSys,
		dialogue:           dialogueSys,
		pickup:             pickupSys,
		loot:               lootSys,
		consumable:         consumableSys,
		technique:          techniqueSys,
		progressionCatalog: progCatalog,
		progressionStore:   opts.ProgressionStore,
		questStore:         opts.QuestStore,
		questCatalog:       opts.QuestCatalog,
		unarmedNoviceBase:  opts.UnarmedNoviceBase,
		unarmedEliteBase:   opts.UnarmedEliteBase,
		onHealAward:        g.awardPlayerHealProficiency,
		onPlayerRemoved:    g.cleanupCombatForDepartedPlayer,
		logger:             log,
	}
	g.router.persistPlayer = g.syncAndPersistPlayerState

	stage.On(gameEvents, g.handleEntityDied)
	stage.On(gameEvents, g.handleStageTransition)
	stage.On(gameEvents, func(evt stage.DamageEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}

		if damageSys.RespawnStageID.IsNil() {
			if !g.respawnStageID.IsNil() {
				damageSys.RespawnStageID = g.respawnStageID
			} else if inn := g.findStageBySlug("inn"); inn != nil {
				damageSys.RespawnStageID = inn.ID
			} else {
				damageSys.RespawnStageID = s.ID
			}
		}

		damageSys.Apply(s, evt)
	})
	stage.On(gameEvents, func(evt stage.EntityDamagedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		aiSys.OnDamaged(s, evt)
	})
	stage.On(gameEvents, g.handlePlayerRespawn)
	stage.On(gameEvents, func(evt stage.AttackStartedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			return
		}

		g.bus.Publish(gameevents.AttackStarted{
			Recipients: recipients,
			StageID:    uuid.UUID(evt.StageID),
			AttackerID: uuid.UUID(evt.SourceID),
			TargetID:   uuid.UUID(evt.TargetID),
		})
	})
	stage.On(gameEvents, func(evt stage.AttackExecutedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		if evt.Damage > 0 && evt.WeaponDiscipline != "" {
			if !(evt.Lethal && g.hasCreatureKillReward(s, evt.TargetID)) {
				g.awardPlayerAttackProficiency(s, evt.SourceID, evt.WeaponDiscipline, evt.Damage, evt.ActionID)
			}
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			return
		}

		g.bus.Publish(gameevents.AttackExecuted{
			Recipients: recipients,
			StageID:    uuid.UUID(evt.StageID),
			AttackerID: uuid.UUID(evt.SourceID),
			TargetID:   uuid.UUID(evt.TargetID),
			Damage:     evt.Damage,
		})
	})
	stage.On(gameEvents, func(evt stage.AttackStoppedEvent) {
		s, ok := g.stages[evt.StageID]
		if !ok || s == nil {
			return
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			return
		}

		g.bus.Publish(gameevents.AttackStopped{
			Recipients: recipients,
			StageID:    uuid.UUID(evt.StageID),
			AttackerID: uuid.UUID(evt.SourceID),
			TargetID:   uuid.UUID(evt.TargetID),
		})
	})

	return g
}

func (g *Game) Start(_ context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.state != gameStateIdle {
		if g.state == gameStateStopped {
			return errors.New("game: already stopped")
		}
		return errors.New("game: already started")
	}

	itemCatalog, err := item.LoadCatalog(g.dataDir)
	if err != nil {
		return fmt.Errorf("load item data: %w", err)
	}
	merchantCatalog, err := item.LoadMerchantCatalog(g.dataDir, itemCatalog)
	if err != nil {
		return fmt.Errorf("load merchant data: %w", err)
	}
	dialogueCatalog, err := dialogue.LoadCatalog(g.dataDir)
	if err != nil {
		return fmt.Errorf("load dialogue data: %w", err)
	}
	catalog, err := stage.LoadCatalog(g.dataDir, itemCatalog)
	if err != nil {
		return fmt.Errorf("load world data: %w", err)
	}
	if err := stage.ValidateDialogueReferences(catalog, dialogueCatalog); err != nil {
		return fmt.Errorf("validate dialogue references: %w", err)
	}
	questCatalog := g.questCatalog
	if questCatalog == nil {
		archExists := func(archID string) bool {
			_, ok := catalog.Archetypes[archID]
			return ok
		}
		questCatalog, err = quest.LoadCatalog(g.dataDir, itemCatalog, archExists)
		if err != nil {
			return fmt.Errorf("load quest data: %w", err)
		}
	}
	if err := dialogueCatalog.ValidateQuestReferences(func(id string) bool {
		_, ok := questCatalog.Get(quest.QuestID(id))
		return ok
	}); err != nil {
		return fmt.Errorf("validate dialogue quest references: %w", err)
	}
	defStage, err := catalog.ResolveStage(g.defaultStage)
	if err != nil {
		return fmt.Errorf("resolve default stage %q: %w", g.defaultStage, err)
	}

	g.items = itemCatalog
	g.questCatalog = questCatalog
	g.questSys = npc.NewQuest(questCatalog)
	g.router.quest = g.questSys
	g.router.questCatalog = questCatalog
	g.dialogueSys = npc.NewDialogue(dialogueCatalog)
	g.dialogueSys.QuestSys = g.questSys
	g.router.dialogue = g.dialogueSys
	g.merchantSys = npc.NewMerchant(merchantCatalog)
	g.router.merchant = g.merchantSys
	for _, s := range catalog.Stages {
		s.Events = g.events
		g.stages[s.ID] = s
	}
	g.defaultStageID = defStage.ID
	if inn := g.findStageBySlug("inn"); inn != nil {
		g.respawnStageID = inn.ID
	} else {
		g.respawnStageID = defStage.ID
	}
	g.damageSys.RespawnStageID = g.respawnStageID
	g.events.Seal()
	g.subscribeLocked()
	g.state = gameStateStarted

	g.logger.Info("Game data loaded",
		logger.Int("items", len(itemCatalog.ItemDefinitions)),
		logger.Int("stages", len(g.stages)),
		logger.String("default_stage", defStage.Name),
	)
	return nil
}

func onGameplay[T any](g *Game, name string, meta func(T) (uuid.UUID, string), fn func(T)) func() {
	return events.On(g.bus, func(evt T) {
		sid, corrID := meta(evt)
		g.enqueueGameplay(name, sid, corrID, func() {
			fn(evt)
		})
	})
}

func (g *Game) subscribeLocked() {
	if g.bus == nil {
		return
	}
	g.unsubs = append(g.unsubs,
		events.On(g.bus, func(evt netevents.SessionConnected) {
			g.enqueueLifecycle(inboxKindConnect, "session.connected", evt.SessionID, func() {
				g.handleConnect(evt)
			})
		}),
		events.On(g.bus, func(evt netevents.SessionDisconnected) {
			g.enqueueLifecycle(inboxKindDisconnect, "session.disconnected", evt.SessionID, func() {
				g.handleDisconnect(evt.SessionID)
			})
		}),
		onGameplay(g, "stage.loaded", func(e gameevents.StageLoadedRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleStageLoaded),
		onGameplay(g, "player.move", func(e gameevents.MoveRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMove),
		onGameplay(g, "chat.message", func(e gameevents.ChatRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleChat),
		onGameplay(g, "door.open", func(e gameevents.DoorOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDoorOpen),
		onGameplay(g, "door.close", func(e gameevents.DoorCloseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDoorClose),
		onGameplay(g, "npc.talk", func(e gameevents.NPCTalkRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleNPCTalk),
		onGameplay(g, "dialogue.choose", func(e gameevents.DialogueChooseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDialogueChoose),
		onGameplay(g, "dialogue.close", func(e gameevents.DialogueCloseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleDialogueClose),
		onGameplay(g, "target.attack", func(e gameevents.TargetAttackRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTargetAttack),
		onGameplay(g, "item.pickup", func(e gameevents.ItemPickupRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleItemPickup),
		onGameplay(g, "inventory.equip", func(e gameevents.InventoryEquipRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryEquip),
		onGameplay(g, "inventory.unequip", func(e gameevents.InventoryUnequipRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryUnequip),
		onGameplay(g, "inventory.use", func(e gameevents.InventoryUseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryUse),
		onGameplay(g, "inventory.drop", func(e gameevents.InventoryDropRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleInventoryDrop),
		onGameplay(g, "container.open", func(e gameevents.ContainerOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleContainerOpen),
		onGameplay(g, "container.take", func(e gameevents.ContainerTakeRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleContainerTake),
		onGameplay(g, "merchant.open", func(e gameevents.MerchantOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMerchantOpen),
		onGameplay(g, "merchant.buy", func(e gameevents.MerchantBuyRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMerchantBuy),
		onGameplay(g, "merchant.sell", func(e gameevents.MerchantSellRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleMerchantSell),
		onGameplay(g, "contemplation.open", func(e gameevents.ContemplationOpenRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleContemplationOpen),
		onGameplay(g, "technique.discover", func(e gameevents.TechniqueDiscoverRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTechniqueDiscover),
		onGameplay(g, "loadout.update", func(e gameevents.LoadoutUpdateRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleLoadoutUpdate),
		onGameplay(g, "technique.toggle", func(e gameevents.TechniqueToggleRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTechniqueToggle),
		onGameplay(g, "technique.use", func(e gameevents.TechniqueUseRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleTechniqueUse),
		onGameplay(g, "quest.accept", func(e gameevents.QuestAcceptRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleQuestAccept),
		onGameplay(g, "quest.abandon", func(e gameevents.QuestAbandonRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleQuestAbandon),
		onGameplay(g, "quest.complete", func(e gameevents.QuestCompleteRequested) (uuid.UUID, string) { return e.SessionID, e.CorrelationID }, g.router.handleQuestComplete),
	)
}

func (g *Game) Run(ctx context.Context) error {
	g.mu.Lock()
	state := g.state
	switch state {
	case gameStateIdle:
		g.mu.Unlock()
		return errors.New("game: must be started before Run")
	case gameStateStarted:
		g.state = gameStateRunning
		g.runCalled = true
		close(g.runningCh)
		g.mu.Unlock()
	case gameStateStopped:
		if !g.runCalled {
			g.runCalled = true
			err := g.fatalErr
			g.mu.Unlock()
			return err
		}
		g.mu.Unlock()
		return errors.New("game: already running or stopped")
	default:
		g.mu.Unlock()
		return errors.New("game: already running or stopped")
	}

	defer g.finalizeRun()

	tickDuration := time.Second / time.Duration(g.tickRateHz)
	dt := tickDuration.Seconds()
	lagThreshold := time.Duration(float64(tickDuration) * g.tickLagWarnPercent)

	ticker := time.NewTicker(tickDuration)
	defer ticker.Stop()

	g.logger.Info("Game simulation started",
		logger.Int("tick_rate_hz", g.tickRateHz),
		logger.Int("stages", len(g.stages)),
	)

	faultedCh := g.fatalCh
	if g.faulted.Load() {
		faultedCh = nil
		g.drainDisconnectsOnly()
	}

	for {
		select {
		case <-ctx.Done():
			g.logger.Info("Game simulation stopping")
			return g.FatalErr()
		case <-g.stopCh:
			g.logger.Info("Game simulation stopping")
			return g.FatalErr()
		case <-faultedCh:
			faultedCh = nil
			g.logger.Warn("Game entered faulted state; halting gameplay and draining disconnects until coordinator stops")
			g.drainDisconnectsOnly()
		case <-g.faultedWakeCh:
			if g.faulted.Load() {
				g.drainDisconnectsOnly()
			}
		case <-ticker.C:
			if g.faulted.Load() {
				g.drainDisconnectsOnly()
				continue
			}

			start := time.Now()
			g.step(dt)
			if elapsed := time.Since(start); elapsed > lagThreshold {
				g.logger.Warn("Game tick lag detected",
					logger.Duration("elapsed", elapsed),
					logger.Uint64("tick", g.tick),
				)
			}
		}
	}
}

// Stop gracefully stops the simulation and drains pending disconnect handlers.
// Callers must ensure Network has quiesced before calling Stop.
func (g *Game) Stop(ctx context.Context) error {
	return g.stop(ctx, false)
}

// EmergencyStop halts the simulation and discards pending inbox items without
// running normal disconnect drain. Used when Network failed to reach quiescence.
func (g *Game) EmergencyStop(ctx context.Context) error {
	return g.stop(ctx, true)
}

func (g *Game) stop(ctx context.Context, emergency bool) error {
	g.inbox.enterStopping(emergency)
	if emergency {
		g.emergencyStop.Store(true)
	}
	g.requestStop()

	g.mu.Lock()
	if g.state == gameStateIdle || g.state == gameStateStarted {
		g.state = gameStateStopped
		g.mu.Unlock()
		g.finishShutdownOnce()
		return nil
	}
	g.mu.Unlock()

	select {
	case <-g.stoppedCh:
		return nil
	default:
	}

	select {
	case <-g.stoppedCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Fatal returns a channel that is closed when Game enters a non-operational
// faulted state. The coordinator (App) must stop Network before stopping Game
// so in-flight disconnects are published before inbox closure.
func (g *Game) Fatal() <-chan struct{} {
	return g.fatalCh
}

// FatalErr returns the first fatal runtime error recorded by Game, if any.
func (g *Game) FatalErr() error {
	g.mu.Lock()
	err := g.fatalErr
	g.mu.Unlock()
	return err
}

// IsFaulted reports whether Game has entered a non-operational faulted state.
func (g *Game) IsFaulted() bool {
	return g.faulted.Load()
}

// failFatal transitions Game to faulted mode: gameplay/connect admissions halt
// and gameplay ticking stops, while inbox stays open for Disconnects until
// the coordinator calls Stop or EmergencyStop after Network quiesces.
func (g *Game) failFatal(err error) {
	g.mu.Lock()
	if g.fatalErr == nil {
		g.fatalErr = err
	}
	g.mu.Unlock()

	g.inbox.enterFaulted()
	g.faulted.Store(true)
	g.fatalOnce.Do(func() {
		close(g.fatalCh)
	})
	g.nudgeFaultedWake()
}

func (g *Game) nudgeFaultedWake() {
	select {
	case g.faultedWakeCh <- struct{}{}:
	default:
	}
}

func (g *Game) enqueueLifecycle(kind inboxItemKind, name string, sessionID uuid.UUID, fn func()) enqueueResult {
	out := g.inbox.enqueue(inboxItem{
		kind:      kind,
		name:      name,
		sessionID: sessionID,
		run:       fn,
	})
	switch out.result {
	case enqueueOK:
		if kind == inboxKindDisconnect && g.faulted.Load() {
			g.nudgeFaultedWake()
		}
	case enqueueClosed:
		g.logger.Warn("Game inbox closed, rejecting lifecycle event",
			logger.String("event", name),
			logger.String("session_id", sessionID.String()),
		)
	case enqueueStopping:
		g.logger.Warn("Game stopping, rejecting lifecycle event",
			logger.String("event", name),
			logger.String("session_id", sessionID.String()),
		)
	case enqueueFaulted:
		if out.shouldWarn {
			g.logger.Warn("Game faulted, rejecting session connect",
				logger.String("event", name),
				logger.String("session_id", sessionID.String()),
				logger.Uint64("dropped_total", out.droppedTotal),
				logger.Uint64("suppressed", out.suppressed),
			)
		}
		if g.bus != nil {
			g.bus.Publish(gameevents.ActionRejected{
				SessionID: sessionID,
				Code:      gameevents.RejectionServerBusy,
				Message:   "Server is shutting down.",
			})
		}
	case enqueueFullLifecycle:
		switch kind {
		case inboxKindConnect:
			if out.shouldWarn {
				g.logger.Warn("Game lifecycle inbox full, rejecting session connect",
					logger.String("event", name),
					logger.String("session_id", sessionID.String()),
					logger.Int("lifecycle_queued", out.lifecycleQueued),
					logger.Int("lifecycle_capacity", out.lifecycleCapacity),
					logger.Uint64("dropped_total", out.droppedTotal),
					logger.Uint64("suppressed", out.suppressed),
				)
			}
			if g.bus != nil {
				g.bus.Publish(gameevents.ActionRejected{
					SessionID: sessionID,
					Code:      gameevents.RejectionServerBusy,
					Message:   "Server is busy; please reconnect shortly.",
				})
			}
		case inboxKindDisconnect:
			g.logger.Error("Game lifecycle inbox full, disconnect rejected; entering faulted state",
				logger.String("event", name),
				logger.String("session_id", sessionID.String()),
				logger.Int("lifecycle_queued", out.lifecycleQueued),
				logger.Int("lifecycle_capacity", out.lifecycleCapacity),
				logger.Uint64("dropped_total", out.droppedTotal),
			)
			g.failFatal(ErrLifecycleOverflow)
		}
	}
	return out.result
}

func (g *Game) enqueueGameplay(name string, sessionID uuid.UUID, correlationID string, fn func()) enqueueResult {
	out := g.inbox.enqueue(inboxItem{
		kind:          inboxKindGameplay,
		name:          name,
		sessionID:     sessionID,
		correlationID: correlationID,
		run:           fn,
	})
	switch out.result {
	case enqueueClosed:
		g.logger.Debug("Game shutting down, rejecting gameplay request",
			logger.String("event", name),
			logger.String("session_id", sessionID.String()),
			logger.String("correlation_id", correlationID),
		)
	case enqueueStopping:
		g.logger.Debug("Game stopping, rejecting gameplay request",
			logger.String("event", name),
			logger.String("session_id", sessionID.String()),
			logger.String("correlation_id", correlationID),
		)
	case enqueueFaulted:
		g.logger.Debug("Game faulted, rejecting gameplay request",
			logger.String("event", name),
			logger.String("session_id", sessionID.String()),
			logger.String("correlation_id", correlationID),
		)
		if g.bus != nil {
			g.bus.Publish(gameevents.ActionRejected{
				SessionID:     sessionID,
				CorrelationID: correlationID,
				Code:          gameevents.RejectionServerBusy,
				Message:       "Server is shutting down.",
			})
		}
	case enqueueFullSession:
		if out.shouldWarn {
			g.logger.Warn("Game session inbox full, rejecting request",
				logger.String("event", name),
				logger.String("session_id", sessionID.String()),
				logger.String("correlation_id", correlationID),
				logger.Int("session_queued", out.sessionQueued),
				logger.Int("session_capacity", out.sessionCapacity),
				logger.Uint64("dropped_total", out.droppedTotal),
				logger.Uint64("suppressed", out.suppressed),
			)
		}
		if g.bus != nil {
			g.bus.Publish(gameevents.ActionRejected{
				SessionID:     sessionID,
				CorrelationID: correlationID,
				Code:          gameevents.RejectionRateLimited,
				Message:       "Too many pending requests; please slow down.",
			})
		}
	case enqueueFullGlobal:
		if out.shouldWarn {
			g.logger.Warn("Game inbox full, rejecting request",
				logger.String("event", name),
				logger.String("session_id", sessionID.String()),
				logger.String("correlation_id", correlationID),
				logger.Int("gameplay_queued", out.gameplayQueued),
				logger.Int("gameplay_capacity", out.gameplayCapacity),
				logger.Uint64("dropped_total", out.droppedTotal),
				logger.Uint64("suppressed", out.suppressed),
			)
		}
		if g.bus != nil {
			g.bus.Publish(gameevents.ActionRejected{
				SessionID:     sessionID,
				CorrelationID: correlationID,
				Code:          gameevents.RejectionServerBusy,
				Message:       "Server is busy; please retry shortly.",
			})
		}
	}
	return out.result
}

func (g *Game) requestStop() {
	g.stopOnce.Do(func() {
		close(g.stopCh)
	})
}

func (g *Game) finalizeRun() {
	g.requestStop()
	g.finishShutdownOnce()
}

func (g *Game) finishShutdownOnce() {
	g.finalizeOnce.Do(func() {
		g.finalizeShutdown(g.emergencyStop.Load())
		g.mu.Lock()
		g.state = gameStateStopped
		close(g.stoppedCh)
		g.mu.Unlock()
	})
}

func (g *Game) finalizeShutdown(emergency bool) {
	g.unsubscribe()
	pending := g.inbox.closeAndDrain()

	if emergency {
		discarded := 0
		for _, item := range pending {
			if item.kind == inboxKindDisconnect {
				discarded++
			}
		}
		g.mu.Lock()
		g.discardedDisconnects += discarded
		g.mu.Unlock()
		g.logger.Warn("Game emergency shutdown discarding pending inbox without disconnect drain",
			logger.Int("pending_items", len(pending)),
			logger.Int("discarded_disconnects", discarded),
		)
	} else {
		// Normal graceful shutdown drains only pending disconnects; network has quiesced
		// so queued gameplay actions and unprocessed connects are skipped.
		drained := 0
		for _, item := range pending {
			if item.kind == inboxKindDisconnect && item.run != nil {
				item.run()
				drained++
			}
		}
		g.mu.Lock()
		g.drainedDisconnects += drained
		g.mu.Unlock()
	}

	clear(pending)
	for _, s := range g.stages {
		if s == nil {
			continue
		}
		for _, p := range s.Players {
			g.bestEffortSavePlayer(s, p)
		}
	}
	g.events.Close()
}

func (g *Game) unsubscribe() {
	g.mu.Lock()
	unsubs := g.unsubs
	g.unsubs = nil
	g.mu.Unlock()
	for _, unsub := range unsubs {
		unsub()
	}
}

func (g *Game) isStopRequested() bool {
	select {
	case <-g.stopCh:
		return true
	default:
		return false
	}
}

// drainTickBatch runs items taken from the inbox in FIFO order on the single Game.Run goroutine.
// Active-batch shutdown/fault policy:
//   - Any operation already executing finishes to completion (never preempted mid-mutation).
//   - If EmergencyStop is requested mid-batch, execution stops immediately after the in-flight
//     item returns and remaining disconnects in the batch are counted in discardedDisconnects.
//   - If graceful Stop or faulted state begins mid-batch, remaining gameplay and connect items
//     in the batch are skipped while remaining disconnects execute in FIFO order.
func (g *Game) drainTickBatch() {
	batch := g.inbox.takeBatch()
	if batch == nil {
		return
	}
	defer g.inbox.releaseBatch(batch)

	drainedWhileDegraded := 0
	discardedEmergency := 0
	for i, item := range batch {
		if item.kind == 0 || item.run == nil {
			continue
		}
		if g.emergencyStop.Load() {
			for _, rem := range batch[i:] {
				if rem.kind == inboxKindDisconnect {
					discardedEmergency++
				}
			}
			break
		}
		if g.faulted.Load() || g.isStopRequested() {
			if item.kind != inboxKindDisconnect {
				continue
			}
			item.run()
			drainedWhileDegraded++
			continue
		}
		item.run()
	}
	if drainedWhileDegraded > 0 || discardedEmergency > 0 {
		g.mu.Lock()
		g.drainedDisconnects += drainedWhileDegraded
		g.discardedDisconnects += discardedEmergency
		g.mu.Unlock()
	}
}

func (g *Game) drainDisconnectsOnly() {
	batch := g.inbox.takeBatch()
	if batch == nil {
		return
	}
	defer g.inbox.releaseBatch(batch)

	drained := 0
	for _, item := range batch {
		if item.kind == inboxKindDisconnect && item.run != nil {
			item.run()
			drained++
		}
	}
	if drained > 0 {
		g.mu.Lock()
		g.drainedDisconnects += drained
		g.mu.Unlock()
	}
}

func (g *Game) step(dt float64) {
	select {
	case <-g.stopCh:
		return
	default:
	}

	if g.faulted.Load() {
		g.drainDisconnectsOnly()
		return
	}

	g.drainTickBatch()
	if g.faulted.Load() {
		return
	}
	select {
	case <-g.stopCh:
		return
	default:
	}
	g.expireDisconnected(time.Now())
	g.tick++

	for _, s := range g.stages {
		if !s.IsActive() {
			continue
		}
		for _, sys := range g.tickSystems {
			sys.Tick(s, dt)
		}
	}

	g.events.Flush()
	clear(g.awardedActions)
	g.validateActiveDialogues()
	g.syncContemplationZones()
	g.broadcastSnapshots()
}

func (g *Game) sessionByEntity(s *stage.Stage, entityID ecs.EntityID) *playerSession {
	for _, p := range s.Players {
		if p != nil && p.EntityID == entityID {
			if sess, ok := g.sessions.getByPlayer(p.ID); ok && sess.disconnectedAt.IsZero() {
				return sess
			}
			return nil
		}
	}
	return nil
}

func (g *Game) publishProgressionForEntity(s *stage.Stage, entityID ecs.EntityID) {
	if sess := g.sessionByEntity(s, entityID); sess != nil {
		publishPlayerProgression(g.bus, s, sess, g.progressionCatalog, false, g.unarmedNoviceBase, g.unarmedEliteBase)
	}
}

func (g *Game) publishResourcesForEntity(s *stage.Stage, entityID ecs.EntityID, reliable bool) {
	if sess := g.sessionByEntity(s, entityID); sess != nil {
		publishPlayerResources(g.bus, s, sess, reliable, false)
	}
}

func (g *Game) awardPlayerHealProficiency(s *stage.Stage, player *stage.Player, restoredHealth int32) {
	if g.awardTable.HealRestored == 0 || restoredHealth <= 0 || player == nil {
		return
	}
	discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, player.EntityID)
	if !ok {
		return
	}
	res, err := progression.AwardEffectiveHealing(&discCmp.Disciplines, restoredHealth, g.awardTable)
	if err != nil || res.Gained == 0 {
		return
	}
	g.applyPlayerDisciplineAward(s, player, discCmp)
}

func (g *Game) markActionAwarded(actorID ecs.EntityID, disc progression.DisciplineID, actionID uuid.UUID) bool {
	if actionID == uuid.Nil {
		return true
	}
	if g.awardedActions == nil {
		g.awardedActions = make(map[proficiencyAwardKey]struct{})
	}
	key := proficiencyAwardKey{actorID: actorID, discipline: disc, actionID: actionID}
	if _, exists := g.awardedActions[key]; exists {
		return false
	}
	if len(g.awardedActions) >= maxTrackedAwardActions {
		clear(g.awardedActions)
	}
	g.awardedActions[key] = struct{}{}
	return true
}

func (g *Game) hasCreatureKillReward(s *stage.Stage, entityID ecs.EntityID) bool {
	if s == nil || s.ECS == nil || entityID == uuid.Nil {
		return false
	}
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, entityID)
	if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID == "" {
		return false
	}
	arch, ok := s.Archetypes[ident.ArchetypeID]
	return ok && arch.ProficiencyReward > 0
}

func (g *Game) applyPlayerDisciplineAward(s *stage.Stage, player *stage.Player, discCmp *stage.DisciplinesComponent) {
	player.Character.Disciplines = discCmp.Disciplines
	if g.attackSys != nil {
		g.attackSys.RefreshActiveAttackStats(s, player.EntityID)
	}
	if g.characterRepo != nil {
		if err := g.characterRepo.UpdateDisciplines(context.Background(), player.ID, discCmp.Disciplines); err != nil {
			g.logger.Error("Failed to persist awarded discipline proficiency",
				logger.String("character_id", player.ID.String()),
				logger.Err(err),
			)
		}
	}
	if sess, ok := g.sessions.getByPlayer(player.ID); ok {
		publishPlayerProgression(g.bus, s, sess, g.progressionCatalog, false, g.unarmedNoviceBase, g.unarmedEliteBase)
	}
}

func (g *Game) awardPlayerAttackProficiency(s *stage.Stage, attackerID ecs.EntityID, weaponDisc progression.DisciplineID, dealtDamage int32, actionID uuid.UUID) {
	if g.awardTable.WeaponHit == 0 && g.awardTable.UnarmedHit == 0 {
		return
	}
	var player *stage.Player
	for _, p := range s.Players {
		if p != nil && p.EntityID == attackerID {
			player = p
			break
		}
	}
	if player == nil {
		return
	}
	discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, attackerID)
	if !ok {
		return
	}
	if !g.markActionAwarded(attackerID, weaponDisc, actionID) {
		return
	}
	res, err := progression.AwardWeaponAttack(&discCmp.Disciplines, weaponDisc, dealtDamage, g.awardTable)
	if err != nil || res.Gained == 0 {
		return
	}
	g.applyPlayerDisciplineAward(s, player, discCmp)
}

func (g *Game) awardPlayerKillProficiency(s *stage.Stage, killerID, victimID ecs.EntityID, weaponDisc progression.DisciplineID, actionID uuid.UUID) {
	if s == nil || s.ECS == nil || killerID == uuid.Nil || victimID == uuid.Nil {
		return
	}
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, victimID)
	if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID == "" {
		return
	}
	arch, ok := s.Archetypes[ident.ArchetypeID]
	if !ok || arch.ProficiencyReward == 0 {
		return
	}
	var player *stage.Player
	for _, p := range s.Players {
		if p != nil && p.EntityID == killerID {
			player = p
			break
		}
	}
	if player == nil {
		return
	}
	discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, killerID)
	if !ok {
		return
	}
	if weaponDisc == "" {
		weaponDisc = resolveEquippedWeaponDiscipline(s, killerID)
	}
	if !g.markActionAwarded(killerID, weaponDisc, actionID) {
		return
	}
	res, err := progression.AwardCreatureKill(&discCmp.Disciplines, weaponDisc, arch.ProficiencyReward)
	if err != nil || res.Gained == 0 {
		return
	}
	g.applyPlayerDisciplineAward(s, player, discCmp)
}

func (g *Game) validateActiveDialogues() {
	if g.dialogueSys == nil {
		return
	}
	for _, sess := range g.sessions.bySession {
		if sess == nil || sess.player == nil || sess.activeDialogue == nil {
			continue
		}
		if !sess.disconnectedAt.IsZero() || sess.state != sessionStateStageLoaded {
			sess.activeDialogue = nil
			continue
		}
		s, ok := g.stages[sess.stageID]
		if !ok {
			g.router.closeActiveDialogue(sess, npc.DialogueEndInvalidTarget)
			continue
		}
		if reason, valid := g.dialogueSys.ValidateActive(s, sess.player.EntityID, sess.activeDialogue); !valid {
			g.router.closeActiveDialogue(sess, reason)
		}
	}
}

func (g *Game) syncContemplationZones() {
	for _, s := range g.stages {
		if !s.IsActive() {
			continue
		}
		for _, p := range s.Players {
			if p == nil || p.EntityID == uuid.Nil {
				continue
			}
			sess, ok := g.sessions.getByPlayer(p.ID)
			if !ok || !sess.disconnectedAt.IsZero() {
				continue
			}
			atSpot := stage.IsAtPlaceOfContemplation(s, p.EntityID)
			if !sess.hasSentContemplation || sess.lastAtPlaceOfContemplation != atSpot {
				publishPlayerProgression(g.bus, s, sess, g.progressionCatalog, false, g.unarmedNoviceBase, g.unarmedEliteBase)
			}
		}
	}
}

func (g *Game) broadcastSnapshots() {
	for _, s := range g.stages {
		if !s.IsActive() {
			continue
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			continue
		}
		g.bus.Publish(gameevents.StageSnapshotUpdated{
			Recipients: recipients,
			StageID:    uuid.UUID(s.ID),
			Tick:       g.tick,
			Entities:   buildStageEntities(s),
			Initial:    false,
		})

		for pid := range s.Players {
			if sess, ok := g.sessions.getByPlayer(pid); ok &&
				sess.state == sessionStateStageLoaded &&
				sess.stageID == s.ID &&
				sess.disconnectedAt.IsZero() {
				publishPlayerResources(g.bus, s, sess, false, false)
			}
		}
	}
}
