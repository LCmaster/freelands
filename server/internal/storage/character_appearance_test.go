package storage

import (
	"context"
	"errors"
	"path/filepath"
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
