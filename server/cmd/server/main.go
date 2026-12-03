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

	worldData, err := game.LoadWorldData(cfg.DataDir)
	if err != nil {
		slog.Error("Failed to load world data", slog.String("data_dir", cfg.DataDir), slog.Any("error", err))
		os.Exit(1)
	}

	defaultStage, err := worldData.ResolveStage(cfg.DefaultStage)
	if err != nil {
		slog.Error("Failed to resolve default stage", slog.String("default_stage", cfg.DefaultStage), slog.Any("error", err))
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	world := game.NewWorld(cfg.GameConfig)
	world.AddSystem(&systems.MovementSystem{})
	world.AddSystem(&systems.DoorSystem{})
	world.AddSystem(&systems.DialogueSystem{})

	for _, stage := range worldData.Stages {
		world.AddStage(stage)
	}
	world.SetDefaultStage(defaultStage.ID)

	slog.Info("World data loaded",
		slog.String("data_dir", worldData.DataDir),
		slog.Int("archetypes", len(worldData.Archetypes)),
		slog.Int("stages", len(worldData.Stages)),
		slog.String("default_stage", defaultStage.Name),
	)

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
