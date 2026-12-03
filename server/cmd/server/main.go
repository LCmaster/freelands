package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/server"
	"github.com/LCmaster/freelands/server/internal/ws"
)

func main() {
	cfg, err := config.Load()
	if errors.Is(err, config.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration: %v\n", err)
		os.Exit(1)
	}

	logger.Init(cfg.LogConfig, cfg.Debug)
	slog.Info("Configuration loaded",
		slog.String("env", string(cfg.Env)),
		slog.Bool("debug", cfg.Debug),
	)
	//TODO: Initialize database

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	world := game.NewWorld(cfg.GameConfig)
	world.AddSystem(&systems.MovementSystem{})
	world.AddSystem(&systems.DoorSystem{})
	world.AddSystem(&systems.DialogueSystem{})

	testStage := game.NewTestStage()
	world.AddStage(testStage)
	world.SetDefaultStage(testStage.ID)

	worldDone := make(chan struct{})
	go func() {
		defer close(worldDone)
		world.Run(ctx)
	}()

	srv := server.New(cfg.ServerConfig, ws.NewHandler(world, cfg.AllowedOrigins))
	if err := srv.Run(ctx); err != nil {
		slog.Error("HTTP server failed", slog.Any("error", err))
		stop()
		<-worldDone
		os.Exit(1)
	}

	<-worldDone
	slog.Info("Server stopped")
}
