package storage

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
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

	svc := auth.New(auth.Options{Logger: logger.Nop()}, db.Accounts(), db.Tokens(), auth.SaltedSHA256Hasher{})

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

	svc := auth.New(auth.Options{Logger: logger.Nop()}, db.Accounts(), db.Tokens(), auth.SaltedSHA256Hasher{})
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
