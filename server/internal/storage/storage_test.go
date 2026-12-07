package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/logger"
	"golang.org/x/crypto/bcrypt"
)

func TestRebindDollar(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{
			in:   "SELECT * FROM accounts WHERE id = ? AND username_normalized = ?",
			want: "SELECT * FROM accounts WHERE id = $1 AND username_normalized = $2",
		},
		{
			in:   "SELECT '?' AS literal, 'it''s ?' AS escaped FROM t WHERE a = ? AND b = ?",
			want: "SELECT '?' AS literal, 'it''s ?' AS escaped FROM t WHERE a = $1 AND b = $2",
		},
	}
	for _, tc := range tests {
		if got := rebindDollar(tc.in); got != tc.want {
			t.Fatalf("rebindDollar(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMigrateOrderingIdempotencyAndRollback(t *testing.T) {
	ctx := context.Background()
	d := sqliteDialect{}
	sqlDB, err := d.open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	defer sqlDB.Close()

	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	mfs := fstest.MapFS{
		"migrations/0002_second.sql": &fstest.MapFile{Data: []byte(`INSERT INTO test_items (id, val) VALUES (2, 'two');`)},
		"migrations/0001_first.sql":  &fstest.MapFile{Data: []byte(`CREATE TABLE test_items (id INTEGER PRIMARY KEY, val TEXT); INSERT INTO test_items (id, val) VALUES (1, 'one');`)},
	}

	if err := migrate(ctx, sqlDB, d, mfs, "migrations", func() time.Time { return now }, logger.Nop()); err != nil {
		t.Fatalf("initial migrate failed: %v", err)
	}

	// Re-running is idempotent.
	if err := migrate(ctx, sqlDB, d, mfs, "migrations", func() time.Time { return now }, logger.Nop()); err != nil {
		t.Fatalf("idempotent migrate failed: %v", err)
	}

	var count int
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM test_items").Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected 2 migrated rows, got count=%d err=%v", count, err)
	}

	assertSchemaChecksum := func(version int, raw []byte) {
		t.Helper()
		var got string
		if err := sqlDB.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version = ?", version).Scan(&got); err != nil {
			t.Fatalf("query checksum for version %d: %v", version, err)
		}
		want := checksumBytes(raw)
		if len(got) != 64 || got != want {
			t.Fatalf("version %d checksum = %q, want %q", version, got, want)
		}
	}
	assertSchemaChecksum(1, mfs["migrations/0001_first.sql"].Data)
	assertSchemaChecksum(2, mfs["migrations/0002_second.sql"].Data)

	// Failing migration rolls back cleanly without partial DDL or schema_migrations entry.
	failingFS := fstest.MapFS{
		"migrations/0001_first.sql":  mfs["migrations/0001_first.sql"],
		"migrations/0002_second.sql": mfs["migrations/0002_second.sql"],
		"migrations/0003_bad.sql":    &fstest.MapFile{Data: []byte(`INSERT INTO test_items (id, val) VALUES (3, 'three'); SELECT * FROM missing_table;`)},
	}
	if err := migrate(ctx, sqlDB, d, failingFS, "migrations", func() time.Time { return now }, logger.Nop()); err == nil {
		t.Fatal("expected error from failing migration")
	}
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM test_items").Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected rollback to keep count=2, got count=%d err=%v", count, err)
	}
	var migCount int
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&migCount); err != nil || migCount != 2 {
		t.Fatalf("expected rollback to keep 2 schema_migrations rows, got %d (err=%v)", migCount, err)
	}

	// Reject malformed and duplicate migration filenames.
	if err := migrate(ctx, sqlDB, d, fstest.MapFS{
		"migrations/badname.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	}, "migrations", nil, logger.Nop()); err == nil {
		t.Fatal("expected invalid migration filename error")
	}
	if err := migrate(ctx, sqlDB, d, fstest.MapFS{
		"migrations/0001_a.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
		"migrations/0001_b.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	}, "migrations", nil, logger.Nop()); err == nil {
		t.Fatal("expected duplicate migration version error")
	}
}

func TestMigrateDetectsModifiedAppliedMigration(t *testing.T) {
	ctx := context.Background()
	d := sqliteDialect{}
	sqlDB, err := d.open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite memory db: %v", err)
	}
	defer sqlDB.Close()

	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	mfs := fstest.MapFS{
		"migrations/0001_first.sql":  &fstest.MapFile{Data: []byte(`CREATE TABLE test_items (id INTEGER PRIMARY KEY, val TEXT);`)},
		"migrations/0002_second.sql": &fstest.MapFile{Data: []byte(`INSERT INTO test_items (id, val) VALUES (1, 'one');`)},
	}
	if err := migrate(ctx, sqlDB, d, mfs, "migrations", func() time.Time { return now }, logger.Nop()); err != nil {
		t.Fatalf("initial migrate failed: %v", err)
	}

	modifiedFS := fstest.MapFS{
		"migrations/0001_first.sql":  &fstest.MapFile{Data: []byte(`CREATE TABLE test_items (id INTEGER PRIMARY KEY, val TEXT, extra TEXT);`)},
		"migrations/0002_second.sql": mfs["migrations/0002_second.sql"],
		"migrations/0003_third.sql":  &fstest.MapFile{Data: []byte(`INSERT INTO test_items (id, val) VALUES (2, 'two');`)},
	}
	err = migrate(ctx, sqlDB, d, modifiedFS, "migrations", func() time.Time { return now }, logger.Nop())
	if !errors.Is(err, ErrMigrationChecksumMismatch) {
		t.Fatalf("expected ErrMigrationChecksumMismatch, got %v", err)
	}
	if !strings.Contains(err.Error(), "1") || !strings.Contains(err.Error(), "0001_first.sql") {
		t.Fatalf("expected error to mention version 1 and 0001_first.sql, got %v", err)
	}

	var count int
	if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM test_items").Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected pending migration 0003 not to apply after checksum mismatch, count=%d err=%v", count, err)
	}
}

