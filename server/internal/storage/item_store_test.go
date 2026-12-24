package storage

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

func seedTestAccountAndCharacter(t *testing.T, db *DB, name string) (character.AccountID, character.CharacterID) {
	t.Helper()
	ctx := context.Background()
	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     name + "_user",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create failed: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(accID),
		name,
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create failed: %v", err)
	}
	return ch.OwnerID, ch.ID
}

func TestCharacterItemStoreSaveLoadConstraintsAndCascade(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "items.db")
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}

	acc1, ch1 := seedTestAccountAndCharacter(t, db, "HeroOne")
	_, ch2 := seedTestAccountAndCharacter(t, db, "HeroTwo")

	instSword := uuid.NewString()
	instCap := uuid.NewString()

	records := []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/materials/rat_tail",
			Quantity:     7,
		},
		{
			Container:    character.ContainerInventory,
			Slot:         "1",
			DefinitionID: "/currency/gold_coin",
			Quantity:     125,
		},
		{
			Container:    character.ContainerInventory,
			Slot:         "5",
			DefinitionID: "/weapons/worn_shortsword",
			InstanceID:   instSword,
			Quantity:     1,
		},
		{
			Container:    character.ContainerEquipment,
			Slot:         "head",
			DefinitionID: "/armor/leather_cap",
			InstanceID:   instCap,
			Quantity:     1,
		},
	}

	if err := db.CharacterItems().SaveCharacterState(ctx, ch1, records); err != nil {
		t.Fatalf("SaveCharacterState failed: %v", err)
	}

	// Duplicate instance_id across characters fails atomically via unique partial index.
	if err := db.CharacterItems().SaveCharacterState(ctx, ch2, []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/weapons/worn_shortsword",
			InstanceID:   instSword,
			Quantity:     1,
		},
	}); !errors.Is(err, character.ErrDuplicateItemInstance) {
		t.Fatalf("expected ErrDuplicateItemInstance across characters, got %v", err)
	}

	// Failed save on ch1 leaves previous ch1 items (including currency stack) intact (atomic rollback).
	badTransfer := []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/weapons/worn_shortsword",
			InstanceID:   instSword,
			Quantity:     2, // violates CHECK (instance_id IS NOT NULL AND quantity = 1)
		},
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, ch1, badTransfer); err == nil {
		t.Fatal("expected CHECK constraint failure when saving instance with quantity=2")
	}

	// Re-open database from disk to verify persistence across server restarts.
	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	db2, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("re-Open sqlite failed: %v", err)
	}
	defer db2.Close()

	loaded, err := db2.CharacterItems().LoadCharacterItems(ctx, ch1)
	if err != nil {
		t.Fatalf("LoadCharacterItems failed: %v", err)
	}
	if len(loaded) != 4 {
		t.Fatalf("unexpected loaded state: len=%d records=%+v", len(loaded), loaded)
	}

	gotMap := make(map[string]character.ItemRecord)
	for _, r := range loaded {
		gotMap[string(r.Container)+":"+r.Slot] = r
	}
	if gotMap["inventory:0"].Quantity != 7 || gotMap["inventory:0"].InstanceID != "" {
		t.Fatalf("unexpected stack record: %+v", gotMap["inventory:0"])
	}
	if gotMap["inventory:1"].DefinitionID != "/currency/gold_coin" || gotMap["inventory:1"].Quantity != 125 || gotMap["inventory:1"].InstanceID != "" {
		t.Fatalf("unexpected currency stack record: %+v", gotMap["inventory:1"])
	}
	if gotMap["inventory:5"].InstanceID != instSword || gotMap["inventory:5"].Quantity != 1 {
		t.Fatalf("unexpected inventory instance record: %+v", gotMap["inventory:5"])
	}
	if gotMap["equipment:head"].InstanceID != instCap || gotMap["equipment:head"].DefinitionID != "/armor/leather_cap" {
		t.Fatalf("unexpected equipment record: %+v", gotMap["equipment:head"])
	}

	// Verify atomic equip transfer (move sword from inventory:5 to equipment:main_hand).
	afterEquip := []character.ItemRecord{
		gotMap["inventory:0"],
		gotMap["inventory:1"],
		gotMap["equipment:head"],
		{
			Container:    character.ContainerEquipment,
			Slot:         "main_hand",
			DefinitionID: "/weapons/worn_shortsword",
			InstanceID:   instSword,
			Quantity:     1,
		},
	}
	if err := db2.CharacterItems().SaveCharacterState(ctx, ch1, afterEquip); err != nil {
		t.Fatalf("atomic equip save failed: %v", err)
	}

	// Character deletion cascades cleanly to character_items.
	if err := db2.Characters().DeleteByIDAndAccount(ctx, ch1, acc1); err != nil {
		t.Fatalf("DeleteByIDAndAccount failed: %v", err)
	}
	var count int
	if err := db2.sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM character_items WHERE character_id = ?", ch1.String()).Scan(&count); err != nil {
		t.Fatalf("count character_items failed: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 character_items rows after character deletion, got %d", count)
	}
}

