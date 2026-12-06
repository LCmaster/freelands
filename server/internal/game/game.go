package game

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/google/uuid"
)

const (
	defaultTickRateHz         = 20
	defaultInboxBufferSize    = 256
	defaultTickLagWarnPercent = 0.5
)

type Options struct {
	TickRateHz          int
	DataDir             string
	DefaultStage        string
	InboxBufferSize     int
	MaxSessionInboxSize int
	TickLagWarnPercent  float64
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
	sessions       *sessionRegistry
	events         *stage.EventBus
	router         *router
	tickSystems    []tickSystem
	inbox          *gameInbox

	mu        sync.Mutex
	state     gameState
	unsubs    []func()
	stopCh    chan struct{}
	stoppedCh chan struct{}
	stopOnce  sync.Once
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
	movementSys := systems.NewMovement()
	doorSys := systems.NewDoor()
	dialogueSys := systems.NewDialogue()

	g := &Game{
		dataDir:            opts.DataDir,
		defaultStage:       opts.DefaultStage,
		tickRateHz:         tickRateHz,
		tickLagWarnPercent: lagWarnPercent,
		logger:             log,
		bus:                bus,
		stages:             stages,
		sessions:           sessions,
		events:             gameEvents,
		tickSystems: []tickSystem{
			movementSys,
		},
		inbox:     newGameInbox(inboxBufferSize, opts.MaxSessionInboxSize),
		stopCh:    make(chan struct{}),
		stoppedCh: make(chan struct{}),
	}
	g.router = &router{
		bus:      bus,
		sessions: sessions,
		stages:   stages,
		tick:     &g.tick,
		movement: movementSys,
		door:     doorSys,
		dialogue: dialogueSys,
		logger:   log,
	}

	stage.On(gameEvents, g.handleStageTransition)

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

	catalog, err := stage.LoadCatalog(g.dataDir)
	if err != nil {
		return fmt.Errorf("load world data: %w", err)
	}
	defStage, err := catalog.ResolveStage(g.defaultStage)
	if err != nil {
		return fmt.Errorf("resolve default stage %q: %w", g.defaultStage, err)
	}

	for _, s := range catalog.Stages {
		s.Events = g.events
		g.stages[s.ID] = s
	}
	g.defaultStageID = defStage.ID
	g.events.Seal()
	g.subscribeLocked()
	g.state = gameStateStarted

	g.logger.Info("Game data loaded",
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
	)
}

