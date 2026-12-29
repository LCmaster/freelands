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
	g.router = newRouter(routerConfig{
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
	})
	g.router.setPersistPlayer(g.syncAndPersistPlayerState)

	g.subscribeStageEvents(gameEvents, damageSys, aiSys)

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
	g.dialogueSys = npc.NewDialogue(dialogueCatalog)
	g.dialogueSys.QuestSys = g.questSys
	g.merchantSys = npc.NewMerchant(merchantCatalog)
	g.router.setCatalogSystems(g.questSys, questCatalog, g.dialogueSys, g.merchantSys)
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
