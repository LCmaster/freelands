package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LCmaster/freelands/server/internal/app"
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/config"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/storage"
)

var Version = "0.1.0"

func main() {
	if err := run(); err != nil {
		if errors.Is(err, config.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		if !errors.Is(err, config.ErrHelp) {
			fmt.Fprintf(os.Stderr, "invalid configuration: %v\n", err)
		}
		return err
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

	authOpts := auth.Options{
		TokenTTL: cfg.TokenTTL,
		Logger:   log.WithModule("auth"),
	}
	appearanceCatalog, err := character.LoadAppearanceCatalog(cfg.DataDir)
	if err != nil {
		log.Error("Failed to load character appearance catalog", logger.Err(err))
		return err
	}

	var authSvc *auth.Service
	var charRepo character.CharacterRepository
	var charSvc *character.Service
	var itemStore character.ItemStore
	var progStore character.ProgressionStore
	var questStore character.QuestStore
	switch cfg.DBDriver {
	case storage.DriverSQLite:
		startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
		db, err := storage.Open(startupCtx, storage.Options{
			Driver:            cfg.DBDriver,
			DSN:               cfg.DBDSN,
			Logger:            log.WithModule("storage"),
			AppearanceCatalog: appearanceCatalog,
		})
		cancelStartup()
		if err != nil {
			log.Error("Failed to initialize storage", logger.Err(err))
			return err
		}
		defer func() {
			if closeErr := db.Close(); closeErr != nil {
				log.Error("Failed to close database", logger.Err(closeErr))
			}
		}()
		authSvc = auth.New(authOpts, db.Accounts(), db.Tokens(), auth.NewBcryptHasher(0))
		charRepo = db.Characters()
		charSvc = character.NewWithAppearanceCatalog(charRepo, appearanceCatalog)
		itemStore = db.CharacterItems()
		progStore = db.CharacterProgression()
		questStore = db.CharacterQuests()
	case storage.DriverMemory:
		log.Warn("Using ephemeral in-memory storage; accounts and sessions will not survive restart")
		authSvc = auth.NewInMemory(authOpts)
		charRepo = character.NewMemoryCharacterStoreWithCatalog(appearanceCatalog)
		charSvc = character.NewWithAppearanceCatalog(charRepo, appearanceCatalog)
		memItems := character.NewMemoryItemStore()
		itemStore = memItems
		progStore = character.NewMemoryProgressionStore()
		questStore = character.NewMemoryQuestStore(memItems)
	default:
		err := fmt.Errorf("%w: %q", storage.ErrUnsupportedDriver, cfg.DBDriver)
		log.Error("Unsupported storage driver", logger.Err(err))
		return err
	}

	progCatalog, err := progression.LoadCatalog(cfg.DataDir)
	if err != nil {
		log.Error("Failed to load progression catalog", logger.Err(err))
		return err
	}

	bus := events.NewBus()

	netMod := network.New(network.Options{
		Name:               cfg.Name,
		Version:            Version,
		Host:               cfg.Host,
		Port:               cfg.Port,
		AllowedOrigins:     cfg.AllowedOrigins,
		APIEndpoint:        cfg.APIEndpoint,
		WebsocketEndpoint:  cfg.WebsocketEndpoint,
		WSAuthTimeout:      cfg.WSAuthTimeout,
		ReadHeaderTimeout:  cfg.ReadHeaderTimeout,
		IdleTimeout:        cfg.IdleTimeout,
		WSWriteTimeout:     cfg.WSWriteTimeout,
		WSSendBufferSize:   cfg.WSSendBufferSize,
		TickRateHz:         cfg.TickRateHz,
		DataDir:            cfg.DataDir,
		ProgressionCatalog: progCatalog,
		AppearanceCatalog:  appearanceCatalog,
		Logger:             log.WithModule("network"),
	}, bus, authSvc, charSvc)

	gameMod := game.New(game.Options{
		TickRateHz:         cfg.TickRateHz,
		DataDir:            cfg.DataDir,
		DefaultStage:       cfg.DefaultStage,
		InboxBufferSize:    cfg.InboxBufferSize,
		TickLagWarnPercent: cfg.TickLagWarnPercent,
		ItemStore:          itemStore,
		CharacterRepo:      charRepo,
		ProgressionStore:   progStore,
		QuestStore:         questStore,
		ProgressionCatalog: progCatalog,
		AppearanceCatalog:  appearanceCatalog,
		AwardTable:         progression.AwardTable{HealRestored: 1},
		UnarmedNoviceBase:  cfg.UnarmedNoviceBase,
		UnarmedEliteBase:   cfg.UnarmedEliteBase,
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
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := application.Run(ctx); err != nil {
		log.Error("Application stopped with error", logger.Err(err))
		return err
	}
	return nil
}
