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
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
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
	Logger              *logger.Logger
}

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

	stages         map[stage.StageID]*stage.Stage
	defaultStageID stage.StageID
	respawnStageID stage.StageID
	items          *item.Catalog
	itemStore      character.ItemStore
	sessions       *sessionRegistry
	events         *stage.EventBus
	router         *router
	tickSystems    []tickSystem
	attackSys      *systems.Attack
	aiSys          *systems.AI
	damageSys      *systems.Damage
	lootSys        *systems.Loot
	merchantSys    *systems.Merchant
	consumableSys  *systems.Consumable
	inbox          *gameInbox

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
	attackSys := systems.NewAttack()
	movementSys := systems.NewMovement()
	doorSys := systems.NewDoor()
	dialogueSys := systems.NewDialogue()
	pickupSys := systems.NewPickup()
	lootSys := systems.NewLoot()
	consumableSys := systems.NewConsumable()
	damageSys := systems.NewDamage()
	respawnSys := systems.NewRespawn(log)
	aiSys := systems.NewAI(attackSys)

	g := &Game{
		dataDir:            opts.DataDir,
		defaultStage:       opts.DefaultStage,
		tickRateHz:         tickRateHz,
		tickLagWarnPercent: lagWarnPercent,
		logger:             log,
		bus:                bus,
		stages:             stages,
		itemStore:          opts.ItemStore,
		sessions:           sessions,
		events:             gameEvents,
		tickSystems: []tickSystem{
			aiSys, movementSys, attackSys, respawnSys, lootSys,
		},
		attackSys:     attackSys,
		aiSys:         aiSys,
		damageSys:     damageSys,
		lootSys:       lootSys,
		consumableSys: consumableSys,
		inbox:         newGameInbox(inboxBufferSize, opts.MaxSessionInboxSize, opts.LifecycleInboxSize),
		stopCh:        make(chan struct{}),
		runningCh:     make(chan struct{}),
		stoppedCh:     make(chan struct{}),
		fatalCh:       make(chan struct{}),
		faultedWakeCh: make(chan struct{}, 1),
	}
	g.router = &router{
		bus:             bus,
		sessions:        sessions,
		stages:          stages,
		tick:            &g.tick,
		attack:          attackSys,
		movement:        movementSys,
		door:            doorSys,
		dialogue:        dialogueSys,
		pickup:          pickupSys,
		loot:            lootSys,
		consumable:      consumableSys,
		onPlayerRemoved: g.cleanupCombatForDepartedPlayer,
		logger:          log,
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
	catalog, err := stage.LoadCatalog(g.dataDir, itemCatalog)
	if err != nil {
		return fmt.Errorf("load world data: %w", err)
	}
	defStage, err := catalog.ResolveStage(g.defaultStage)
	if err != nil {
		return fmt.Errorf("resolve default stage %q: %w", g.defaultStage, err)
	}

	g.items = itemCatalog
	g.merchantSys = systems.NewMerchant(merchantCatalog)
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
		events.On(g.bus, func(evt gameevents.StageLoadedRequested) {
			g.enqueueGameplay("stage.loaded", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleStageLoaded(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.MoveRequested) {
			g.enqueueGameplay("player.move", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleMove(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.ChatRequested) {
			g.enqueueGameplay("chat.message", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleChat(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.DoorOpenRequested) {
			g.enqueueGameplay("door.open", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleDoorOpen(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.DoorCloseRequested) {
			g.enqueueGameplay("door.close", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleDoorClose(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.NPCTalkRequested) {
			g.enqueueGameplay("npc.talk", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleNPCTalk(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.TargetAttackRequested) {
			g.enqueueGameplay("target.attack", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleTargetAttack(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.ItemPickupRequested) {
			g.enqueueGameplay("item.pickup", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleItemPickup(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.InventoryEquipRequested) {
			g.enqueueGameplay("inventory.equip", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleInventoryEquip(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.InventoryUnequipRequested) {
			g.enqueueGameplay("inventory.unequip", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleInventoryUnequip(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.InventoryUseRequested) {
			g.enqueueGameplay("inventory.use", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleInventoryUse(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.InventoryDropRequested) {
			g.enqueueGameplay("inventory.drop", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleInventoryDrop(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.ContainerOpenRequested) {
			g.enqueueGameplay("container.open", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleContainerOpen(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.ContainerTakeRequested) {
			g.enqueueGameplay("container.take", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleContainerTake(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.MerchantOpenRequested) {
			g.enqueueGameplay("merchant.open", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleMerchantOpen(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.MerchantBuyRequested) {
			g.enqueueGameplay("merchant.buy", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleMerchantBuy(evt)
			})
		}),
		events.On(g.bus, func(evt gameevents.MerchantSellRequested) {
			g.enqueueGameplay("merchant.sell", evt.SessionID, evt.CorrelationID, func() {
				g.router.handleMerchantSell(evt)
			})
		}),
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
	g.broadcastSnapshots()
}

func (g *Game) expireDisconnected(now time.Time) {
	for _, expired := range g.sessions.expired(now, defaultGracePeriod) {
		sess := g.sessions.removeBySession(expired.sessionID)
		if sess == nil {
			continue
		}

		g.removePlayerFromStage(sess)

		if sess.player != nil {
			g.logger.Info(
				"Disconnected player session expired",
				logger.String("character_id", sess.player.ID.String()),
			)
		}
	}
}

func (g *Game) findStageBySlug(slug string) *stage.Stage {
	for _, s := range g.stages {
		if s != nil && s.Slug == slug {
			return s
		}
	}
	return nil
}

func clearRespawnRequested(s *stage.Stage, entityID stage.EntityID) {
	if s == nil || s.ECS == nil || entityID == uuid.Nil {
		return
	}
	if death, ok := stage.Get[stage.DeathComponent](s.ECS, entityID); ok && death.RespawnRequested {
		death.RespawnRequested = false
		stage.Set(s.ECS, entityID, *death)
	}
}

func (g *Game) handleConnect(evt netevents.SessionConnected) {
	defStage, ok := g.stages[g.defaultStageID]
	if !ok {
		g.logger.Error("Default stage not found on session connect",
			logger.String("session_id", evt.SessionID.String()),
			logger.String("default_stage_id", g.defaultStageID.String()),
		)
		g.bus.Publish(gameevents.SessionRejected{
			SessionID: evt.SessionID,
			Code:      gameevents.RejectionStageNotFound,
			Message:   "Default stage is unavailable.",
		})
		return
	}

	targetStage := defStage
	targetSpawn := stage.DefaultSpawnPoint
	var carriedHealth stage.HealthComponent
	var carriedInv stage.InventoryComponent
	var carriedEq stage.EquipmentComponent
	var carriedConsumableReadyAt time.Time
	hasCarriedItems := false

	prev, hasPrev := g.sessions.getByPlayer(evt.Character.ID)
	canCarry := hasPrev && !prev.disconnectedAt.IsZero() && prev.player != nil &&
		(prev.state == sessionStateStageLoaded || prev.state == sessionStateStageLoading)

	if !canCarry {
		loadedInv, loadedEq, err := loadPlayerItemState(g.itemStore, g.items, evt.Character)
		if err != nil {
			g.logger.Error("Failed to load character items on session connect",
				logger.String("session_id", evt.SessionID.String()),
				logger.String("character_id", evt.Character.ID.String()),
				logger.Err(err),
			)
			g.bus.Publish(gameevents.SessionRejected{
				SessionID: evt.SessionID,
				Code:      gameevents.RejectionInternal,
				Message:   "Failed to load character inventory.",
			})
			return
		}
		carriedInv = loadedInv
		carriedEq = loadedEq
		hasCarriedItems = true
	}

	if hasPrev {
		if !prev.disconnectedAt.IsZero() {
			switch prev.state {
			case sessionStateStageLoaded:
				prevStageID := prev.stageID
				wasDead := false
				if prevStage, exists := g.stages[prevStageID]; exists && prev.player != nil {
					wasDead = stage.Has[stage.DeathComponent](prevStage.ECS, prev.player.EntityID)
				}
				g.removePlayerFromStage(prev)
				if prev.player != nil {
					carriedInv = prev.player.Inventory.Clone()
					carriedEq = prev.player.Equipment.Clone()
					carriedConsumableReadyAt = prev.player.ConsumableReadyAt
					hasCarriedItems = true
				}
				if !wasDead && prev.player != nil && !prev.player.Health.IsDead() {
					if s, exists := g.stages[prevStageID]; exists {
						targetStage = s
						carriedHealth = prev.player.Health
					}
				} else if !g.respawnStageID.IsNil() {
					if rs, exists := g.stages[g.respawnStageID]; exists {
						targetStage = rs
					}
				}

			case sessionStateStageLoading:
				if s, exists := g.stages[prev.pendingStageID]; exists {
					targetStage = s
					if prev.pendingSpawn != "" {
						if _, validSpawn := s.SpawnPoints[prev.pendingSpawn]; validSpawn {
							targetSpawn = prev.pendingSpawn
						}
					}
					if prev.player != nil && !prev.player.Health.IsDead() {
						carriedHealth = prev.player.Health
					}
				}
				if prev.player != nil {
					carriedInv = prev.player.Inventory.Clone()
					carriedEq = prev.player.Equipment.Clone()
					carriedConsumableReadyAt = prev.player.ConsumableReadyAt
					hasCarriedItems = true
				}
			}
		} else {
			g.removePlayerFromStage(prev)
		}
	}

	if !hasCarriedItems {
		carriedInv = stage.NewInventory(stage.DefaultInventoryCapacity)
		carriedEq = stage.NewEquipment()
	}

	sess := &playerSession{
		sessionID: evt.SessionID,
		player: &stage.Player{
			Character:         evt.Character,
			Health:            carriedHealth,
			Inventory:         carriedInv,
			Equipment:         carriedEq,
			ConsumableReadyAt: carriedConsumableReadyAt,
		},
		pendingStageID: targetStage.ID,
		pendingSpawn:   targetSpawn,
		state:          sessionStateStageLoading,
	}
	g.sessions.add(sess)

	g.bus.Publish(gameevents.StageLoadAssigned{
		SessionID: evt.SessionID,
		StageID:   uuid.UUID(targetStage.ID),
		StageName: targetStage.Name,
	})

	g.logger.Info("Player connected to game",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("player_name", sess.player.Name),
		logger.String("pending_stage", targetStage.Name),
	)
}

func (g *Game) handleDisconnect(sessionID netevents.SessionID) {
	if g.isStopRequested() || g.faulted.Load() {
		sess := g.sessions.removeBySession(sessionID)
		g.removePlayerFromStage(sess)
		return
	}

	sess := g.sessions.markDisconnected(sessionID, time.Now())
	if sess == nil {
		return
	}
	if sess.player != nil {
		g.bestEffortSavePlayer(g.stages[sess.stageID], sess.player)
	}
	g.logger.Info(
		"Player session disconnected",
		logger.String("character_id", sess.player.ID.String()),
	)
}

func (g *Game) removePlayerFromStage(sess *playerSession) {
	if sess == nil || sess.player == nil || sess.state != sessionStateStageLoaded {
		return
	}

	s, ok := g.stages[sess.stageID]
	if !ok {
		sess.stageID = stage.StageID{}
		return
	}

	player, exists := s.Players[sess.player.ID]
	if !exists {
		sess.stageID = stage.StageID{}
		return
	}

	entityID := player.EntityID
	recipients := g.router.stageRecipients(s, sess.player.ID)

	s.RemovePlayer(sess.player.ID)
	g.bestEffortSavePlayer(nil, sess.player)
	g.cleanupCombatForDepartedPlayer(s, entityID, recipients)
	sess.stageID = stage.StageID{}

	if len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerLeftStage{
			Recipients:  recipients,
			StageID:     uuid.UUID(s.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			EntityID:    uuid.UUID(entityID),
		})
	}

	g.logger.Info("Player removed from stage",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("stage", s.Name),
		logger.Int("stage_players", s.PlayerCount()),
	)
}

func (g *Game) handleEntityDied(evt stage.EntityDiedEvent) {
	stg, ok := g.stages[evt.StageID]
	if !ok {
		return
	}

	if g.lootSys != nil {
		g.lootSys.GenerateForCreature(stg, evt.EntityID)
	}

	recipients := g.router.stageRecipients(stg, character.CharacterID{})
	if len(recipients) == 0 {
		return
	}

	g.bus.Publish(gameevents.EntityDied{
		Recipients: recipients,
		StageID:    uuid.UUID(evt.StageID),
		EntityID:   uuid.UUID(evt.EntityID),
		KillerID:   uuid.UUID(evt.KillerEntityID),
	})
}

func (g *Game) handlePlayerRespawn(evt stage.PlayerRespawnEvent) {
	if evt.FromStage == nil {
		return
	}
	currentStage, ok := g.stages[evt.FromStage.ID]
	if !ok || currentStage != evt.FromStage {
		clearRespawnRequested(evt.FromStage, evt.EntityID)
		return
	}

	sess, ok := g.sessions.getByPlayer(evt.CharacterID)
	if !ok || sess.player == nil || sess.state != sessionStateStageLoaded || sess.stageID != currentStage.ID || sess.player.EntityID != evt.EntityID {
		clearRespawnRequested(currentStage, evt.EntityID)
		return
	}

	destStage, ok := g.stages[evt.ToStageID]
	if !ok {
		g.logger.Error("Respawn destination stage not found",
			logger.String("character_id", evt.CharacterID.String()),
			logger.String("stage_id", evt.ToStageID.String()),
		)
		clearRespawnRequested(currentStage, evt.EntityID)
		return
	}

	spawn := evt.ToSpawnPoint
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	}
	if _, ok := destStage.SpawnPoints[spawn]; !ok {
		g.logger.Error("Invalid respawn spawn point",
			logger.String("character_id", evt.CharacterID.String()),
			logger.String("stage", destStage.Name),
			logger.String("spawn", string(spawn)),
		)
		clearRespawnRequested(currentStage, evt.EntityID)
		return
	}

	if currentStage.ID == destStage.ID {
		g.relocateInStage(currentStage, sess, spawn)
		return
	}

	currentStage.Events.Emit(stage.StageTransitionEvent{
		FromStage:     currentStage,
		TargetID:      evt.EntityID,
		CharacterID:   evt.CharacterID,
		TargetStageID: destStage.ID,
		TargetSpawn:   spawn,
	})
}

func (g *Game) relocateInStage(s *stage.Stage, sess *playerSession, spawn stage.SpawnPointID) {
	if s == nil || sess == nil || sess.player == nil {
		return
	}
	entityID := sess.player.EntityID
	if err := s.RespawnPlayer(sess.player, spawn); err != nil {
		g.logger.Error("Failed to respawn player in same stage",
			logger.String("character_id", sess.player.ID.String()),
			logger.String("stage", s.Name),
			logger.Err(err),
		)
		clearRespawnRequested(s, entityID)
		return
	}

	tr, ok := stage.Get[stage.Transform](s.ECS, entityID)
	if !ok {
		return
	}

	if recipients := g.router.stageRecipients(s, character.CharacterID{}); len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerRespawned{
			Recipients:  recipients,
			StageID:     uuid.UUID(s.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			EntityID:    uuid.UUID(entityID),
			Position: gameevents.Vec3{
				X: tr.Position.X,
				Y: tr.Position.Y,
				Z: tr.Position.Z,
			},
			Rotation: gameevents.Quat{
				X: tr.Rotation.X,
				Y: tr.Rotation.Y,
				Z: tr.Rotation.Z,
				W: tr.Rotation.W,
			},
		})
	}
	publishPlayerResources(g.bus, s, sess, true, true)
}

func (g *Game) handleStageTransition(evt stage.StageTransitionEvent) {
	if evt.FromStage == nil {
		return
	}
	sess, ok := g.sessions.getByPlayer(evt.CharacterID)
	if !ok || sess.player == nil {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		return
	}
	if sess.state != sessionStateStageLoaded ||
		sess.stageID != evt.FromStage.ID ||
		sess.player.EntityID != evt.TargetID {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		return
	}

	destStage, ok := g.stages[evt.TargetStageID]
	if !ok {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		if sess.disconnectedAt.IsZero() {
			g.router.reject(sess.sessionID, "", gameevents.RejectionStageNotFound, "Destination stage does not exist.")
		}
		return
	}

	spawn := evt.TargetSpawn
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	}
	if _, ok := destStage.SpawnPoints[spawn]; !ok {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		g.logger.Error("Invalid transition spawn point",
			logger.String("stage", destStage.Name),
			logger.String("spawn", string(spawn)),
		)
		return
	}

	if evt.FromStage.ID == destStage.ID {
		g.relocateInStage(evt.FromStage, sess, spawn)
		return
	}

	entityID := sess.player.EntityID
	recipients := g.router.stageRecipients(evt.FromStage, sess.player.ID)
	evt.FromStage.RemovePlayer(sess.player.ID)
	g.cleanupCombatForDepartedPlayer(evt.FromStage, entityID, recipients)
	if len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerLeftStage{
			Recipients:  recipients,
			StageID:     uuid.UUID(evt.FromStage.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			EntityID:    uuid.UUID(entityID),
		})
	}

	sess.stageID = stage.StageID{}
	sess.pendingStageID = destStage.ID
	sess.pendingSpawn = spawn
	sess.state = sessionStateStageLoading

	if sess.disconnectedAt.IsZero() {
		g.bus.Publish(gameevents.StageLoadAssigned{
			SessionID: sess.sessionID,
			StageID:   uuid.UUID(destStage.ID),
			StageName: destStage.Name,
		})
	}

	g.logger.Info("Player transitioning stage",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("from_stage", evt.FromStage.Name),
		logger.String("to_stage", destStage.Name),
	)
}

func (g *Game) cleanupCombatForDepartedPlayer(s *stage.Stage, departedID stage.EntityID, recipients []uuid.UUID) {
	if s == nil || departedID == uuid.Nil || g.attackSys == nil {
		return
	}
	stopped := g.attackSys.ClearTarget(s, departedID)
	for _, attackerID := range stopped {
		if g.aiSys != nil {
			g.aiSys.OnCombatEnded(s, attackerID)
		}
		if len(recipients) > 0 && g.bus != nil {
			g.bus.Publish(gameevents.AttackStopped{
				Recipients: recipients,
				StageID:    uuid.UUID(s.ID),
				AttackerID: uuid.UUID(attackerID),
				TargetID:   uuid.UUID(departedID),
			})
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
