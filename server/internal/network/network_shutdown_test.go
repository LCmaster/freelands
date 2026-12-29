package network_test

import (
	"context"
	"errors"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAppShutdownClosesActiveWebSocketClients(t *testing.T) {
	netMod, _, obs, cancel, runDone := startTestApp(t, []string{"*"})

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login1 := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch1 := createTestCharacter(t, baseURL+"/api/characters", login1.Token, "Aldric")
	login2 := registerAndLogin(t, baseURL, "Lyra", "secretpass1")
	ch2 := createTestCharacter(t, baseURL+"/api/characters", login2.Token, "Lyra")

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()

	conn1, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login1.Token, ch1.ID.String())
	defer conn1.CloseNow()
	conn2, _ := dialAndHandshake(t, ctx, wsURL, "hs-2", login2.Token, ch2.ID.String())
	defer conn2.CloseNow()

	waitUntil(t, time.Second, func() bool {
		c, _, _ := obs.counts()
		return netMod.ClientCount() == 2 && c == 2
	}, "2 clients connected")

	cancel()

	if err := <-runDone; err != nil {
		t.Fatalf("app.Run returned unexpected error: %v", err)
	}
	if netMod.ClientCount() != 0 {
		t.Fatalf("expected 0 clients after shutdown, got %d", netMod.ClientCount())
	}
	if _, _, err := conn1.Read(ctx); err == nil {
		t.Fatal("expected conn1 to close on shutdown")
	}
	if _, _, err := conn2.Read(ctx); err == nil {
		t.Fatal("expected conn2 to close on shutdown")
	}
	waitUntil(t, time.Second, func() bool {
		_, _, d := obs.counts()
		return d == 2
	}, "ClientDisconnected published for both clients")
}

func TestNetworkStopQuiescenceTimeoutAndRecovery(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	charSvc := character.New(character.NewMemoryCharacterStore())
	netMod := network.New(network.Options{
		Host:           "127.0.0.1",
		Port:           0,
		AllowedOrigins: []string{"*"},
		Logger:         logger.Nop(),
	}, bus, authSvc, charSvc)

	inDisconnect := make(chan struct{})
	releaseDisconnect := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() { close(releaseDisconnect) })
	}
	t.Cleanup(release)

	var discCount sync.WaitGroup
	discCount.Add(1)
	unsub := events.On(bus, func(_ netevents.SessionDisconnected) {
		close(inDisconnect)
		<-releaseDisconnect
		discCount.Done()
	})
	defer unsub()

	if err := netMod.Start(context.Background()); err != nil {
		t.Fatalf("netMod.Start failed: %v", err)
	}
	runDone := make(chan error, 1)
	go func() {
		runDone <- netMod.Run(context.Background())
	}()

	baseURL := "http://" + netMod.Addr()
	wsURL := "ws://" + netMod.Addr() + "/ws"
	login := registerAndLogin(t, baseURL, "Aldric", "secretpass1")
	ch := createTestCharacter(t, baseURL+"/api/characters", login.Token, "Aldric")

	ctx, dialCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer dialCancel()
	conn, _ := dialAndHandshake(t, ctx, wsURL, "hs-1", login.Token, ch.ID.String())
	defer conn.CloseNow()

	// Start Stop with a short deadline while SessionDisconnected handler blocks on barrier.
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancelShort()

	stopErr := netMod.Stop(shortCtx)
	if !errors.Is(stopErr, network.ErrShutdownIncomplete) {
		t.Fatalf("expected ErrShutdownIncomplete when WS handler blocks past deadline, got %v", stopErr)
	}
	if netMod.IsQuiescent() {
		t.Fatal("IsQuiescent must be false when Network.Stop timed out before handler exit")
	}

	// Rejects new connections even on listener/shutdown transition.
	if err := <-runDone; err != nil {
		t.Fatalf("Network.Run returned unexpected error: %v", err)
	}

	// Ensure handler entered SessionDisconnected, then unblock it and verify clean recovery & idempotent Stop.
	<-inDisconnect
	release()
	discCount.Wait()

	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("subsequent Network.Stop after handler exited failed: %v", err)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected IsQuiescent=true after blocked handler finished and second Stop returned nil")
	}

	// Concurrent/repeated Stop remains idempotent.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := netMod.Stop(context.Background()); err != nil {
				t.Errorf("concurrent Stop failed: %v", err)
			}
		}()
	}
	wg.Wait()
}

type blockingAuthService struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingAuthService) Register(_ context.Context, _, _ string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrInvalidCredentials
}

func (b *blockingAuthService) Login(_ context.Context, _, _ string) (auth.Session, error) {
	close(b.entered)
	<-b.release
	return auth.Session{}, auth.ErrInvalidCredentials
}

func (b *blockingAuthService) Logout(_ context.Context, _ string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrInvalidToken
}

func (b *blockingAuthService) ValidateToken(_ context.Context, _ string) (auth.Identity, error) {
	return auth.Identity{}, auth.ErrInvalidToken
}

