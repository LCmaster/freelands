package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
)

var Version = "0.1.0"

func main() {
	cfg, err := config.Load()
	if errors.Is(err, config.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration: %v\n", err)
		os.Exit(1)
	}

	log := logger.New(logger.Options{
		Level:     cfg.Level,
		Format:    cfg.Format,
		AddSource: cfg.Debug || cfg.Level == "debug",
	})
	log.Info("Configuration loaded",
		logger.String("version", Version),
		logger.String("env", string(cfg.Env)),
		logger.Bool("debug", cfg.Debug),
	)

	bus := events.NewBus()
	authSvc := auth.NewInMemory(auth.Options{
		TokenTTL: cfg.TokenTTL,
		Logger:   log.WithModule("auth"),
	})

	netMod := network.New(network.Options{
		Name:              cfg.Name,
		Version:           Version,
		Host:              cfg.Host,
		Port:              cfg.Port,
		AllowedOrigins:    cfg.AllowedOrigins,
		APIEndpoint:       cfg.APIEndpoint,
		WebsocketEndpoint: cfg.WebsocketEndpoint,
		WSAuthTimeout:     cfg.WSAuthTimeout,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		WSWriteTimeout:    cfg.WSWriteTimeout,
		WSSendBufferSize:  cfg.WSSendBufferSize,
		TickRateHz:        cfg.TickRateHz,
		Logger:            log.WithModule("network"),
	}, bus, authSvc)

	gameMod := game.New(game.Options{
		TickRateHz:         cfg.TickRateHz,
		DataDir:            cfg.DataDir,
		DefaultStage:       cfg.DefaultStage,
		InboxBufferSize:    cfg.InboxBufferSize,
		TickLagWarnPercent: cfg.TickLagWarnPercent,
		Logger:             log.WithModule("game"),
	}, bus)

	application, err := app.New(
		app.Options{
			ShutdownTimeout: cfg.ShutdownTimeout,
			Logger:          log.WithModule("app"),
		},
		bus,
		netMod,
		gameMod,
	)
	if err != nil {
		log.Error("Failed to initialize application", logger.Err(err))
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := application.Run(ctx); err != nil {
		log.Error("Application stopped with error", logger.Err(err))
		os.Exit(1)
	}
}