func TestMigrateRejectsUnknownFutureAndMissingVersions(t *testing.T) {
	ctx := context.Background()
	d := sqliteDialect{}

	t.Run("unknown future version", func(t *testing.T) {
		sqlDB, err := d.open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("open sqlite memory db: %v", err)
		}
		defer sqlDB.Close()

		fullFS := fstest.MapFS{
			"migrations/0001_first.sql":  &fstest.MapFile{Data: []byte(`CREATE TABLE t1 (id INTEGER PRIMARY KEY);`)},
			"migrations/0002_future.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE t2 (id INTEGER PRIMARY KEY);`)},
		}
		if err := migrate(ctx, sqlDB, d, fullFS, "migrations", nil, logger.Nop()); err != nil {
			t.Fatalf("initial migrate failed: %v", err)
		}

		olderAppFS := fstest.MapFS{
			"migrations/0001_first.sql": fullFS["migrations/0001_first.sql"],
		}
		err = migrate(ctx, sqlDB, d, olderAppFS, "migrations", nil, logger.Nop())
		if !errors.Is(err, ErrUnknownMigrationVersion) {
			t.Fatalf("expected ErrUnknownMigrationVersion, got %v", err)
		}
		if !strings.Contains(err.Error(), "2") || !strings.Contains(err.Error(), "0002_future.sql") || !strings.Contains(err.Error(), "(1)") {
			t.Fatalf("expected error to identify unknown version 2, name, and max supported version 1, got %v", err)
		}
	})

	t.Run("missing applied version below max", func(t *testing.T) {
		sqlDB, err := d.open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("open sqlite memory db: %v", err)
		}
		defer sqlDB.Close()

		fullFS := fstest.MapFS{
			"migrations/0001_first.sql":  &fstest.MapFile{Data: []byte(`CREATE TABLE t1 (id INTEGER PRIMARY KEY);`)},
			"migrations/0002_second.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE t2 (id INTEGER PRIMARY KEY);`)},
		}
		if err := migrate(ctx, sqlDB, d, fullFS, "migrations", nil, logger.Nop()); err != nil {
			t.Fatalf("initial migrate failed: %v", err)
		}

		gapFS := fstest.MapFS{
			"migrations/0001_first.sql": fullFS["migrations/0001_first.sql"],
			"migrations/0003_third.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE t3 (id INTEGER PRIMARY KEY);`)},
		}
		err = migrate(ctx, sqlDB, d, gapFS, "migrations", nil, logger.Nop())
		if !errors.Is(err, ErrUnknownMigrationVersion) {
			t.Fatalf("expected ErrUnknownMigrationVersion for missing historical migration, got %v", err)
		}
		if !strings.Contains(err.Error(), "0002_second.sql") {
			t.Fatalf("expected error to name missing migration 0002_second.sql, got %v", err)
		}
		var t3Count int
		if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 't3'").Scan(&t3Count); err != nil || t3Count != 0 {
			t.Fatalf("expected migration 0003 not to apply, t3Count=%d err=%v", t3Count, err)
		}
	})
}