func TestNetworkIsQuiescentFalseWhenHTTPShutdownTimesOut(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)

	netMod := network.New(network.Options{
		Host:   "127.0.0.1",
		Port:   0,
		Logger: logger.Nop(),
	}, bus, &blockingAuthService{entered: entered, release: release}, nil)

	if err := netMod.Start(context.Background()); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	runDone := make(chan error, 1)
	go func() {
		runDone <- netMod.Run(context.Background())
	}()

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := newTestHTTPClient().Post("http://"+netMod.Addr()+"/api/auth/login", "application/json", strings.NewReader(`{"username":"a","password":"b"}`))
		if err == nil {
			closeResponse(resp)
		}
	}()

	<-entered

	shortCtx, cancelShort := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelShort()
	stopErr := netMod.Stop(shortCtx)
	if !errors.Is(stopErr, network.ErrShutdownIncomplete) || !errors.Is(stopErr, network.ErrShutdownTimeout) {
		t.Fatalf("expected ErrShutdownIncomplete + ErrShutdownTimeout on HTTP shutdown timeout, got %v", stopErr)
	}
	if netMod.IsQuiescent() {
		t.Fatal("IsQuiescent must be false when HTTP Shutdown timed out")
	}
	status := netMod.ShutdownStatus()
	if !status.ShuttingDown || status.Quiescent || status.HTTPQuiesced || status.ActiveHTTPRequests != 1 {
		t.Fatalf("unexpected ShutdownStatus during blocked HTTP request: %+v", status)
	}

	// Calling Stop a second time while the HTTP handler is still blocked must NOT false-positive
	// httpQuiesced after httpServer.Close() already closed net/http's listener.
	shortCtx2, cancelShort2 := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelShort2()
	stopErr2 := netMod.Stop(shortCtx2)
	if !errors.Is(stopErr2, network.ErrShutdownIncomplete) || !errors.Is(stopErr2, network.ErrShutdownTimeout) {
		t.Fatalf("expected second Stop while HTTP handler still blocked to return ErrShutdownIncomplete + ErrShutdownTimeout, got %v", stopErr2)
	}
	if netMod.IsQuiescent() {
		t.Fatal("IsQuiescent must remain false on second Stop while HTTP handler is still blocked")
	}

	unblock()
	<-reqDone
	if err := <-runDone; err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if err := netMod.Stop(context.Background()); err != nil {
		t.Fatalf("recovery Stop after HTTP request finished failed: %v", err)
	}
	if !netMod.IsQuiescent() {
		t.Fatal("expected IsQuiescent=true after recovery Stop")
	}
}

type failingCloseListener struct {
	net.Listener
	closeErr error
	once     sync.Once
}

func (l *failingCloseListener) Close() error {
	l.once.Do(func() {
		_ = l.Listener.Close()
	})
	return l.closeErr
}

func TestNetworkStopNonTimeoutFailureAndStopBeforeRun(t *testing.T) {
	t.Run("non-timeout listener close failure does not report ErrShutdownTimeout", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errCloseFail := errors.New("boom closing listener")
		fl := &failingCloseListener{Listener: rawLn, closeErr: errCloseFail}

		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:     "127.0.0.1",
			Port:     0,
			Listener: fl,
			Logger:   logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()
		<-netMod.Ready()

		stopErr := netMod.Stop(context.Background())
		if !errors.Is(stopErr, network.ErrShutdownIncomplete) || !errors.Is(stopErr, errCloseFail) {
			t.Fatalf("expected ErrShutdownIncomplete wrapping errCloseFail, got %v", stopErr)
		}
		if errors.Is(stopErr, network.ErrShutdownTimeout) {
			t.Fatalf("non-timeout listener error must not wrap ErrShutdownTimeout: %v", stopErr)
		}
		if netMod.IsQuiescent() {
			t.Fatal("IsQuiescent must be false when listener close fails")
		}
		_ = <-runDone
	})

	t.Run("Stop before Run returns nil from delayed Run", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("Stop before Run failed: %v", err)
		}
		if err := netMod.Run(context.Background()); err != nil {
			t.Fatalf("delayed Run after Stop expected nil, got %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true after Stop before Run")
		}
	})
}

func TestNetworkStartStopLifecycle(t *testing.T) {
	t.Run("start after stop is rejected and keeps ready closed false", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("initial Stop failed: %v", err)
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStopped) {
			t.Fatalf("expected ErrAlreadyStopped when starting after Stop, got %v", err)
		}
		if netMod.Addr() != "" {
			t.Fatalf("expected empty Addr after rejected Start, got %q", netMod.Addr())
		}
		select {
		case <-netMod.Ready():
			t.Fatal("expected Ready() to remain open when Start fails after Stop")
		default:
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent after Stop")
		}
	})

	t.Run("duplicate start is rejected and repeated stop is idempotent", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("first Start failed: %v", err)
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStarted) {
			t.Fatalf("expected ErrAlreadyStarted on duplicate Start, got %v", err)
		}

		for i := range 3 {
			if err := netMod.Stop(context.Background()); err != nil {
				t.Fatalf("Stop call %d failed: %v", i+1, err)
			}
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected Network quiescent after repeated Stop")
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStopped) {
			t.Fatalf("expected ErrAlreadyStopped after Stop, got %v", err)
		}
	})

	t.Run("normal start run and stop lifecycle", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		<-netMod.Ready()
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()

		resp, err := newTestHTTPClient().Get("http://" + netMod.Addr() + "/api/health")
		if err != nil {
			t.Fatalf("GET /api/health failed: %v", err)
		}
		closeResponse(resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
		}

		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if err := <-runDone; err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("second Stop failed: %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true")
		}
		if err := netMod.Start(context.Background()); !errors.Is(err, network.ErrAlreadyStopped) {
			t.Fatalf("expected ErrAlreadyStopped after normal lifecycle stop, got %v", err)
		}
	})
}

