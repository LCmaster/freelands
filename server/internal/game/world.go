package game

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/event"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
)

const (
	defaultTickRateHz  = 20
	inboxBufferSize    = 256
	tickLagWarnPercent = 0.5
)

type worldState uint8

const (
	worldStateIdle worldState = iota
	worldStateRunning
	worldStateClosing
	worldStateStopped
)

type System interface {
	Name() string
}

type CommandSystem interface {
	System
	RegisterCommands(d *command.Dispatcher)
}

type EventSystem interface {
	System
	RegisterEvents(d *event.Dispatcher)
}

type World struct {
	tickRateHz     int
	tick           uint64
	defaultStageID StageID

	stages        map[StageID]*Stage
	clients       map[ClientID]*Client
	playerClients map[PlayerID]*Client

	inbox             chan func()
	commands          *command.Dispatcher
	events            *event.Dispatcher
	systems           *ecs.Schedule[*Stage]
	registeredSystems map[string]struct{}
	pendingResponses  []pendingResponse
	sealed            bool

	lifecycleMu sync.Mutex
	state       worldState
	stopCh      chan struct{}
	stoppedCh   chan struct{}
	stopOnce    sync.Once
}

func NewWorld(cfg config.GameConfig) *World {
	tickRateHz := cfg.TickRateHz
	if tickRateHz <= 0 {
		tickRateHz = defaultTickRateHz
	}
	w := &World{
		tickRateHz:        tickRateHz,
		stages:            make(map[StageID]*Stage),
		clients:           make(map[ClientID]*Client),
		playerClients:     make(map[PlayerID]*Client),
		inbox:             make(chan func(), inboxBufferSize),
		commands:          command.NewDispatcher(),
		events:            event.NewDispatcher(),
		systems:           ecs.NewSchedule[*Stage](),
		registeredSystems: make(map[string]struct{}),
		stopCh:            make(chan struct{}),
		stoppedCh:         make(chan struct{}),
	}
	w.registerWorldCommands()
	w.bindEvents()
	return w
}

func (w *World) AddSystem(sys System, opts ...ecs.OrderOption[*Stage]) {
	if w.sealed {
		panic("world: cannot register systems after simulation has started")
	}
	if sys == nil {
		panic("world: cannot register nil system")
	}
	name := sys.Name()
	if name == "" {
		panic("world: system name cannot be empty")
	}
	if _, exists := w.registeredSystems[name]; exists {
		panic(fmt.Sprintf("world: duplicate system %q", name))
	}

	wired := false
	if tickSys, ok := sys.(ecs.System[*Stage]); ok {
		w.systems.Add(tickSys, opts...)
		wired = true
	} else if len(opts) > 0 {
		panic(fmt.Sprintf("world: ordering options are only valid for tickable systems (%q)", name))
	}

	if cmdSys, ok := sys.(CommandSystem); ok {
		cmdSys.RegisterCommands(w.commands)
		wired = true
	}
	if evtSys, ok := sys.(EventSystem); ok {
		evtSys.RegisterEvents(w.events)
		wired = true
	}

	if !wired {
		panic(fmt.Sprintf("world: system %q implements none of Tick, RegisterCommands, or RegisterEvents", name))
	}
	w.registeredSystems[name] = struct{}{}
}

func (w *World) AddStage(stage *Stage) {
	if stage == nil {
		return
	}
	stage.Events = w.events
	w.stages[stage.ID] = stage
	if w.defaultStageID.IsNil() {
		w.defaultStageID = stage.ID
	}
}

func (w *World) SetDefaultStage(id StageID) {
	w.defaultStageID = id
}

func (w *World) AddClient(client *Client) {
	if client == nil {
		return
	}
	w.enqueue(func() {
		w.clients[client.ID] = client
	})
}

func (w *World) RemoveClient(clientID ClientID) {
	w.enqueue(func() {
		w.handleDisconnect(clientID)
	})
}

func (w *World) EnqueueMessage(clientID ClientID, msg protocol.Message) {
	w.enqueue(func() {
		w.handleMessage(clientID, msg)
	})
}