func TestMigrateLegacyDatabaseWithoutChecksumColumn(t *testing.T) {
	ctx := context.Background()
	d := sqliteDialect{}

	createLegacySchema := func(t *testing.T, sqlDB *sql.DB) {
		t.Helper()
		const legacyDDL = `CREATE TABLE schema_migrations (
			version    BIGINT PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at BIGINT NOT NULL
		)`
		if _, err := sqlDB.ExecContext(ctx, legacyDDL); err != nil {
			t.Fatalf("create legacy schema_migrations: %v", err)
		}
	}

	t.Run("populated legacy db upgrades safely without fabricating historical checksums", func(t *testing.T) {
		sqlDB, err := d.open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("open sqlite memory db: %v", err)
		}
		defer sqlDB.Close()

		createLegacySchema(t, sqlDB)
		if _, err := sqlDB.ExecContext(ctx, `CREATE TABLE legacy_items (id INTEGER PRIMARY KEY, val TEXT)`); err != nil {
			t.Fatalf("create legacy_items: %v", err)
		}
		if _, err := sqlDB.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
			1, "0001_legacy.sql", int64(12345),
		); err != nil {
			t.Fatalf("insert legacy row: %v", err)
		}

		// Intentionally ship modified SQL for version 1 to confirm explicitly marked
		// legacy-unverified rows are exempt without fabricating historical checksums,
		// while version 2 gets a real checksum.
		mfs := fstest.MapFS{
			"migrations/0001_legacy.sql": &fstest.MapFile{Data: []byte(`-- historical SQL cannot be verified retroactively`)},
			"migrations/0002_next.sql":   &fstest.MapFile{Data: []byte(`INSERT INTO legacy_items (id, val) VALUES (1, 'two');`)},
		}
		if err := migrate(ctx, sqlDB, d, mfs, "migrations", nil, logger.Nop()); err != nil {
			t.Fatalf("legacy migrate failed: %v", err)
		}

		hasCol, err := schemaMigrationsHasColumn(ctx, sqlDB, "checksum")
		if err != nil || !hasCol {
			t.Fatalf("expected checksum column after legacy upgrade, hasCol=%v err=%v", hasCol, err)
		}

		var c1 sql.NullString
		if err := sqlDB.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version = 1").Scan(&c1); err != nil {
			t.Fatalf("query legacy row checksum: %v", err)
		}
		if !c1.Valid || c1.String != legacyUnverifiedChecksum {
			t.Fatalf("expected legacy migration checksum to be %q, got valid=%v val=%q", legacyUnverifiedChecksum, c1.Valid, c1.String)
		}

		var c2 sql.NullString
		if err := sqlDB.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version = 2").Scan(&c2); err != nil {
			t.Fatalf("query new migration checksum: %v", err)
		}
		if !c2.Valid || c2.String != checksumBytes(mfs["migrations/0002_next.sql"].Data) {
			t.Fatalf("expected version 2 checksum %q, got valid=%v val=%q", checksumBytes(mfs["migrations/0002_next.sql"].Data), c2.Valid, c2.String)
		}

		// Subsequent edits to checksum-tracked migration 2 must be detected.
		tamperedV2 := fstest.MapFS{
			"migrations/0001_legacy.sql": mfs["migrations/0001_legacy.sql"],
			"migrations/0002_next.sql":   &fstest.MapFile{Data: []byte(`INSERT INTO legacy_items (id, val) VALUES (1, 'tampered');`)},
		}
		if err := migrate(ctx, sqlDB, d, tamperedV2, "migrations", nil, logger.Nop()); !errors.Is(err, ErrMigrationChecksumMismatch) {
			t.Fatalf("expected ErrMigrationChecksumMismatch on subsequent migration 2, got %v", err)
		}

		// Clearing version 2's checksum to NULL, "", or whitespace on the upgraded legacy table
		// must fail verification instead of treating it as legacy.
		for _, badVal := range []any{nil, "", "   "} {
			if _, err := sqlDB.ExecContext(ctx, "UPDATE schema_migrations SET checksum = ? WHERE version = 2", badVal); err != nil {
				t.Fatalf("corrupt version 2 checksum to %v: %v", badVal, err)
			}
			if err := migrate(ctx, sqlDB, d, mfs, "migrations", nil, logger.Nop()); !errors.Is(err, ErrMigrationChecksumMismatch) {
				t.Fatalf("expected ErrMigrationChecksumMismatch when version 2 checksum is %#v, got %v", badVal, err)
			}
		}
	})

	t.Run("empty legacy db upgrades cleanly and records checksum", func(t *testing.T) {
		sqlDB, err := d.open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("open sqlite memory db: %v", err)
		}
		defer sqlDB.Close()

		createLegacySchema(t, sqlDB)
		mfs := fstest.MapFS{
			"migrations/0001_first.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE fresh_after_legacy (id INTEGER PRIMARY KEY);`)},
		}
		if err := migrate(ctx, sqlDB, d, mfs, "migrations", nil, logger.Nop()); err != nil {
			t.Fatalf("empty legacy migrate failed: %v", err)
		}

		var c1 sql.NullString
		if err := sqlDB.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version = 1").Scan(&c1); err != nil {
			t.Fatalf("query checksum: %v", err)
		}
		if !c1.Valid || c1.String != checksumBytes(mfs["migrations/0001_first.sql"].Data) {
			t.Fatalf("expected version 1 checksum recorded, got valid=%v val=%q", c1.Valid, c1.String)
		}
	})

	t.Run("legacy db with unknown future version fails before altering metadata", func(t *testing.T) {
		sqlDB, err := d.open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("open sqlite memory db: %v", err)
		}
		defer sqlDB.Close()

		createLegacySchema(t, sqlDB)
		if _, err := sqlDB.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)",
			99, "0099_future.sql", int64(12345),
		); err != nil {
			t.Fatalf("insert future legacy row: %v", err)
		}

		mfs := fstest.MapFS{
			"migrations/0001_first.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE should_not_exist (id INTEGER PRIMARY KEY);`)},
		}
		err = migrate(ctx, sqlDB, d, mfs, "migrations", nil, logger.Nop())
		if !errors.Is(err, ErrUnknownMigrationVersion) {
			t.Fatalf("expected ErrUnknownMigrationVersion, got %v", err)
		}
		hasCol, colErr := schemaMigrationsHasColumn(ctx, sqlDB, "checksum")
		if colErr != nil || hasCol {
			t.Fatalf("expected legacy table not to be altered on validation failure, hasCol=%v err=%v", hasCol, colErr)
		}
	})
}

