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
	ErrInvalidOptions            = errors.New("app: invalid options")
	ErrMissingDependency         = errors.New("app: missing required dependency")
	ErrAlreadyRunning            = errors.New("app: already running")
	ErrIncompleteNetworkShutdown = errors.New("app: network shutdown incomplete; graceful disconnect delivery not guaranteed")
	ErrNetworkShutdownTimeout    = errors.New("app: network shutdown timed out")
	ErrIncompleteGameShutdown    = errors.New("app: game shutdown incomplete")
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
		stopNetErr := a.network.Stop(rollbackCtx)
		stopGameErr := a.game.Stop(rollbackCtx)
		cancelGame()
		var gameWaitErr error
		select {
		case <-gameDone:
		default:
			select {
			case <-gameDone:
			case <-rollbackCtx.Done():
				gameWaitErr = fmt.Errorf("wait game rollback shutdown: %w", rollbackCtx.Err())
			}
		}
		a.bus.Close()
		return errors.Join(fmt.Errorf("start network: %w", err), stopNetErr, stopGameErr, gameWaitErr)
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
	var gameFatalRecorded bool
	select {
	case <-ctx.Done():
		a.logger.Info("Shutdown signal received")
	case runErr = <-fatalErr:
		a.logger.Error("Module terminated with fatal error", logger.Err(runErr))
	case <-a.game.Fatal():
		if gf := a.game.FatalErr(); gf != nil {
			runErr = fmt.Errorf("run game: %w", gf)
			gameFatalRecorded = true
			a.logger.Error("Game entered fatal state; starting coordinated shutdown", logger.Err(runErr))
		}
	}

	shutdownStart := time.Now()
	netBudget := a.shutdownTimeout / 2
	if netBudget <= 0 {
		netBudget = a.shutdownTimeout
	}
	netStopCtx, cancelNetStop := context.WithTimeout(context.Background(), netBudget)
	defer cancelNetStop()

	a.logger.Info("Stopping network")
	netStopErr := a.network.Stop(netStopCtx)
	if netStopErr != nil {
		netStopErr = fmt.Errorf("stop network: %w", netStopErr)
	}
	cancelNet()

	var netWaitErr error
	select {
	case <-netDone:
	default:
		select {
		case <-netDone:
		case <-netStopCtx.Done():
			netWaitErr = fmt.Errorf("wait network shutdown: %w", netStopCtx.Err())
		}
	}

	netStatus := a.network.ShutdownStatus()
	netQuiescent := netStopErr == nil && netWaitErr == nil && netStatus.Quiescent

	minGameBudget := a.shutdownTimeout - netBudget
	if minGameBudget <= 0 {
		minGameBudget = a.shutdownTimeout
	}
	gameBudget := a.shutdownTimeout - time.Since(shutdownStart)
	if gameBudget < minGameBudget {
		gameBudget = minGameBudget
	}
	gameStopCtx, cancelGameStop := context.WithTimeout(context.Background(), gameBudget)
	defer cancelGameStop()

	var netPhaseErr error
	var gameStopErr error
	if netQuiescent {
		// Game normal stop runs only after Network has quiesced and delivered all SessionDisconnected events.
		a.logger.Info("Network quiescent; stopping game gracefully")
		gameStopErr = a.game.Stop(gameStopCtx)
	} else {
		netTimedOut := errors.Is(netStopErr, network.ErrShutdownTimeout) ||
			errors.Is(netStopErr, context.DeadlineExceeded) ||
			errors.Is(netWaitErr, context.DeadlineExceeded)
		inner := errors.Join(netStopErr, netWaitErr)
		switch {
		case netTimedOut && inner != nil:
			netPhaseErr = fmt.Errorf("%w: %w: %w", ErrIncompleteNetworkShutdown, ErrNetworkShutdownTimeout, inner)
		case netTimedOut:
			netPhaseErr = fmt.Errorf("%w: %w", ErrIncompleteNetworkShutdown, ErrNetworkShutdownTimeout)
		case inner != nil:
			netPhaseErr = fmt.Errorf("%w: %w", ErrIncompleteNetworkShutdown, inner)
		default:
			netPhaseErr = ErrIncompleteNetworkShutdown
		}
		reason := "unwinding"
		if netTimedOut {
			reason = "timeout"
		} else if errors.Is(inner, context.Canceled) {
			reason = "canceled"
		} else if inner != nil {
			reason = "failure"
		}
		a.logger.Error("Network did not reach quiescence; entering emergency game shutdown",
			logger.String("reason", reason),
			logger.Bool("unwinding", !netStatus.Quiescent),
			logger.Bool("http_quiesced", netStatus.HTTPQuiesced),
			logger.Bool("ws_quiesced", netStatus.WSQuiesced),
			logger.Int("active_ws_conns", netStatus.ActiveWSConns),
			logger.Int("active_http_requests", netStatus.ActiveHTTPRequests),
			logger.Err(netPhaseErr),
		)
		gameStopErr = a.game.EmergencyStop(gameStopCtx)
	}
	cancelGame()

	var gameWaitErr error
	select {
	case <-gameDone:
	default:
		select {
		case <-gameDone:
		case <-gameStopCtx.Done():
			gameWaitErr = fmt.Errorf("wait game shutdown: %w", gameStopCtx.Err())
		}
	}

	var gamePhaseErr error
	if gameStopErr != nil || gameWaitErr != nil {
		gamePhaseErr = fmt.Errorf("%w: %w", ErrIncompleteGameShutdown, errors.Join(gameStopErr, gameWaitErr))
	}

	a.bus.Close()

	errs := make([]error, 0, 5)
	if runErr != nil {
		errs = append(errs, runErr)
	}
drainFatal:
	for {
		select {
		case extraErr := <-fatalErr:
			if gf := a.game.FatalErr(); gf != nil && errors.Is(extraErr, gf) {
				if gameFatalRecorded {
					continue
				}
				gameFatalRecorded = true
			}
			errs = append(errs, extraErr)
		default:
			break drainFatal
		}
	}
	if gf := a.game.FatalErr(); gf != nil && !gameFatalRecorded {
		errs = append(errs, fmt.Errorf("run game: %w", gf))
	}
	if netPhaseErr != nil {
		errs = append(errs, netPhaseErr)
	}
	if gamePhaseErr != nil {
		errs = append(errs, gamePhaseErr)
	}

	return errors.Join(errs...)
}