func TestMigration0007StacksLegacyStandardEquipment(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "mig0007.db")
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
		"migrations/0005_m4_progression.sql",
		"migrations/0006_drop_discovered_nodes.sql",
	} {
		data, err := fs.ReadFile(embeddedMigrations, name)
		if err != nil {
			t.Fatalf("read migration %s: %v", name, err)
		}
		preFS[name] = &fstest.MapFile{Data: data}
	}

	if err := migrate(ctx, sqlDB, d, preFS, "migrations", time.Now, logger.Nop()); err != nil {
		t.Fatalf("apply 0001..0006 failed: %v", err)
	}

	accID := uuid.New()
	chID := uuid.New()
	nowNs := time.Now().UTC().UnixNano()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO accounts (id, username, username_normalized, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		accID.String(), "mig7_user", "mig7_user", "$2a$04$dummyhash0000000000000000000000000000000000000000000", nowNs,
	); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO characters (id, account_id, name, name_normalized, vigor, might, quickness, acuity, resolve, wait_period, last_respecialized_at, created_at) VALUES (?, ?, ?, ?, 15, 15, 15, 15, 15, 0, ?, ?)`,
		chID.String(), accID.String(), "StackHero", "stackhero", nowNs, nowNs,
	); err != nil {
		t.Fatalf("insert character: %v", err)
	}

	// Seed 12 individual leather caps (slots 0..11), 1 equipped shortsword, and 1 unrelated unique item.
	for i := 0; i < 12; i++ {
		if _, err := sqlDB.ExecContext(ctx,
			`INSERT INTO character_items (character_id, container, slot, definition_id, instance_id, quantity) VALUES (?, 'inventory', ?, '/armor/leather_cap', ?, 1)`,
			chID.String(), strconv.Itoa(i), uuid.NewString(),
		); err != nil {
			t.Fatalf("insert leather_cap %d: %v", i, err)
		}
	}
	uniqueInst := uuid.NewString()
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO character_items (character_id, container, slot, definition_id, instance_id, quantity) VALUES (?, 'inventory', '15', '/weapons/relic_blade', ?, 1)`,
		chID.String(), uniqueInst,
	); err != nil {
		t.Fatalf("insert unique relic: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO character_items (character_id, container, slot, definition_id, instance_id, quantity) VALUES (?, 'equipment', 'main_hand', '/weapons/worn_shortsword', ?, 1)`,
		chID.String(), uuid.NewString(),
	); err != nil {
		t.Fatalf("insert equipped shortsword: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close pre-0007 db: %v", err)
	}

	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open with migration 0007 failed: %v", err)
	}
	defer func() { _ = db.Close() }()

	loaded, err := db.CharacterItems().LoadCharacterItems(ctx, character.CharacterID(chID))
	if err != nil {
		t.Fatalf("LoadCharacterItems failed: %v", err)
	}
	got := make(map[string]character.ItemRecord)
	for _, r := range loaded {
		got[string(r.Container)+":"+r.Slot] = r
	}
	if len(got) != 4 {
		t.Fatalf("expected 4 migrated rows (cap x10, cap x2, relic, eq sword), got %+v", got)
	}
	if got["inventory:0"].DefinitionID != "/armor/leather_cap" || got["inventory:0"].Quantity != 10 || got["inventory:0"].InstanceID != "" {
		t.Fatalf("unexpected cap stack 1: %+v", got["inventory:0"])
	}
	if got["inventory:10"].DefinitionID != "/armor/leather_cap" || got["inventory:10"].Quantity != 2 || got["inventory:10"].InstanceID != "" {
		t.Fatalf("unexpected cap stack 2: %+v", got["inventory:10"])
	}
	if got["inventory:15"].DefinitionID != "/weapons/relic_blade" || got["inventory:15"].InstanceID != uniqueInst {
		t.Fatalf("expected unique relic preserved untouched, got %+v", got["inventory:15"])
	}
	if got["equipment:main_hand"].DefinitionID != "/weapons/worn_shortsword" || got["equipment:main_hand"].InstanceID != "" || got["equipment:main_hand"].Quantity != 1 {
		t.Fatalf("expected equipped shortsword cleared of instance_id, got %+v", got["equipment:main_hand"])
	}
}