func TestMigrateRejectsNullEmptyAndWhitespaceChecksums(t *testing.T) {
	ctx := context.Background()
	d := sqliteDialect{}

	t.Run("fresh table enforces non-null and rejects empty or whitespace checksums", func(t *testing.T) {
		sqlDB, err := d.open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("open sqlite memory db: %v", err)
		}
		defer sqlDB.Close()

		initialFS := fstest.MapFS{
			"migrations/0001_first.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE items (id INTEGER PRIMARY KEY);`)},
		}
		if err := migrate(ctx, sqlDB, d, initialFS, "migrations", nil, logger.Nop()); err != nil {
			t.Fatalf("initial migrate failed: %v", err)
		}

		if _, err := sqlDB.ExecContext(ctx, "UPDATE schema_migrations SET checksum = NULL WHERE version = 1"); err == nil {
			t.Fatal("expected NOT NULL constraint to reject setting checksum to NULL")
		}

		nextFS := fstest.MapFS{
			"migrations/0001_first.sql":  initialFS["migrations/0001_first.sql"],
			"migrations/0002_second.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE items_two (id INTEGER PRIMARY KEY);`)},
		}

		for _, badChecksum := range []string{"", "  \t "} {
			if _, err := sqlDB.ExecContext(ctx, "UPDATE schema_migrations SET checksum = ? WHERE version = 1", badChecksum); err != nil {
				t.Fatalf("set bad checksum %q: %v", badChecksum, err)
			}
			err = migrate(ctx, sqlDB, d, nextFS, "migrations", nil, logger.Nop())
			if !errors.Is(err, ErrMigrationChecksumMismatch) {
				t.Fatalf("expected ErrMigrationChecksumMismatch for checksum %q, got %v", badChecksum, err)
			}
			if !strings.Contains(err.Error(), "empty checksum") || !strings.Contains(err.Error(), legacyUnverifiedChecksum) {
				t.Fatalf("expected clear empty checksum error mentioning %q, got %v", legacyUnverifiedChecksum, err)
			}
		}

		var count int
		if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'items_two'").Scan(&count); err != nil || count != 0 {
			t.Fatalf("expected pending migration 0002 not to apply, count=%d err=%v", count, err)
		}
	})

	t.Run("nullable schema_migrations rejects NULL checksum", func(t *testing.T) {
		sqlDB, err := d.open(ctx, ":memory:")
		if err != nil {
			t.Fatalf("open sqlite memory db: %v", err)
		}
		defer sqlDB.Close()

		const nullableDDL = `CREATE TABLE schema_migrations (
			version    BIGINT PRIMARY KEY,
			name       TEXT NOT NULL,
			checksum   TEXT,
			applied_at BIGINT NOT NULL
		)`
		if _, err := sqlDB.ExecContext(ctx, nullableDDL); err != nil {
			t.Fatalf("create nullable schema_migrations: %v", err)
		}
		if _, err := sqlDB.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, NULL, ?)",
			1, "0001_first.sql", int64(12345),
		); err != nil {
			t.Fatalf("insert NULL-checksum migration row: %v", err)
		}

		mfs := fstest.MapFS{
			"migrations/0001_first.sql":  &fstest.MapFile{Data: []byte(`CREATE TABLE items (id INTEGER PRIMARY KEY);`)},
			"migrations/0002_second.sql": &fstest.MapFile{Data: []byte(`CREATE TABLE items_two (id INTEGER PRIMARY KEY);`)},
		}
		err = migrate(ctx, sqlDB, d, mfs, "migrations", nil, logger.Nop())
		if !errors.Is(err, ErrMigrationChecksumMismatch) {
			t.Fatalf("expected ErrMigrationChecksumMismatch for NULL checksum, got %v", err)
		}
		if !strings.Contains(err.Error(), "NULL checksum") || !strings.Contains(err.Error(), legacyUnverifiedChecksum) {
			t.Fatalf("expected clear NULL checksum error mentioning %q, got %v", legacyUnverifiedChecksum, err)
		}

		var count int
		if err := sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'items_two'").Scan(&count); err != nil || count != 0 {
			t.Fatalf("expected pending migration 0002 not to apply on NULL checksum, count=%d err=%v", count, err)
		}
	})
}

