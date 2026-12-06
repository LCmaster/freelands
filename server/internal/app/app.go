package app

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
)

var (
	ErrInvalidOptions    = errors.New("app: invalid options")
	ErrMissingDependency = errors.New("app: missing required dependency")
	ErrAlreadyRunning    = errors.New("app: already running")
)

type Options struct {
	ShutdownTimeout time.Duration
	Logger          *logger.Logger
}

type App struct {
	shutdownTimeout time.Duration
	logger          *logger.Logger
	network         *network.Network
	started         atomic.Bool
}

func New(opts Options, net *network.Network) (*App, error) {
	if opts.ShutdownTimeout <= 0 {
		return nil, fmt.Errorf("%w: shutdown timeout must be > 0", ErrInvalidOptions)
	}
	if net == nil {
		return nil, fmt.Errorf("%w: network is required", ErrMissingDependency)
	}

	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	return &App{
		shutdownTimeout: opts.ShutdownTimeout,
		logger:          log,
		network:         net,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	if !a.started.CompareAndSwap(false, true) {
		return ErrAlreadyRunning
	}

	a.logger.Info("Starting network")
	if err := a.network.Start(ctx); err != nil {
		return fmt.Errorf("start network: %w", err)
	}

	netCtx, cancelNet := context.WithCancel(context.Background())
	defer cancelNet()

	netDone := make(chan struct{})
	fatalErr := make(chan error, 1)
	go func() {
		defer close(netDone)
		if err := a.network.Run(netCtx); err != nil {
			select {
			case fatalErr <- fmt.Errorf("run network: %w", err):
			default:
			}
		}
	}()

	var runErr error
	select {
	case <-ctx.Done():
		a.logger.Info("Shutdown signal received")
	case runErr = <-fatalErr:
		a.logger.Error("Network terminated with fatal error", logger.Err(runErr))
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), a.shutdownTimeout)
	defer cancelShutdown()

	a.logger.Info("Stopping network")
	stopErr := a.network.Stop(shutdownCtx)
	if stopErr != nil {
		stopErr = fmt.Errorf("stop network: %w", stopErr)
	}
	cancelNet()

	var waitErr error
	select {
	case <-netDone:
	case <-shutdownCtx.Done():
		waitErr = fmt.Errorf("wait network shutdown: %w", shutdownCtx.Err())
	}

	return errors.Join(runErr, stopErr, waitErr)
}