func (g *Game) Run(ctx context.Context) error {
	g.mu.Lock()
	state := g.state
	if state != gameStateStarted {
		g.mu.Unlock()
		if state == gameStateIdle {
			return errors.New("game: must be started before Run")
		}
		return errors.New("game: already running or stopped")
	}
	g.state = gameStateRunning
	g.mu.Unlock()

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

	for {
		select {
		case <-ctx.Done():
			g.logger.Info("Game simulation stopping")
			return nil
		case <-g.stopCh:
			g.logger.Info("Game simulation stopping")
			return nil
		case <-ticker.C:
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

func (g *Game) Stop(ctx context.Context) error {
	g.requestStop()

	g.mu.Lock()
	if g.state == gameStateIdle || g.state == gameStateStarted {
		g.state = gameStateStopped
		g.mu.Unlock()
		g.finalizeShutdown()
		close(g.stoppedCh)
		return nil
	}
	g.mu.Unlock()

	select {
	case <-g.stoppedCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *Game) enqueueLifecycle(kind inboxItemKind, name string, sessionID uuid.UUID, fn func()) {
	g.inbox.enqueue(inboxItem{
		kind:      kind,
		name:      name,
		sessionID: sessionID,
		run:       fn,
	})
}

func (g *Game) enqueueGameplay(name string, sessionID uuid.UUID, correlationID string, fn func()) {
	out := g.inbox.enqueue(inboxItem{
		kind:          inboxKindGameplay,
		name:          name,
		sessionID:     sessionID,
		correlationID: correlationID,
		run:           fn,
	})
	switch out.result {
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
}

func (g *Game) requestStop() {
	g.stopOnce.Do(func() {
		close(g.stopCh)
	})
}

func (g *Game) finalizeRun() {
	g.requestStop()
	g.finalizeShutdown()

	g.mu.Lock()
	g.state = gameStateStopped
	close(g.stoppedCh)
	g.mu.Unlock()
}

func (g *Game) finalizeShutdown() {
	g.unsubscribe()
	pending := g.inbox.closeAndDrain()
	// Run pending disconnects only; network has closed client sockets and unsubscribed,
	// so queued gameplay actions and unstarted connects are skipped.
	for _, item := range pending {
		if item.kind == inboxKindDisconnect && item.run != nil {
			item.run()
		}
	}
	clear(pending)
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

func (g *Game) drainTickBatch() {
	batch := g.inbox.takeBatch()
	if batch == nil {
		return
	}
	defer g.inbox.releaseBatch(batch)

	for _, item := range batch {
		if item.run != nil {
			item.run()
		}
	}
}

func (g *Game) step(dt float64) {
	select {
	case <-g.stopCh:
		return
	default:
	}

	g.drainTickBatch()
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

func (g *Game) handleConnect(evt netevents.SessionConnected) {
	defStage, ok := g.stages[g.defaultStageID]
	if !ok {
		g.logger.Error("Default stage not found on session connect",
			logger.String("session_id", evt.SessionID.String()),
			logger.String("default_stage_id", g.defaultStageID.String()),
		)
		return
	}

	playerID := stage.PlayerID(evt.AccountID)
	name := evt.Username
	if name == "" {
		name = "Adventurer-" + uuid.UUID(playerID).String()[:6]
	}

	sess := &playerSession{
		sessionID: evt.SessionID,
		player: &stage.Player{
			ID:   playerID,
			Name: name,
		},
		pendingStageID: defStage.ID,
		pendingSpawn:   stage.DefaultSpawnPoint,
		state:          sessionStateStageLoading,
	}
	if evicted := g.sessions.add(sess); evicted != nil {
		g.removePlayerFromStage(evicted)
	}

	g.bus.Publish(gameevents.StageLoadAssigned{
		SessionID: evt.SessionID,
		StageID:   uuid.UUID(defStage.ID),
		StageName: defStage.Name,
	})

	g.logger.Info("Player connected to game",
		logger.String("player_id", playerID.String()),
		logger.String("player_name", name),
		logger.String("pending_stage", defStage.Name),
	)
}

func (g *Game) handleDisconnect(sessionID netevents.SessionID) {
	sess := g.sessions.removeBySession(sessionID)
	if sess == nil {
		return
	}
	g.removePlayerFromStage(sess)
}

func (g *Game) removePlayerFromStage(sess *playerSession) {
	if sess.state != sessionStateStageLoaded {
		return
	}
	s, ok := g.stages[sess.stageID]
	if !ok {
		return
	}

	entityID := sess.player.EntityID
	s.RemovePlayer(sess.player.ID)

	if recipients := g.router.stageRecipients(s, sess.player.ID); len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerLeftStage{
			Recipients: recipients,
			StageID:    uuid.UUID(s.ID),
			PlayerID:   uuid.UUID(sess.player.ID),
			EntityID:   uuid.UUID(entityID),
		})
	}

	g.logger.Info("Player removed from stage",
		logger.String("player_id", sess.player.ID.String()),
		logger.String("stage", s.Name),
		logger.Int("stage_players", s.PlayerCount()),
	)
}

func (g *Game) handleStageTransition(evt stage.StageTransitionEvent) {
	sess, ok := g.sessions.getByPlayer(evt.PlayerID)
	if !ok {
		return
	}
	destStage, ok := g.stages[evt.TargetStageID]
	if !ok {
		g.router.reject(sess.sessionID, "", gameevents.RejectionStageNotFound, "Destination stage does not exist.")
		return
	}

	entityID := sess.player.EntityID
	evt.FromStage.RemovePlayer(sess.player.ID)

	if recipients := g.router.stageRecipients(evt.FromStage, sess.player.ID); len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerLeftStage{
			Recipients: recipients,
			StageID:    uuid.UUID(evt.FromStage.ID),
			PlayerID:   uuid.UUID(sess.player.ID),
			EntityID:   uuid.UUID(entityID),
		})
	}

	spawn := evt.TargetSpawn
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	}
	sess.stageID = stage.StageID{}
	sess.pendingStageID = destStage.ID
	sess.pendingSpawn = spawn
	sess.state = sessionStateStageLoading

	g.bus.Publish(gameevents.StageLoadAssigned{
		SessionID: sess.sessionID,
		StageID:   uuid.UUID(destStage.ID),
		StageName: destStage.Name,
	})

	g.logger.Info("Player transitioning stage",
		logger.String("player_id", sess.player.ID.String()),
		logger.String("from_stage", evt.FromStage.Name),
		logger.String("to_stage", destStage.Name),
	)
}

func (g *Game) broadcastSnapshots() {
	for _, s := range g.stages {
		if !s.IsActive() {
			continue
		}
		recipients := g.router.stageRecipients(s, stage.PlayerID{})
		if len(recipients) == 0 {
			continue
		}
		g.bus.Publish(gameevents.StageSnapshotUpdated{
			Recipients: recipients,
			StageID:    uuid.UUID(s.ID),
			Tick:       g.tick,
			Entities:   buildStageEntities(s),
			Reliable:   false,
		})
	}
}
