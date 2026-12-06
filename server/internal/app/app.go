package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/dispatcher"
	"github.com/LCmaster/freelands/server/internal/network"
)

type App struct {
	cfg        config.Config
	reporter   *dispatcher.FailureReporter
	dispatcher *dispatcher.Dispatcher
	net        *network.Network
}

func NewApp(cfg config.Config, dispatcher *dispatcher.Dispatcher, reporter *dispatcher.FailureReporter, net *network.Network) *App {
	return &App{cfg, reporter, dispatcher, net}
}

func (app *App) Run(ctx context.Context) error {
	err := app.net.Start(ctx)
	if err != nil {
		return fmt.Errorf("Failed to start HTTP server: %v", err)
	}

	// Wait for the shutdown signal or errors
	var runErr error
	select {
	case <-ctx.Done():
		slog.Info("Shutdown signal received...")
	case err := <-app.reporter.Check():
		runErr = err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), app.cfg.ShutdownTimeout)
	defer cancel()
	stopErr := app.net.Stop(shutdownCtx)

	return errors.Join(runErr, stopErr)
}
