package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
)

func TestCharacterStoreAppearanceRoundTripAndDelete(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dbPath, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite: %v", err)
	}
	defer func() { _ = db.Close() }()

	accID := auth.NewAccountID()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           accID,
		Username:     "tester",
		PasswordHash: "hash",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Create account: %v", err)
	}

	custom := character.CharacterAppearance{
		Body:        "female",
		SkinColor:   "tan",
		Hair:        "buns",
		HairColor:   "auburn",
		Beard:       false,
		Outfit:      "peasant",
		OutfitColor: "crimson",
		AccentColor: "slate",
		Pauldron:    false,
		Hood:        false,
	}
	ch, err := character.NewCharacterWithAppearance(
		character.AccountID(accID),
		"Lyra",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
		custom,
	)
	if err != nil {
		t.Fatalf("NewCharacterWithAppearance: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Create character: %v", err)
	}

	got, found, err := db.Characters().GetByIDAndAccount(ctx, ch.ID, character.AccountID(accID))
	if err != nil || !found {
		t.Fatalf("GetByIDAndAccount: found=%v err=%v", found, err)
	}
	if got.Appearance != custom {
		t.Fatalf("appearance mismatch: got %+v want %+v", got.Appearance, custom)
	}

	list, err := db.Characters().ListByAccount(ctx, character.AccountID(accID))
	if err != nil || len(list) != 1 || list[0].Appearance != custom {
		t.Fatalf("ListByAccount mismatch: len=%d err=%v list=%+v", len(list), err, list)
	}

	// Simulate legacy empty appearance column -> falls back to DefaultAppearance.
	if _, err := db.sqlDB.ExecContext(ctx, `UPDATE characters SET appearance = '' WHERE id = ?`, ch.ID.String()); err != nil {
		t.Fatalf("clear appearance: %v", err)
	}
	legacy, found, err := db.Characters().GetByIDAndAccount(ctx, ch.ID, character.AccountID(accID))
	if err != nil || !found {
		t.Fatalf("GetByIDAndAccount legacy: found=%v err=%v", found, err)
	}
	if legacy.Appearance != character.DefaultAppearance() {
		t.Fatalf("expected default appearance for empty column, got %+v", legacy.Appearance)
	}

	if err := db.Characters().DeleteByIDAndAccount(ctx, ch.ID, character.AccountID(accID)); err != nil {
		t.Fatalf("DeleteByIDAndAccount: %v", err)
	}
	if err := db.Characters().DeleteByIDAndAccount(ctx, ch.ID, character.AccountID(accID)); !errors.Is(err, character.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
}

func TestCharacterStoreConcurrentSlotCap(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "slotcap.db")
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dbPath, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite: %v", err)
	}
	defer func() { _ = db.Close() }()

	accID := auth.NewAccountID()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           accID,
		Username:     "racer",
		PasswordHash: "hash",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Create account: %v", err)
	}
	attr := character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15}

	const attempts = 10
	errs := make(chan error, attempts)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range attempts {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			ch, chErr := character.NewCharacter(character.AccountID(accID), fmt.Sprintf("Racer%d", idx), attr)
			if chErr != nil {
				errs <- chErr
				return
			}
			errs <- db.Characters().Create(ctx, ch)
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)

	created := 0
	tooMany := 0
	for err := range errs {
		switch {
		case err == nil:
			created++
		case errors.Is(err, character.ErrTooManyCharacters):
			tooMany++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if created != character.MaxCharactersPerAccount || tooMany != attempts-character.MaxCharactersPerAccount {
		t.Fatalf("got created=%d tooMany=%d, want created=%d tooMany=%d",
			created, tooMany, character.MaxCharactersPerAccount, attempts-character.MaxCharactersPerAccount)
	}
}

func TestCharacterStoreUsesInjectedAppearanceCatalog(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dataDir, "characters"), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	customJSON := `{
		"version": 1,
		"default": {
			"body": "male",
			"skin_color": "warm",
			"hair": "braids",
			"hair_color": "chestnut",
			"beard": false,
			"outfit": "knight",
			"outfit_color": "emerald",
			"accent_color": "emerald",
			"pauldron": true,
			"hood": false
		},
		"bodies": [{ "id": "male", "label": "Male" }],
		"outfits": [{ "id": "knight", "label": "Knight", "supports_pauldron": true, "supports_hood": false }],
		"hairs": [{ "id": "braids", "label": "Braids" }],
		"skin_colors": [{ "id": "warm", "label": "Warm", "hex": "#f2c5a6" }],
		"hair_colors": [{ "id": "chestnut", "label": "Chestnut", "hex": "#6e3b1e" }],
		"outfit_colors": [{ "id": "emerald", "label": "Emerald", "hex": "#2f8f5b" }]
	}`
	if err := os.WriteFile(filepath.Join(dataDir, "characters", "appearance.json"), []byte(customJSON), 0o600); err != nil {
		t.Fatalf("write appearance.json: %v", err)
	}
	customCat, err := character.LoadAppearanceCatalog(dataDir)
	if err != nil {
		t.Fatalf("LoadAppearanceCatalog: %v", err)
	}

	dbPath := filepath.Join(t.TempDir(), "custom_cat.db")
	db, err := Open(ctx, Options{
		Driver:            DriverSQLite,
		DSN:               dbPath,
		Logger:            logger.Nop(),
		AppearanceCatalog: customCat,
	})
	if err != nil {
		t.Fatalf("Open sqlite: %v", err)
	}
	defer func() { _ = db.Close() }()

	accID := auth.NewAccountID()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           accID,
		Username:     "knight_user",
		PasswordHash: "hash",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Create account: %v", err)
	}

	ch, err := character.NewCharacterWithCatalog(
		character.AccountID(accID),
		"Gawain",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
		customCat.Default,
		customCat,
	)
	if err != nil {
		t.Fatalf("NewCharacterWithCatalog: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Create character: %v", err)
	}

	got, found, err := db.Characters().GetByIDAndAccount(ctx, ch.ID, character.AccountID(accID))
	if err != nil || !found {
		t.Fatalf("GetByIDAndAccount: found=%v err=%v", found, err)
	}
	if got.Appearance != customCat.Default {
		t.Fatalf("SQLite appearance mismatch: got %+v want %+v", got.Appearance, customCat.Default)
	}

	list, err := db.Characters().ListByAccount(ctx, character.AccountID(accID))
	if err != nil || len(list) != 1 || list[0].Appearance != customCat.Default {
		t.Fatalf("ListByAccount mismatch: len=%d err=%v list=%+v", len(list), err, list)
	}

	// Verify unsupported accessory flag stored in DB is stripped on read.
	if _, err := db.sqlDB.ExecContext(ctx, `UPDATE characters SET appearance = '{"body":"male","skin_color":"warm","hair":"braids","hair_color":"chestnut","beard":false,"outfit":"knight","outfit_color":"emerald","accent_color":"emerald","pauldron":true,"hood":true}' WHERE id = ?`, ch.ID.String()); err != nil {
		t.Fatalf("update appearance: %v", err)
	}
	stripped, found, err := db.Characters().GetByIDAndAccount(ctx, ch.ID, character.AccountID(accID))
	if err != nil || !found {
		t.Fatalf("GetByIDAndAccount stripped: found=%v err=%v", found, err)
	}
	if stripped.Appearance.Hood {
		t.Fatalf("expected unsupported hood stripped on read, got %+v", stripped.Appearance)
	}
}
