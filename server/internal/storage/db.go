package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
)

const (
	DriverSQLite = "sqlite"
	DriverMemory = "memory"
)

var ErrUnsupportedDriver = errors.New("storage: unsupported database driver")

type Options struct {
	Driver            string
	DSN               string
	Logger            *logger.Logger
	Now               func() time.Time
	AppearanceCatalog *character.AppearanceCatalog
}

type DB struct {
	sqlDB                *sql.DB
	dialect              dialect
	logger               *logger.Logger
	now                  func() time.Time
	accounts             *AccountStore
	tokens               *TokenStore
	characters           *CharacterStore
	characterItems       *CharacterItemStore
	characterProgression *CharacterProgressionStore
	characterQuests      *CharacterQuestStore
}

func Open(ctx context.Context, opts Options) (*DB, error) {
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	driver := strings.ToLower(strings.TrimSpace(opts.Driver))
	if driver == "" {
		driver = DriverSQLite
	}

	var d dialect
	switch driver {
	case DriverSQLite:
		d = sqliteDialect{}
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedDriver, driver)
	}

	sqlDB, err := d.open(ctx, opts.DSN)
	if err != nil {
		return nil, err
	}

	if err := migrate(ctx, sqlDB, d, embeddedMigrations, "migrations", nowFn, log); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}

	accounts := &AccountStore{db: sqlDB, d: d}
	tokens := &TokenStore{db: sqlDB, d: d, now: nowFn}
	characters := &CharacterStore{db: sqlDB, d: d, appearanceCatalog: opts.AppearanceCatalog}
	characterItems := &CharacterItemStore{db: sqlDB, d: d}
	characterProgression := &CharacterProgressionStore{db: sqlDB, d: d}
	characterQuests := &CharacterQuestStore{db: sqlDB, d: d}

	pruned, err := tokens.DeleteExpired(ctx, nowFn())
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("prune expired auth sessions: %w", err)
	}
	if pruned > 0 {
		log.Info("Pruned expired auth sessions on startup", logger.Int("count", int(pruned)))
	}

	log.Info("Database ready",
		logger.String("driver", d.name()),
		logger.String("dsn", opts.DSN),
	)

	return &DB{
		sqlDB:                sqlDB,
		dialect:              d,
		logger:               log,
		now:                  nowFn,
		accounts:             accounts,
		tokens:               tokens,
		characters:           characters,
		characterItems:       characterItems,
		characterProgression: characterProgression,
		characterQuests:      characterQuests,
	}, nil
}

func (db *DB) Close() error {
	if db == nil || db.sqlDB == nil {
		return nil
	}
	return db.sqlDB.Close()
}

func (db *DB) Ping(ctx context.Context) error {
	return db.sqlDB.PingContext(ctx)
}

func (db *DB) Driver() string {
	return db.dialect.name()
}

func (db *DB) Accounts() *AccountStore {
	return db.accounts
}

func (db *DB) Tokens() *TokenStore {
	return db.tokens
}

func (db *DB) Characters() *CharacterStore {
	return db.characters
}

func (db *DB) CharacterItems() *CharacterItemStore {
	return db.characterItems
}

func (db *DB) CharacterProgression() *CharacterProgressionStore {
	return db.characterProgression
}

func (db *DB) CharacterQuests() *CharacterQuestStore {
	return db.characterQuests
}
