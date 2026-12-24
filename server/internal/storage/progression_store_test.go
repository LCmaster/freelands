package storage

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestMigration0005ArchivesLegacyDefenseAndAddsUnarmed(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "mig0005.db")
	d := sqliteDialect{}

	sqlDB, err := d.open(ctx, dsn)
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}

	preFS := fstest.MapFS{}
	for _, name := range []string{
		"migrations/0001_init_auth.sql",
		"migrations/0002_create_characters.sql",
		"migrations/0003_create_character_items.sql",
		"migrations/0004_create_character_disciplines.sql",
	} {
		data, err := fs.ReadFile(embeddedMigrations, name)
		if err != nil {
			t.Fatalf("read migration %s: %v", name, err)
		}
		preFS[name] = &fstest.MapFile{Data: data}
	}

	if err := migrate(ctx, sqlDB, d, preFS, "migrations", time.Now, logger.Nop()); err != nil {
		t.Fatalf("apply 0001..0004 failed: %v", err)
	}

	accID := uuid.New()
	chWithDef := uuid.New()
	chZeroDef := uuid.New()
	nowNs := time.Now().UTC().UnixNano()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO accounts (id, username, username_normalized, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		accID.String(), "mig_user", "mig_user", "$2a$04$dummyhash0000000000000000000000000000000000000000000", nowNs,
	); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	for _, row := range []struct {
		id      uuid.UUID
		name    string
		defense int
		blades  int
	}{
		{chWithDef, "ShieldBearer", 345, 210},
		{chZeroDef, "FreshHero", 0, 50},
	} {
		if _, err := sqlDB.ExecContext(ctx,
			`INSERT INTO characters (id, account_id, name, name_normalized, vigor, might, quickness, acuity, resolve, wait_period, last_respecialized_at, created_at) VALUES (?, ?, ?, ?, 15, 15, 15, 15, 15, 0, ?, ?)`,
			row.id.String(), accID.String(), row.name, row.name, nowNs, nowNs,
		); err != nil {
			t.Fatalf("insert character %s: %v", row.name, err)
		}
		if _, err := sqlDB.ExecContext(ctx,
			`INSERT INTO character_disciplines (character_id, defense, blades) VALUES (?, ?, ?)`,
			row.id.String(), row.defense, row.blades,
		); err != nil {
			t.Fatalf("insert disciplines %s: %v", row.name, err)
		}
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close pre-0005 db: %v", err)
	}

	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open with migration 0005 failed: %v", err)
	}
	defer func() { _ = db.Close() }()

	// Existing Blades preserved, Unarmed initialized to 0 (never silently converted from Defense).
	gotWithDef, ok, err := db.Characters().GetByIDAndAccount(ctx, character.CharacterID(chWithDef), character.AccountID(accID))
	if err != nil || !ok {
		t.Fatalf("GetByIDAndAccount(chWithDef) = (ok=%v, err=%v)", ok, err)
	}
	if gotWithDef.Disciplines.Blades != 210 || gotWithDef.Disciplines.Unarmed != 0 {
		t.Fatalf("unexpected migrated disciplines: %+v", gotWithDef.Disciplines)
	}

	// Non-zero legacy Defense value archived intact.
	var archivedDefense int
	if err := db.sqlDB.QueryRowContext(ctx, `SELECT defense FROM legacy_character_defense_proficiencies WHERE character_id = ?`, chWithDef.String()).Scan(&archivedDefense); err != nil {
		t.Fatalf("expected archived defense row: %v", err)
	}
	if archivedDefense != 345 {
		t.Fatalf("archived defense = %d, want 345", archivedDefense)
	}

	// Zero legacy Defense row is not archived.
	var zeroArchiveCount int
	if err := db.sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM legacy_character_defense_proficiencies WHERE character_id = ?`, chZeroDef.String()).Scan(&zeroArchiveCount); err != nil {
		t.Fatalf("count zero archive: %v", err)
	}
	if zeroArchiveCount != 0 {
		t.Fatalf("expected 0 archived rows for zero Defense character, got %d", zeroArchiveCount)
	}
}

func TestCharacterProgressionStorePersistenceAndAtomicLoadout(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "prog.db")
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}

	accID, chID := seedTestAccountAndCharacter(t, db, "Scholar")
	store := db.CharacterProgression()

	// Permanent discovery (idempotent).
	if err := store.AddDiscoveredTechnique(ctx, chID, "/blades/quick_slash"); err != nil {
		t.Fatalf("AddDiscoveredTechnique: %v", err)
	}
	if err := store.AddDiscoveredTechnique(ctx, chID, "/blades/quick_slash"); err != nil {
		t.Fatalf("idempotent AddDiscoveredTechnique: %v", err)
	}
	if err := store.AddDiscoveredTechnique(ctx, chID, "/restoration/mend"); err != nil {
		t.Fatalf("AddDiscoveredTechnique 2: %v", err)
	}

	if err := store.SaveLoadout(ctx, chID, []progression.TechniqueID{"/blades/quick_slash", "/restoration/mend"}); err != nil {
		t.Fatalf("SaveLoadout: %v", err)
	}

	// Duplicate technique fails atomically and leaves previous loadout unchanged.
	if err := store.SaveLoadout(ctx, chID, []progression.TechniqueID{"/restoration/mend", "/restoration/mend"}); !errors.Is(err, progression.ErrDuplicateTechnique) {
		t.Fatalf("expected ErrDuplicateTechnique, got %v", err)
	}

	// Empty technique IDs are rejected without modifying state.
	if err := store.AddDiscoveredTechnique(ctx, chID, ""); !errors.Is(err, progression.ErrTechniqueNotFound) {
		t.Fatalf("expected ErrTechniqueNotFound for empty discovered technique, got %v", err)
	}
	if err := store.SaveLoadout(ctx, chID, []progression.TechniqueID{"/blades/quick_slash", ""}); !errors.Is(err, progression.ErrTechniqueNotFound) {
		t.Fatalf("expected ErrTechniqueNotFound for empty loadout entry, got %v", err)
	}

	// Exceeding 5 slots fails without modifying existing loadout.
	if err := store.SaveLoadout(ctx, chID, []progression.TechniqueID{"a", "b", "c", "d", "e", "f"}); !errors.Is(err, progression.ErrTooManyTechniques) {
		t.Fatalf("expected ErrTooManyTechniques, got %v", err)
	}

	// Unknown character fails cleanly.
	unknownID := character.NewCharacterID()
	if _, err := store.LoadCharacterProgression(ctx, unknownID); !errors.Is(err, character.ErrNotFound) {
		t.Fatalf("expected ErrNotFound loading unknown character, got %v", err)
	}
	if err := store.SaveLoadout(ctx, unknownID, []progression.TechniqueID{"/blades/quick_slash"}); !errors.Is(err, character.ErrNotFound) {
		t.Fatalf("expected ErrNotFound saving loadout for unknown character, got %v", err)
	}

	// Reopen DB and verify persistence.
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	db2, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("reopen sqlite: %v", err)
	}
	defer func() { _ = db2.Close() }()

	// Migration 0006 must have dropped the legacy character_discovered_nodes table.
	var legacyNodesTable int
	if err := db2.sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'character_discovered_nodes'`).Scan(&legacyNodesTable); err != nil {
		t.Fatalf("check legacy nodes table: %v", err)
	}
	if legacyNodesTable != 0 {
		t.Fatalf("expected character_discovered_nodes table to be dropped by migration 0006")
	}

	rec, err := db2.CharacterProgression().LoadCharacterProgression(ctx, chID)
	if err != nil {
		t.Fatalf("LoadCharacterProgression: %v", err)
	}
	if len(rec.DiscoveredTechniques) != 2 {
		t.Fatalf("unexpected discovered techniques: %+v", rec.DiscoveredTechniques)
	}
	if len(rec.Loadout) != 2 || rec.Loadout[0] != "/blades/quick_slash" || rec.Loadout[1] != "/restoration/mend" {
		t.Fatalf("unexpected loadout after failed duplicate update: %+v", rec.Loadout)
	}

	// Delete cascades cleanly.
	if err := db2.Characters().DeleteByIDAndAccount(ctx, chID, accID); err != nil {
		t.Fatalf("DeleteByIDAndAccount: %v", err)
	}
	for _, tbl := range []string{"character_discovered_techniques", "character_loadout"} {
		var cnt int
		if err := db2.sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+tbl+` WHERE character_id = ?`, chID.String()).Scan(&cnt); err != nil {
			t.Fatalf("count %s: %v", tbl, err)
		}
		if cnt != 0 {
			t.Fatalf("expected 0 rows in %s after cascade delete, got %d", tbl, cnt)
		}
	}
}
