package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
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

	log := logger.New(logger.Options{
		Level:     cfg.Level,
		Format:    cfg.Format,
		AddSource: cfg.Debug || cfg.Level == "debug",
	})
	log.Info("Configuration loaded",
		logger.String("env", string(cfg.Env)),
		logger.Bool("debug", cfg.Debug),
	)

	netMod := network.New(cfg.ServerConfig, nil, log.WithModule("network"))

	application, err := app.New(
		app.Options{
			ShutdownTimeout: cfg.ShutdownTimeout,
			Logger:          log.WithModule("app"),
		},
		netMod,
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
