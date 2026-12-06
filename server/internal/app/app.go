package app

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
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
	bus             *events.Bus
	network         *network.Network
	game            *game.Game
	started         atomic.Bool
}

func New(opts Options, bus *events.Bus, net *network.Network, gm *game.Game) (*App, error) {
	if opts.ShutdownTimeout <= 0 {
		return nil, fmt.Errorf("%w: shutdown timeout must be > 0", ErrInvalidOptions)
	}
	if bus == nil {
		return nil, fmt.Errorf("%w: events bus is required", ErrMissingDependency)
	}
	if net == nil {
		return nil, fmt.Errorf("%w: network is required", ErrMissingDependency)
	}
	if gm == nil {
		return nil, fmt.Errorf("%w: game is required", ErrMissingDependency)
	}

	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}

	return &App{
		shutdownTimeout: opts.ShutdownTimeout,
		logger:          log,
		bus:             bus,
		network:         net,
		game:            gm,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	if !a.started.CompareAndSwap(false, true) {
		return ErrAlreadyRunning
	}

	a.logger.Info("Starting game")
	if err := a.game.Start(ctx); err != nil {
		a.bus.Close()
		return fmt.Errorf("start game: %w", err)
	}

	gameCtx, cancelGame := context.WithCancel(context.Background())
	defer cancelGame()

	gameDone := make(chan struct{})
	fatalErr := make(chan error, 2)
	go func() {
		defer close(gameDone)
		if err := a.game.Run(gameCtx); err != nil {
			select {
			case fatalErr <- fmt.Errorf("run game: %w", err):
			default:
			}
		}
	}()

	a.logger.Info("Starting network")
	if err := a.network.Start(ctx); err != nil {
		rollbackCtx, cancelRollback := context.WithTimeout(context.Background(), a.shutdownTimeout)
		defer cancelRollback()
		stopGameErr := a.game.Stop(rollbackCtx)
		cancelGame()
		select {
		case <-gameDone:
		case <-rollbackCtx.Done():
		}
		a.bus.Close()
		return errors.Join(fmt.Errorf("start network: %w", err), stopGameErr)
	}

	netCtx, cancelNet := context.WithCancel(context.Background())
	defer cancelNet()

	netDone := make(chan struct{})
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
		a.logger.Error("Module terminated with fatal error", logger.Err(runErr))
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), a.shutdownTimeout)
	defer cancelShutdown()

	a.logger.Info("Stopping network")
	netStopErr := a.network.Stop(shutdownCtx)
	if netStopErr != nil {
		netStopErr = fmt.Errorf("stop network: %w", netStopErr)
	}
	cancelNet()

	var netWaitErr error
	select {
	case <-netDone:
	case <-shutdownCtx.Done():
		netWaitErr = fmt.Errorf("wait network shutdown: %w", shutdownCtx.Err())
	}

	// Stop game only after network closes active clients and publishes final SessionDisconnected events.
	a.logger.Info("Stopping game")
	gameStopErr := a.game.Stop(shutdownCtx)
	if gameStopErr != nil {
		gameStopErr = fmt.Errorf("stop game: %w", gameStopErr)
	}
	cancelGame()

	var gameWaitErr error
	select {
	case <-gameDone:
	case <-shutdownCtx.Done():
		gameWaitErr = fmt.Errorf("wait game shutdown: %w", shutdownCtx.Err())
	}

	a.bus.Close()

	return errors.Join(runErr, netStopErr, netWaitErr, gameStopErr, gameWaitErr)
}
