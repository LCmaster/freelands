package app_test

import (
	"context"
	"errors"
	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/google/uuid"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAppShutdownOrderingQuiescenceAndBusLifecycle(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	var (
		mu                   sync.Mutex
		discCount            int
		quiescentDuringDisc  bool
		busOpenDuringDisc    bool
		postCloseEventsCount atomic.Int32
	)

	events.On(bus, func(_ netevents.SessionDisconnected) {
		mu.Lock()
		discCount++
		quiescentDuringDisc = netMod.IsQuiescent()
		mu.Unlock()
		// While Network handler publishes SessionDisconnected, bus must still accept StageLoad/events.
		bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "probe", Success: true})
	})
	events.On(bus, func(evt gameevents.MoveResolved) {
		if evt.CorrelationID == "probe" {
			mu.Lock()
			busOpenDuringDisc = true
			mu.Unlock()
		}
		if evt.CorrelationID == "after-close" {
			postCloseEventsCount.Add(1)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	waitNetworkReady(t, netMod, cancel)

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")

	cancel()
	if err := <-runDone; err != nil {
		t.Fatalf("App.Run returned error: %v", err)
	}

	if !netMod.IsQuiescent() {
		t.Fatal("expected Network to be quiescent after App.Run shutdown")
	}

	mu.Lock()
	gotDisc := discCount
	gotQuiescentDuringDisc := quiescentDuringDisc
	gotBusOpenDuringDisc := busOpenDuringDisc
	mu.Unlock()

	if gotDisc != 1 {
		t.Fatalf("expected 1 SessionDisconnected during shutdown, got %d", gotDisc)
	}
	if gotQuiescentDuringDisc {
		t.Fatal("expected Network NOT to report quiescent before SessionDisconnected publication returned")
	}
	if !gotBusOpenDuringDisc {
		t.Fatal("expected shared bus to remain open during SessionDisconnected publication")
	}

	// Verify shared bus was closed only after modules stopped.
	bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after-close", Success: true})
	if got := postCloseEventsCount.Load(); got != 0 {
		t.Fatalf("expected closed bus to drop post-shutdown events, got %d", got)
	}

	// Repeated Stop calls after App.Run shutdown remain idempotent and safe.
	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("repeated network.Stop failed: %v", err)
	}
	if err := gameMod.Stop(context.Background()); err != nil {
		t.Fatalf("repeated game.Stop failed: %v", err)
	}
}

func TestAppEmergencyShutdownWhenNetworkTimesOut(t *testing.T) {
	bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
	const shutdownBudget = 80 * time.Millisecond
	a, err := app.New(app.Options{ShutdownTimeout: shutdownBudget, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	discEntered := make(chan struct{})
	releaseDisc := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() { close(releaseDisc) })
	}
	t.Cleanup(release)

	var discWG sync.WaitGroup
	discWG.Add(1)
	events.On(bus, func(_ netevents.SessionDisconnected) {
		close(discEntered)
		<-releaseDisc
		discWG.Done()
	})

	var postCloseEventsCount atomic.Int32
	events.On(bus, func(evt gameevents.MoveResolved) {
		if evt.CorrelationID == "after-emergency-close" {
			postCloseEventsCount.Add(1)
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	waitNetworkReady(t, netMod, cancel)

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")

	start := time.Now()
	cancel()

	var runErr error
	select {
	case runErr = <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("App.Run hung instead of entering bounded emergency shutdown")
	}
	elapsed := time.Since(start)

	if !errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || !errors.Is(runErr, app.ErrNetworkShutdownTimeout) {
		t.Fatalf("expected ErrIncompleteNetworkShutdown + ErrNetworkShutdownTimeout on network quiescence timeout, got %v", runErr)
	}
	if errors.Is(runErr, app.ErrIncompleteGameShutdown) {
		t.Fatalf("expected Game EmergencyStop to complete cleanly within its reserved half-budget, got %v", runErr)
	}
	status := netMod.ShutdownStatus()
	if netMod.IsQuiescent() || status.Quiescent || status.WSQuiesced || status.ActiveWSConns != 1 {
		t.Fatalf("expected Network unwinding with 1 active WS conn, got %+v", status)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("expected bounded shutdown near %s, took %s", shutdownBudget, elapsed)
	}

	bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after-emergency-close", Success: true})
	if got := postCloseEventsCount.Load(); got != 0 {
		t.Fatalf("expected shared bus closed after App.Run emergency exit, got %d", got)
	}

	<-discEntered
	release()
	discWG.Wait()
}

func TestAppGameFatalOverflowCoordinatesNetworkBeforeGameShutdown(t *testing.T) {
	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)
	// TickRateHz=1 guarantees 3 synchronous disconnect publishes overflow LifecycleInboxSize=2 before tick runs.
	gameMod := game.New(game.Options{
		TickRateHz:         1,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		LifecycleInboxSize: 2,
		Logger:             logger.Nop(),
	}, bus)
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	var (
		mu              sync.Mutex
		aldricSID       netevents.SessionID
		aldricDiscCount int
	)
	aldricConnected := make(chan struct{})
	aldricDiscEntered := make(chan struct{})
	releaseAldricDisc := make(chan struct{})
	var releaseOnce sync.Once
	releaseDisc := func() { releaseOnce.Do(func() { close(releaseAldricDisc) }) }
	t.Cleanup(releaseDisc)

	var discCompleted atomic.Bool
	faultedRejectionCh := make(chan gameevents.ActionRejected, 1)

	events.On(bus, func(evt netevents.SessionConnected) {
		mu.Lock()
		aldricSID = evt.SessionID
		mu.Unlock()
		close(aldricConnected)
	})
	events.On(bus, func(evt netevents.SessionDisconnected) {
		mu.Lock()
		isAldric := evt.SessionID == aldricSID
		if isAldric {
			aldricDiscCount++
		}
		mu.Unlock()
		if !isAldric {
			return
		}
		close(aldricDiscEntered)
		<-releaseAldricDisc
		discCompleted.Store(true)
	})
	events.On(bus, func(evt gameevents.ActionRejected) {
		if evt.CorrelationID == "probe-while-faulted" {
			select {
			case faultedRejectionCh <- evt:
			default:
			}
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	waitNetworkReady(t, netMod, cancel)

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")
	<-aldricConnected

	// Trigger lifecycle overflow deterministically via 3 synthetic distinct SessionDisconnected events.
	for range 3 {
		bus.Publish(netevents.SessionDisconnected{SessionID: netevents.NewSessionID(), AccountID: uuid.New()})
	}

	select {
	case <-gameMod.Fatal():
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Game.Fatal()")
	}
	if !gameMod.IsFaulted() || !errors.Is(gameMod.FatalErr(), game.ErrLifecycleOverflow) {
		t.Fatalf("expected faulted Game with ErrLifecycleOverflow, faulted=%v err=%v", gameMod.IsFaulted(), gameMod.FatalErr())
	}

	// App must stop Network first, which closes Aldric's WS handler and triggers Aldric's SessionDisconnected.
	select {
	case <-aldricDiscEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("App did not initiate Network shutdown after Game.Fatal()")
	}

	// While Aldric's WS handler is kept alive at the barrier, Network is not quiescent and Game inbox must remain open.
	if netMod.IsQuiescent() {
		t.Fatal("Network reported quiescent prematurely while WS handler still in SessionDisconnected")
	}
	select {
	case err := <-runDone:
		t.Fatalf("App.Run exited prematurely before Network quiesced: %v", err)
	default:
	}

	// Game is still subscribed & faulted (not closed): a gameplay probe returns ActionRejected{RejectionServerBusy} over open bus.
	mu.Lock()
	sidCopy := aldricSID
	mu.Unlock()
	bus.Publish(gameevents.MoveRequested{SessionID: sidCopy, CorrelationID: "probe-while-faulted", X: 21, Z: 20})
	select {
	case rej := <-faultedRejectionCh:
		if rej.Code != gameevents.RejectionServerBusy {
			t.Fatalf("expected RejectionServerBusy while faulted, got %+v", rej)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected Game to remain subscribed (faulted, not closed) while Network shuts down")
	}

	// Release Aldric's WS handler -> Network finishes quiescence -> Game completes shutdown -> App returns original fatal error.
	releaseDisc()

	var runErr error
	select {
	case runErr = <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for App.Run completion after releasing handler")
	}

	if !errors.Is(runErr, game.ErrLifecycleOverflow) {
		t.Fatalf("expected App.Run to return game.ErrLifecycleOverflow, got %v", runErr)
	}
	if errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || errors.Is(runErr, app.ErrIncompleteGameShutdown) {
		t.Fatalf("did not expect incomplete shutdown errors, got %v", runErr)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected Network quiescent after App.Run finished")
	}
	if !discCompleted.Load() {
		t.Fatal("expected Aldric disconnect publication to finish before App shutdown returned")
	}
	mu.Lock()
	gotCount := aldricDiscCount
	mu.Unlock()
	if gotCount != 1 {
		t.Fatalf("expected 1 SessionDisconnected for Aldric, got %d", gotCount)
	}
}

func TestAppConcurrentSignalAndGameFatalPreservesFatalError(t *testing.T) {
	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)
	gameMod := game.New(game.Options{
		TickRateHz:         1,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		LifecycleInboxSize: 2,
		Logger:             logger.Nop(),
	}, bus)
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	waitNetworkReady(t, netMod, cancel)

	_ = dialAndEnterStage(t, "http://"+netMod.Addr(), netMod.Addr(), "Aldric")

	startGate := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-startGate
		for range 3 {
			bus.Publish(netevents.SessionDisconnected{SessionID: netevents.NewSessionID(), AccountID: uuid.New()})
		}
	}()
	go func() {
		defer wg.Done()
		<-startGate
		cancel()
	}()
	close(startGate)
	wg.Wait()

	var runErr error
	select {
	case runErr = <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for App.Run completion under concurrent triggers")
	}

	if !errors.Is(runErr, game.ErrLifecycleOverflow) {
		t.Fatalf("expected App.Run to preserve game.ErrLifecycleOverflow when signal and fatal race, got %v", runErr)
	}
	if errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || errors.Is(runErr, app.ErrIncompleteGameShutdown) {
		t.Fatalf("did not expect incomplete shutdown error, got %v", runErr)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected Network quiescent")
	}
}

type stubFailListener struct {
	net.Listener
	acceptTrigger chan error
	closeErr      error
	closeOnce     sync.Once
}

func (l *stubFailListener) Accept() (net.Conn, error) {
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		c, err := l.Listener.Accept()
		ch <- res{c: c, err: err}
	}()
	select {
	case r := <-ch:
		return r.c, r.err
	case err := <-l.acceptTrigger:
		return nil, err
	}
}

func (l *stubFailListener) Close() error {
	l.closeOnce.Do(func() {
		_ = l.Listener.Close()
	})
	return l.closeErr
}

func TestAppNetworkShutdownNonTimeoutFailureAndFatalAccept(t *testing.T) {
	t.Run("non-timeout Network.Stop failure enters emergency stop without ErrNetworkShutdownTimeout", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errCloseFail := errors.New("listener close failure")
		fl := &stubFailListener{Listener: rawLn, closeErr: errCloseFail}

		bus := events.NewBus()
		var postCloseCount atomic.Int32
		events.On(bus, func(_ gameevents.MoveResolved) {
			postCloseCount.Add(1)
		})

		authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
		charSvc := character.New(character.NewMemoryCharacterStore())
		netMod := network.New(network.Options{
			Host:           "127.0.0.1",
			Port:           0,
			Listener:       fl,
			AllowedOrigins: []string{"*"},
			Logger:         logger.Nop(),
		}, bus, authSvc, charSvc)
		gameMod := game.New(game.Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		runDone := make(chan error, 1)
		go func() {
			runDone <- a.Run(ctx)
		}()
		waitNetworkReady(t, netMod, cancel)
		cancel()

		runErr := <-runDone
		if !errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || !errors.Is(runErr, errCloseFail) {
			t.Fatalf("expected ErrIncompleteNetworkShutdown wrapping errCloseFail, got %v", runErr)
		}
		if errors.Is(runErr, app.ErrNetworkShutdownTimeout) {
			t.Fatalf("non-timeout failure must not wrap ErrNetworkShutdownTimeout, got %v", runErr)
		}
		bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after", Success: true})
		if postCloseCount.Load() != 0 {
			t.Fatalf("expected bus closed strictly last, got %d deliveries", postCloseCount.Load())
		}
	})

	t.Run("Network.Run fatal error coordinates clean shutdown and closes bus last", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errAcceptFatal := errors.New("fatal accept error")
		fl := &stubFailListener{Listener: rawLn, acceptTrigger: make(chan error, 1)}

		bus := events.NewBus()
		var postCloseCount atomic.Int32
		events.On(bus, func(_ gameevents.MoveResolved) {
			postCloseCount.Add(1)
		})

		authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
		charSvc := character.New(character.NewMemoryCharacterStore())
		netMod := network.New(network.Options{
			Host:           "127.0.0.1",
			Port:           0,
			Listener:       fl,
			AllowedOrigins: []string{"*"},
			Logger:         logger.Nop(),
		}, bus, authSvc, charSvc)
		gameMod := game.New(game.Options{
			TickRateHz:   20,
			DataDir:      "../../../data",
			DefaultStage: "town_square",
			Logger:       logger.Nop(),
		}, bus)
		a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		runDone := make(chan error, 1)
		go func() {
			runDone <- a.Run(ctx)
		}()
		waitNetworkReady(t, netMod, cancel)

		fl.acceptTrigger <- errAcceptFatal

		var runErr error
		select {
		case runErr = <-runDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for App.Run after fatal Accept error")
		}
		if !errors.Is(runErr, errAcceptFatal) {
			t.Fatalf("expected fatal accept error preserved, got %v", runErr)
		}
		if errors.Is(runErr, app.ErrIncompleteNetworkShutdown) || errors.Is(runErr, app.ErrIncompleteGameShutdown) {
			t.Fatalf("unexpected incomplete shutdown error on clean teardown, got %v", runErr)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent")
		}
		bus.Publish(gameevents.MoveResolved{SessionID: netevents.NewSessionID(), CorrelationID: "after", Success: true})
		if postCloseCount.Load() != 0 {
			t.Fatalf("expected bus closed after fatal network teardown")
		}
	})
}

func TestAppImmediateCancelStartupShutdownRace(t *testing.T) {
	for range 10 {
		bus, netMod, gameMod := newTestModules(t, 0, "../../../data")
		a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, bus, netMod, gameMod)
		if err != nil {
			t.Fatalf("app.New failed: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		if err := a.Run(ctx); err != nil {
			t.Fatalf("expected immediate cancelled Run to shut down cleanly with nil, got %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent after immediate cancel")
		}
	}
}