func TestMigrateChecksumPersistenceAcrossReopen(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "checksum.db")

	db, err := Open(ctx, Options{
		Driver: DriverSQLite,
		DSN:    dbPath,
		Logger: logger.Nop(),
	})
	if err != nil {
		t.Fatalf("initial Open failed: %v", err)
	}

	embeddedSQL, err := embeddedMigrations.ReadFile("migrations/0001_init_auth.sql")
	if err != nil {
		db.Close()
		t.Fatalf("read embedded migration: %v", err)
	}
	wantChecksum := checksumBytes(embeddedSQL)

	var gotChecksum string
	if err := db.sqlDB.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version = 1").Scan(&gotChecksum); err != nil {
		db.Close()
		t.Fatalf("query persisted checksum: %v", err)
	}
	if gotChecksum != wantChecksum {
		db.Close()
		t.Fatalf("persisted checksum = %q, want %q", gotChecksum, wantChecksum)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close initial db: %v", err)
	}

	// Reopen with intact checksum succeeds.
	db2, err := Open(ctx, Options{
		Driver: DriverSQLite,
		DSN:    dbPath,
		Logger: logger.Nop(),
	})
	if err != nil {
		t.Fatalf("reopen intact db failed: %v", err)
	}
	if err := db2.Close(); err != nil {
		t.Fatalf("close reopened db: %v", err)
	}

	// Simulate checksum drift between stored database and shipped migration.
	rawDB, err := (sqliteDialect{}).open(ctx, dbPath)
	if err != nil {
		t.Fatalf("raw open sqlite: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, "UPDATE schema_migrations SET checksum = ? WHERE version = 1", strings.Repeat("0", 64)); err != nil {
		rawDB.Close()
		t.Fatalf("tamper persisted checksum: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw db: %v", err)
	}

	if _, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dbPath, Logger: logger.Nop()}); !errors.Is(err, ErrMigrationChecksumMismatch) {
		t.Fatalf("expected ErrMigrationChecksumMismatch on reopen, got %v", err)
	}

	// Restore checksum and insert an unknown future migration version.
	rawDB, err = (sqliteDialect{}).open(ctx, dbPath)
	if err != nil {
		t.Fatalf("raw reopen sqlite: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, "UPDATE schema_migrations SET checksum = ? WHERE version = 1", wantChecksum); err != nil {
		rawDB.Close()
		t.Fatalf("restore checksum: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx,
		"INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)",
		999, "0999_future.sql", strings.Repeat("a", 64), int64(999999),
	); err != nil {
		rawDB.Close()
		t.Fatalf("insert future migration row: %v", err)
	}
	if err := rawDB.Close(); err != nil {
		t.Fatalf("close raw db: %v", err)
	}

	if _, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dbPath, Logger: logger.Nop()}); !errors.Is(err, ErrUnknownMigrationVersion) {
		t.Fatalf("expected ErrUnknownMigrationVersion on reopen, got %v", err)
	}
}

