package game

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	"github.com/google/uuid"
)

const (
	defaultTickRateHz         = 20
	defaultInboxBufferSize    = 256
	defaultTickLagWarnPercent = 0.5
)

type Options struct {
	TickRateHz         int
	DataDir            string
	DefaultStage       string
	InboxBufferSize    int
	TickLagWarnPercent float64
	Logger             *logger.Logger
}

type gameState uint8

const (
	gameStateIdle gameState = iota
	gameStateStarted
	gameStateRunning
	gameStateStopped
)

type Transport interface {
	Send(id network.ClientID, msg protocol.Message) bool
	SendSnapshot(id network.ClientID, msg protocol.Message)
}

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
	transport          Transport

	stages         map[stage.StageID]*stage.Stage
	defaultStageID stage.StageID
	sessions       *sessionRegistry
	events         *stage.EventBus
	router         *router
	tickSystems    []tickSystem
	inbox          chan func()

	mu        sync.Mutex
	state     gameState
	stopCh    chan struct{}
	stoppedCh chan struct{}
	stopOnce  sync.Once
}

func New(opts Options, transport Transport) *Game {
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
	events := stage.NewEventBus()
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
		transport:          transport,
		stages:             stages,
		sessions:           sessions,
		events:             events,
		tickSystems: []tickSystem{
			movementSys,
		},
		inbox:     make(chan func(), inboxBufferSize),
		stopCh:    make(chan struct{}),
		stoppedCh: make(chan struct{}),
	}
	g.router = &router{
		transport: transport,
		sessions:  sessions,
		stages:    stages,
		tick:      &g.tick,
		movement:  movementSys,
		door:      doorSys,
		dialogue:  dialogueSys,
		logger:    log,
	}

	stage.On(events, g.handleStageTransition)
	return g
}

func (g *Game) Start(_ context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.state != gameStateIdle {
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
	g.state = gameStateStarted

	g.logger.Info("Game data loaded",
		logger.Int("stages", len(g.stages)),
		logger.String("default_stage", defStage.Name),
	)
	return nil
}

func (g *Game) Run(ctx context.Context) error {
	g.mu.Lock()
	if g.state != gameStateStarted {
		g.mu.Unlock()
		if g.state == gameStateIdle {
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

func (g *Game) OnConnect(id network.ClientID, identity auth.Identity) {
	g.enqueue(func() {
		g.handleConnect(id, identity)
	})
}

func (g *Game) OnMessage(_ context.Context, id network.ClientID, msg protocol.Message) {
	g.enqueue(func() {
		g.router.handle(id, msg)
	})
}

func (g *Game) OnDisconnect(id network.ClientID, _ auth.Identity) {
	g.enqueue(func() {
		g.handleDisconnect(id)
	})
}

func (g *Game) enqueue(fn func()) {
	select {
	case <-g.stopCh:
		return
	default:
	}
	select {
	case <-g.stopCh:
	case g.inbox <- fn:
	default:
		g.logger.Warn("Game inbox full, dropping task")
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
	g.drainInbox()
	g.events.Close()
}

func (g *Game) drainInbox() {
	for {
		select {
		case task := <-g.inbox:
			task()
		default:
			return
		}
	}
}

func (g *Game) step(dt float64) {
	select {
	case <-g.stopCh:
		return
	default:
	}

	g.drainInbox()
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

func (g *Game) handleConnect(clientID network.ClientID, identity auth.Identity) {
	defStage, ok := g.stages[g.defaultStageID]
	if !ok {
		g.logger.Error("Default stage not found on client connect",
			logger.String("client_id", clientID.String()),
			logger.String("default_stage_id", g.defaultStageID.String()),
		)
		return
	}

	playerID := stage.PlayerID(identity.AccountID)
	name := identity.Username
	if name == "" {
		name = "Adventurer-" + uuid.UUID(playerID).String()[:6]
	}

	sess := &playerSession{
		clientID: clientID,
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

	loadEvt, err := protocol.NewEvent(protocol.ActionStageLoad, protocol.LoadStagePayload{
		StageID:   defStage.ID.String(),
		StageName: defStage.Name,
	})
	if err != nil {
		g.logger.Error("Failed to encode stage.load event", logger.Err(err))
		return
	}
	g.router.send(clientID, loadEvt)

	g.logger.Info("Player connected to game",
		logger.String("player_id", playerID.String()),
		logger.String("player_name", name),
		logger.String("pending_stage", defStage.Name),
	)
}

func (g *Game) handleDisconnect(clientID network.ClientID) {
	sess := g.sessions.removeByClient(clientID)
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

	var entityIDStr string
	if sess.player.EntityID != uuid.Nil {
		entityIDStr = sess.player.EntityID.String()
	}
	s.RemovePlayer(sess.player.ID)

	leftMsg, err := protocol.NewEvent(protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
		StageID:  s.ID.String(),
		PlayerID: sess.player.ID.String(),
		EntityID: entityIDStr,
	})
	if err == nil {
		g.router.broadcastStage(s, leftMsg, sess.player.ID)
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
		g.router.send(sess.clientID, protocol.NewError("", protocol.ErrStageNotFound, "Destination stage does not exist."))
		return
	}

	var entityIDStr string
	if sess.player.EntityID != uuid.Nil {
		entityIDStr = sess.player.EntityID.String()
	}
	evt.FromStage.RemovePlayer(sess.player.ID)

	leftMsg, err := protocol.NewEvent(protocol.ActionPlayerLeft, protocol.PlayerLeftPayload{
		StageID:  evt.FromStage.ID.String(),
		PlayerID: sess.player.ID.String(),
		EntityID: entityIDStr,
	})
	if err != nil {
		g.logger.Error("Failed to encode player.left event", logger.Err(err))
	} else {
		g.router.broadcastStage(evt.FromStage, leftMsg, sess.player.ID)
	}

	spawn := evt.TargetSpawn
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	}
	sess.stageID = stage.StageID{}
	sess.pendingStageID = destStage.ID
	sess.pendingSpawn = spawn
	sess.state = sessionStateStageLoading

	loadEvt, err := protocol.NewEvent(protocol.ActionStageLoad, protocol.LoadStagePayload{
		StageID:   destStage.ID.String(),
		StageName: destStage.Name,
	})
	if err != nil {
		g.logger.Error("Failed to encode stage.load transition event", logger.Err(err))
		return
	}
	g.router.send(sess.clientID, loadEvt)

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
		snapMsg, err := protocol.NewEvent(protocol.ActionSnapshot, buildStageSnapshot(s, g.tick))
		if err != nil {
			g.logger.Error("Failed to encode stage snapshot", logger.String("stage", s.Name), logger.Err(err))
			continue
		}
		g.router.broadcastStageSnapshot(s, snapMsg)
	}
}