func TestNetworkStopErrorClassification(t *testing.T) {
	t.Run("deadline expiration wraps ErrShutdownTimeout and context.DeadlineExceeded", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, &blockingAuthService{entered: entered, release: release}, nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()
		<-netMod.Ready()

		reqDone := make(chan struct{})
		go func() {
			defer close(reqDone)
			resp, err := newTestHTTPClient().Post("http://"+netMod.Addr()+"/api/auth/login", "application/json", strings.NewReader(`{"username":"a","password":"b"}`))
			if err == nil {
				closeResponse(resp)
			}
		}()
		<-entered

		deadlineCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		err := netMod.Stop(deadlineCtx)
		if !errors.Is(err, network.ErrShutdownIncomplete) || !errors.Is(err, network.ErrShutdownTimeout) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected ErrShutdownIncomplete + ErrShutdownTimeout + DeadlineExceeded, got %v", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Fatalf("deadline timeout must not wrap context.Canceled, got %v", err)
		}
		if netMod.IsQuiescent() {
			t.Fatal("IsQuiescent must be false on deadline timeout")
		}

		unblock()
		<-reqDone
		<-runDone
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("recovery Stop failed: %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true after recovery")
		}
	})

	t.Run("explicit cancellation returns ErrShutdownIncomplete and context.Canceled without ErrShutdownTimeout", func(t *testing.T) {
		bus := events.NewBus()
		defer bus.Close()

		entered := make(chan struct{})
		release := make(chan struct{})
		var relOnce sync.Once
		unblock := func() { relOnce.Do(func() { close(release) }) }
		t.Cleanup(unblock)

		netMod := network.New(network.Options{
			Host:   "127.0.0.1",
			Port:   0,
			Logger: logger.Nop(),
		}, bus, &blockingAuthService{entered: entered, release: release}, nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()
		<-netMod.Ready()

		reqDone := make(chan struct{})
		go func() {
			defer close(reqDone)
			resp, err := newTestHTTPClient().Post("http://"+netMod.Addr()+"/api/auth/login", "application/json", strings.NewReader(`{"username":"a","password":"b"}`))
			if err == nil {
				closeResponse(resp)
			}
		}()
		<-entered

		canceledCtx, cancel := context.WithCancel(context.Background())
		cancel()
		err := netMod.Stop(canceledCtx)
		if !errors.Is(err, network.ErrShutdownIncomplete) || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected ErrShutdownIncomplete + context.Canceled, got %v", err)
		}
		if errors.Is(err, network.ErrShutdownTimeout) || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("explicit cancellation must NOT be misclassified as ErrShutdownTimeout, got %v", err)
		}
		if netMod.IsQuiescent() {
			t.Fatal("IsQuiescent must be false when Stop was canceled before handler finished")
		}

		// Recovery after the earlier incomplete canceled attempt succeeds cleanly.
		unblock()
		<-reqDone
		<-runDone
		if err := netMod.Stop(context.Background()); err != nil {
			t.Fatalf("recovery Stop after canceled attempt failed: %v", err)
		}
		if !netMod.IsQuiescent() {
			t.Fatal("expected IsQuiescent=true after recovery Stop")
		}
	})

	t.Run("ordinary non-timeout failure wraps cause without timeout or cancel sentinels", func(t *testing.T) {
		rawLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen failed: %v", err)
		}
		errClose := errors.New("custom listener close error")
		fl := &failingCloseListener{Listener: rawLn, closeErr: errClose}

		bus := events.NewBus()
		defer bus.Close()
		netMod := network.New(network.Options{
			Host:     "127.0.0.1",
			Port:     0,
			Listener: fl,
			Logger:   logger.Nop(),
		}, bus, auth.NewInMemory(auth.Options{Logger: logger.Nop()}), nil)

		if err := netMod.Start(context.Background()); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		runDone := make(chan error, 1)
		go func() {
			runDone <- netMod.Run(context.Background())
		}()

		stopErr := netMod.Stop(context.Background())
		<-runDone
		if !errors.Is(stopErr, network.ErrShutdownIncomplete) || !errors.Is(stopErr, errClose) {
			t.Fatalf("expected ErrShutdownIncomplete wrapping errClose, got %v", stopErr)
		}
		if errors.Is(stopErr, network.ErrShutdownTimeout) || errors.Is(stopErr, context.DeadlineExceeded) || errors.Is(stopErr, context.Canceled) {
			t.Fatalf("non-timeout failure must not wrap timeout/cancel sentinels, got %v", stopErr)
		}
	})
}
