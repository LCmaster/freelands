package storage

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestCharacterDisciplinesRoundTripUpdateAndCascade(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "disciplines.db")
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "disc_user",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}

	chZero, err := character.NewCharacter(
		character.AccountID(accID),
		"ZeroHero",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if err := db.Characters().Create(ctx, chZero); err != nil {
		t.Fatalf("Create zero character failed: %v", err)
	}

	chSeeded, err := character.NewCharacter(
		character.AccountID(accID),
		"SeededHero",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	chSeeded.Disciplines = progression.Disciplines{
		HeavyArms:    100,
		Defense:      200,
		Blades:       300,
		Stealth:      400,
		Marksmanship: 500,
		Wildcraft:    600,
		Artifice:     700,
		Arcana:       800,
		Restoration:  999,
	}
	if err := db.Characters().Create(ctx, chSeeded); err != nil {
		t.Fatalf("Create seeded character failed: %v", err)
	}

	// Verify duplicate name still maps to ErrNameTaken inside the transaction.
	dupChar, err := character.NewCharacter(
		character.AccountID(accID),
		"ZeroHero",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter dup failed: %v", err)
	}
	if err := db.Characters().Create(ctx, dupChar); !errors.Is(err, character.ErrNameTaken) {
		t.Fatalf("expected ErrNameTaken on duplicate name, got %v", err)
	}

	// Update disciplines on chZero.
	updated := progression.Disciplines{
		HeavyArms:    15,
		Defense:      199,
		Blades:       200,
		Stealth:      399,
		Marksmanship: 400,
		Wildcraft:    599,
		Artifice:     600,
		Arcana:       799,
		Restoration:  800,
	}
	if err := db.Characters().UpdateDisciplines(ctx, chZero.ID, updated); err != nil {
		t.Fatalf("UpdateDisciplines failed: %v", err)
	}

	// Validation and not-found checks.
	if err := db.Characters().UpdateDisciplines(ctx, character.CharacterID(uuid.Nil), updated); !errors.Is(err, character.ErrInvalidCharacterId) {
		t.Fatalf("expected ErrInvalidCharacterId, got %v", err)
	}
	invalidDisc := updated
	invalidDisc.Arcana = 1000
	if err := db.Characters().UpdateDisciplines(ctx, chZero.ID, invalidDisc); !errors.Is(err, character.ErrInvalidDisciplines) {
		t.Fatalf("expected ErrInvalidDisciplines from UpdateDisciplines, got %v", err)
	}
	badCreate := chZero
	badCreate.ID = character.NewCharacterID()
	badCreate.Name = "BadCreate"
	badCreate.Disciplines = invalidDisc
	if err := db.Characters().Create(ctx, badCreate); !errors.Is(err, character.ErrInvalidDisciplines) {
		t.Fatalf("expected ErrInvalidDisciplines from Create, got %v", err)
	}
	if err := db.Characters().UpdateDisciplines(ctx, character.NewCharacterID(), updated); !errors.Is(err, character.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown character, got %v", err)
	}

	// Direct SQL CHECK constraint checks (< 0 and >= 1000).
	if _, err := db.sqlDB.ExecContext(ctx, `UPDATE character_disciplines SET blades = -1 WHERE character_id = ?`, chZero.ID.String()); err == nil {
		t.Fatal("expected CHECK constraint to reject negative proficiency")
	}
	if _, err := db.sqlDB.ExecContext(ctx, `UPDATE character_disciplines SET blades = 1000 WHERE character_id = ?`, chZero.ID.String()); err == nil {
		t.Fatal("expected CHECK constraint to reject proficiency 1000")
	}

	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	// Reopen DB to verify persistence.
	db2, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("reopen sqlite failed: %v", err)
	}
	defer func() { _ = db2.Close() }()

	gotZero, ok, err := db2.Characters().GetByIDAndAccount(ctx, chZero.ID, character.AccountID(accID))
	if err != nil || !ok {
		t.Fatalf("GetByIDAndAccount(chZero) = (ok=%v, err=%v)", ok, err)
	}
	if gotZero.Disciplines != updated {
		t.Fatalf("chZero.Disciplines = %+v, want %+v", gotZero.Disciplines, updated)
	}

	gotSeeded, ok, err := db2.Characters().GetByIDAndAccount(ctx, chSeeded.ID, character.AccountID(accID))
	if err != nil || !ok {
		t.Fatalf("GetByIDAndAccount(chSeeded) = (ok=%v, err=%v)", ok, err)
	}
	if gotSeeded.Disciplines != chSeeded.Disciplines {
		t.Fatalf("chSeeded.Disciplines = %+v, want %+v", gotSeeded.Disciplines, chSeeded.Disciplines)
	}

	listed, err := db2.Characters().ListByAccount(ctx, character.AccountID(accID))
	if err != nil {
		t.Fatalf("ListByAccount failed: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("expected 2 characters, got %d", len(listed))
	}
	byID := make(map[character.CharacterID]progression.Disciplines, len(listed))
	for _, ch := range listed {
		byID[ch.ID] = ch.Disciplines
	}
	if byID[chZero.ID] != updated {
		t.Fatalf("ListByAccount chZero disciplines = %+v, want %+v", byID[chZero.ID], updated)
	}
	if byID[chSeeded.ID] != chSeeded.Disciplines {
		t.Fatalf("ListByAccount chSeeded disciplines = %+v, want %+v", byID[chSeeded.ID], chSeeded.Disciplines)
	}

	// Verify ON DELETE CASCADE removes the character_disciplines row.
	if err := db2.Characters().DeleteByIDAndAccount(ctx, chZero.ID, character.AccountID(accID)); err != nil {
		t.Fatalf("DeleteByIDAndAccount failed: %v", err)
	}
	var count int
	if err := db2.sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM character_disciplines WHERE character_id = ?`, chZero.ID.String()).Scan(&count); err != nil {
		t.Fatalf("count character_disciplines failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected cascade delete to leave 0 rows for chZero, got %d", count)
	}
}

func TestCharacterDisciplinesMigrationBackfill(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "backfill.db")
	d := sqliteDialect{}

	sqlDB, err := d.open(ctx, dsn)
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}

	// Build a filesystem containing only migrations 0001..0003.
	preFS := fstest.MapFS{}
	for _, name := range []string{
		"migrations/0001_init_auth.sql",
		"migrations/0002_create_characters.sql",
		"migrations/0003_create_character_items.sql",
	} {
		data, err := fs.ReadFile(embeddedMigrations, name)
		if err != nil {
			t.Fatalf("read embedded migration %s: %v", name, err)
		}
		preFS[name] = &fstest.MapFile{Data: data}
	}

	if err := migrate(ctx, sqlDB, d, preFS, "migrations", time.Now, logger.Nop()); err != nil {
		t.Fatalf("apply pre-0004 migrations failed: %v", err)
	}

	accID := uuid.New()
	chID := uuid.New()
	nowNs := time.Now().UTC().UnixNano()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO accounts (id, username, username_normalized, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		accID.String(), "legacy_user", "legacy_user", "$2a$04$dummyhash0000000000000000000000000000000000000000000", nowNs,
	); err != nil {
		t.Fatalf("insert legacy account failed: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO characters (id, account_id, name, name_normalized, vigor, might, quickness, acuity, resolve, wait_period, last_respecialized_at, created_at) VALUES (?, ?, ?, ?, 15, 15, 15, 15, 15, 0, ?, ?)`,
		chID.String(), accID.String(), "LegacyHero", "legacyhero", nowNs, nowNs,
	); err != nil {
		t.Fatalf("insert legacy character failed: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close pre-0004 db failed: %v", err)
	}

	// Open with full migrations (0001..0004) and confirm the legacy character is backfilled to zeros.
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open with migration 0004 failed: %v", err)
	}
	defer func() { _ = db.Close() }()

	got, ok, err := db.Characters().GetByIDAndAccount(ctx, character.CharacterID(chID), character.AccountID(accID))
	if err != nil || !ok {
		t.Fatalf("GetByIDAndAccount(legacy) = (ok=%v, err=%v)", ok, err)
	}
	if got.Disciplines != (progression.Disciplines{}) {
		t.Fatalf("expected backfilled zero disciplines, got %+v", got.Disciplines)
	}
}

func TestCharacterDisciplinesMissingRowIntegrityError(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "missing_disc.db")
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}
	defer func() { _ = db.Close() }()

	accID, chID := seedTestAccountAndCharacter(t, db, "OrphanHero")

	if _, err := db.sqlDB.ExecContext(ctx, `DELETE FROM character_disciplines WHERE character_id = ?`, chID.String()); err != nil {
		t.Fatalf("delete character_disciplines row failed: %v", err)
	}

	if _, ok, err := db.Characters().GetByIDAndAccount(ctx, chID, accID); !errors.Is(err, ErrMissingCharacterDisciplines) || ok {
		t.Fatalf("GetByIDAndAccount = (ok=%v, err=%v), want (false, ErrMissingCharacterDisciplines)", ok, err)
	}
	if _, err := db.Characters().ListByAccount(ctx, accID); !errors.Is(err, ErrMissingCharacterDisciplines) {
		t.Fatalf("ListByAccount err = %v, want ErrMissingCharacterDisciplines", err)
	}
}