func (w *World) SubmitCommand(cmd command.Command) <-chan error {
	return w.commands.Submit(cmd)
}

func (w *World) enqueue(fn func()) {
	select {
	case <-w.stopCh:
		return
	default:
	}
	select {
	case <-w.stopCh:
	case w.inbox <- fn:
	default:
		slog.Warn("World inbox full, dropping task")
	}
}

func (w *World) requestStop() {
	w.stopOnce.Do(func() {
		close(w.stopCh)
	})
}

// Close requests world shutdown. If Run has not started, Close finalizes
// shutdown immediately; if Run is active, the simulation loop observes the
// request and performs final cleanup on its own goroutine. Use Wait or Done to
// wait for shutdown completion.
func (w *World) Close() {
	w.requestStop()

	w.lifecycleMu.Lock()
	if w.state != worldStateIdle {
		w.lifecycleMu.Unlock()
		return
	}
	w.state = worldStateClosing
	w.lifecycleMu.Unlock()

	w.finalizeShutdown()

	w.lifecycleMu.Lock()
	w.state = worldStateStopped
	close(w.stoppedCh)
	w.lifecycleMu.Unlock()
}

// Done returns a channel that is closed once the world has finished shutting down.
func (w *World) Done() <-chan struct{} {
	return w.stoppedCh
}

// Wait blocks until the world has finished shutting down.
func (w *World) Wait() {
	<-w.stoppedCh
}

func (w *World) finalizeFromRun() {
	w.requestStop()
	w.finalizeShutdown()

	w.lifecycleMu.Lock()
	w.state = worldStateStopped
	close(w.stoppedCh)
	w.lifecycleMu.Unlock()
}

func (w *World) finalizeShutdown() {
	w.drainInbox()
	w.commands.Close()
	w.deliverResponses()
}

func (w *World) Run(ctx context.Context) {
	w.lifecycleMu.Lock()
	if w.state != worldStateIdle {
		w.lifecycleMu.Unlock()
		<-w.stoppedCh
		return
	}
	w.state = worldStateRunning
	w.lifecycleMu.Unlock()

	defer w.finalizeFromRun()

	w.systems.Seal()
	w.commands.Seal()
	w.events.Seal()
	w.sealed = true

	tickDuration := time.Second / time.Duration(w.tickRateHz)
	dt := tickDuration.Seconds()
	lagThreshold := time.Duration(float64(tickDuration) * tickLagWarnPercent)

	ticker := time.NewTicker(tickDuration)
	defer ticker.Stop()

	slog.Info("World simulation started",
		slog.Int("tick_rate_hz", w.tickRateHz),
		slog.Int("stages", len(w.stages)),
		slog.String("systems", w.systems.Describe()),
	)

	for {
		select {
		case <-ctx.Done():
			slog.Info("World simulation stopping")
			return
		case <-w.stopCh:
			slog.Info("World simulation stopping")
			return
		default:
		}

		select {
		case <-ctx.Done():
			slog.Info("World simulation stopping")
			return
		case <-w.stopCh:
			slog.Info("World simulation stopping")
			return
		case task := <-w.inbox:
			task()
		case <-ticker.C:
			start := time.Now()
			w.Step(dt)
			if elapsed := time.Since(start); elapsed > lagThreshold {
				slog.Warn("World tick lag detected", slog.Duration("elapsed", elapsed), slog.Uint64("tick", w.tick))
			}
		}
	}
}

func (w *World) drainInbox() {
	for {
		select {
		case task := <-w.inbox:
			task()
		default:
			return
		}
	}
}

func (w *World) Step(dt float64) {
	select {
	case <-w.stopCh:
		return
	default:
	}

	w.drainInbox()
	w.tick++

	w.commands.Flush()
	w.deliverResponses()

	for _, stage := range w.stages {
		if !stage.IsActive() {
			continue
		}
		w.systems.Tick(stage, dt)
	}

	w.events.Flush()
	w.broadcastSnapshots()
}
