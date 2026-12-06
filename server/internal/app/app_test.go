package app_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
)

func newTestModules(t *testing.T, port int, dataDir string) (*network.Network, *game.Game) {
	t.Helper()
	authSvc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})
	netMod := network.New(network.Options{
		Host:   "127.0.0.1",
		Port:   port,
		Logger: logger.Nop(),
	}, authSvc, nil)
	gameMod := game.New(game.Options{
		TickRateHz:   20,
		DataDir:      dataDir,
		DefaultStage: "town_square",
		Logger:       logger.Nop(),
	}, netMod)
	netMod.SetHandler(gameMod)
	return netMod, gameMod
}

func TestNewValidationErrors(t *testing.T) {
	netMod, gameMod := newTestModules(t, 0, "../../../data")

	if _, err := app.New(app.Options{ShutdownTimeout: 0, Logger: logger.Nop()}, netMod, gameMod); !errors.Is(err, app.ErrInvalidOptions) {
		t.Fatalf("expected ErrInvalidOptions, got %v", err)
	}
	if _, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, nil, gameMod); !errors.Is(err, app.ErrMissingDependency) {
		t.Fatalf("expected ErrMissingDependency for nil network, got %v", err)
	}
	if _, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, netMod, nil); !errors.Is(err, app.ErrMissingDependency) {
		t.Fatalf("expected ErrMissingDependency for nil game, got %v", err)
	}
}

func TestRunLifecycleAndDuplicateRun(t *testing.T) {
	netMod, gameMod := newTestModules(t, 0, "../../../data")
	a, err := app.New(app.Options{ShutdownTimeout: 2 * time.Second, Logger: logger.Nop()}, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.Run(ctx)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for netMod.Addr() == "" {
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("timed out waiting for network listener")
		}
		time.Sleep(5 * time.Millisecond)
	}

	resp, err := http.Get("http://" + netMod.Addr() + "/api/health")
	if err != nil {
		cancel()
		t.Fatalf("GET /api/health failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("expected 200 on /api/health, got %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("App.Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for App.Run to stop")
	}

	if err := a.Run(context.Background()); !errors.Is(err, app.ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning on second Run, got %v", err)
	}
}

func TestRunFailsFastWhenNetworkStartFails(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()

	occupiedPort := ln.Addr().(*net.TCPAddr).Port
	netMod, gameMod := newTestModules(t, occupiedPort, "../../../data")
	a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- a.Run(context.Background())
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected start error on occupied port, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("App.Run hung when network Start failed")
	}
}

func TestRunFailsFastWhenGameStartFails(t *testing.T) {
	netMod, gameMod := newTestModules(t, 0, "./nonexistent-data-dir")
	a, err := app.New(app.Options{ShutdownTimeout: time.Second, Logger: logger.Nop()}, netMod, gameMod)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- a.Run(context.Background())
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected start error for missing data dir, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("App.Run hung when game Start failed")
	}
}