func TestSQLiteAuthLifecycleTokenHashingAndRestartPersistence(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "nested", "freelands.db")
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	db, err := Open(ctx, Options{
		Driver: DriverSQLite,
		DSN:    dbPath,
		Logger: logger.Nop(),
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	if db.Driver() != DriverSQLite {
		t.Fatalf("expected driver sqlite, got %q", db.Driver())
	}
	if err := db.Ping(ctx); err != nil {
		t.Fatalf("Ping failed: %v", err)
	}

	svc := auth.New(auth.Options{
		TokenTTL: time.Hour,
		Logger:   logger.Nop(),
		Now:      func() time.Time { return now },
	}, db.Accounts(), db.Tokens(), auth.NewBcryptHasher(bcrypt.MinCost))

	regID, err := svc.Register(ctx, "  Aldric ", "secretpass1")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if _, err := svc.Register(ctx, "ALDRIC", "secretpass2"); !errors.Is(err, auth.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken on case-insensitive duplicate, got %v", err)
	}

	sessKeep, err := svc.Login(ctx, "aldric", "secretpass1")
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	sessLogout, err := svc.Login(ctx, "Aldric", "secretpass1")
	if err != nil {
		t.Fatalf("second Login failed: %v", err)
	}

	// Verify plaintext Bearer token is never stored in auth_sessions.
	var hashCount int
	if err := db.sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM auth_sessions WHERE token_hash = ?", sessKeep.Token).Scan(&hashCount); err != nil {
		t.Fatalf("query raw token check failed: %v", err)
	}
	if hashCount != 0 {
		t.Fatal("expected plaintext token never stored in auth_sessions")
	}

	// Expired session created at T+0 (valid for 10s), then DB reopened at T+20s should prune it.
	svcShort := auth.New(auth.Options{
		TokenTTL: 10 * time.Second,
		Logger:   logger.Nop(),
		Now:      func() time.Time { return now },
	}, db.Accounts(), db.Tokens(), auth.NewBcryptHasher(bcrypt.MinCost))
	sessExpired, err := svcShort.Login(ctx, "Aldric", "secretpass1")
	if err != nil {
		t.Fatalf("short TTL login failed: %v", err)
	}

	if _, err := svc.Logout(ctx, sessLogout.Token); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := svc.ValidateToken(ctx, sessLogout.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken after logout, got %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("db.Close failed: %v", err)
	}

	// Simulate server restart 20 seconds later: expired session is pruned on Open; valid session & account persist.
	reopenNow := now.Add(20 * time.Second)
	db2, err := Open(ctx, Options{
		Driver: DriverSQLite,
		DSN:    dbPath,
		Logger: logger.Nop(),
		Now:    func() time.Time { return reopenNow },
	})
	if err != nil {
		t.Fatalf("reopen sqlite failed: %v", err)
	}
	defer db2.Close()

	// Confirmed pruned from table (only sessKeep remains).
	var remaining int
	if err := db2.sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM auth_sessions").Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("expected 1 remaining auth session after startup prune, got %d (err=%v)", remaining, err)
	}

	svc2 := auth.New(auth.Options{
		TokenTTL: time.Hour,
		Logger:   logger.Nop(),
		Now:      func() time.Time { return reopenNow },
	}, db2.Accounts(), db2.Tokens(), auth.NewBcryptHasher(bcrypt.MinCost))

	gotID, err := svc2.ValidateToken(ctx, sessKeep.Token)
	if err != nil || gotID != regID {
		t.Fatalf("expected persisted session to validate after restart, id=%+v err=%v", gotID, err)
	}
	if _, err := svc2.ValidateToken(ctx, sessExpired.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected pruned session to return ErrInvalidToken, got %v", err)
	}
	if _, err := svc2.Login(ctx, "Aldric", "secretpass1"); err != nil {
		t.Fatalf("expected persisted account login after restart, got %v", err)
	}
}

