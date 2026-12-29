package game

import (
	"context"
	"errors"
	"time"

	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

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