func TestSQLiteConcurrentDuplicateRegistration(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, Options{
		Driver: DriverSQLite,
		DSN:    filepath.Join(t.TempDir(), "race.db"),
		Logger: logger.Nop(),
	})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	defer db.Close()

	svc := auth.New(auth.Options{Logger: logger.Nop()}, db.Accounts(), db.Tokens(), auth.NewBcryptHasher(bcrypt.MinCost))

	const workers = 12
	startGate := make(chan struct{})
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		taken     atomic.Int32
	)

	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate
			username := "Aldric"
			if idx%2 == 1 {
				username = "aldric"
			}
			_, regErr := svc.Register(ctx, username, "secretpass1")
			if regErr == nil {
				succeeded.Add(1)
			} else if errors.Is(regErr, auth.ErrUsernameTaken) {
				taken.Add(1)
			} else {
				t.Errorf("unexpected error from concurrent Register %d: %v", idx, regErr)
			}
		}(i)
	}

	close(startGate)
	wg.Wait()

	if succeeded.Load() != 1 || taken.Load() != workers-1 {
		t.Fatalf("expected 1 success and %d ErrUsernameTaken, got succeeded=%d taken=%d", workers-1, succeeded.Load(), taken.Load())
	}
}

func TestSQLiteForeignKeyCascade(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, Options{
		Driver: DriverSQLite,
		DSN:    ":memory:",
		Logger: logger.Nop(),
	})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	defer db.Close()

	svc := auth.New(auth.Options{Logger: logger.Nop()}, db.Accounts(), db.Tokens(), auth.NewBcryptHasher(bcrypt.MinCost))
	id, err := svc.Register(ctx, "Lyra", "secretpass1")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	sess, err := svc.Login(ctx, "Lyra", "secretpass1")
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}

	if _, err := db.sqlDB.ExecContext(ctx, "DELETE FROM accounts WHERE id = ?", id.AccountID.String()); err != nil {
		t.Fatalf("delete account failed: %v", err)
	}
	if _, err := svc.ValidateToken(ctx, sess.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected cascading delete on auth_sessions, got %v", err)
	}
}

func TestOpenRejectsUnsupportedDriver(t *testing.T) {
	_, err := Open(context.Background(), Options{
		Driver: fmt.Sprintf("%s-unknown", DriverSQLite),
		DSN:    ":memory:",
	})
	if !errors.Is(err, ErrUnsupportedDriver) {
		t.Fatalf("expected ErrUnsupportedDriver, got %v", err)
	}
}
