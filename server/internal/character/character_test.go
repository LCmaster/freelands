package character_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestCharacterAttributesIsValid(t *testing.T) {
	tests := []struct {
		name string
		attr character.CharacterAttributes
		want bool
	}{
		// Valid combinations (sum = 75, each attribute in [10, 25])
		{
			name: "valid balanced all 15",
			attr: character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
			want: true,
		},
		{
			name: "valid boundary min and max mix",
			attr: character.CharacterAttributes{Vigor: 25, Might: 15, Quickness: 15, Acuity: 10, Resolve: 10},
			want: true,
		},
		{
			name: "valid asymmetric extremes",
			attr: character.CharacterAttributes{Vigor: 10, Might: 25, Quickness: 10, Acuity: 20, Resolve: 10},
			want: true,
		},
		{
			name: "valid max on resolve",
			attr: character.CharacterAttributes{Vigor: 10, Might: 10, Quickness: 15, Acuity: 15, Resolve: 25},
			want: true,
		},

		// Below minimum (< 10), even when total sum is 75
		{
			name: "invalid vigor below minimum",
			attr: character.CharacterAttributes{Vigor: 9, Might: 16, Quickness: 15, Acuity: 15, Resolve: 20},
			want: false,
		},
		{
			name: "invalid might below minimum",
			attr: character.CharacterAttributes{Vigor: 16, Might: 9, Quickness: 15, Acuity: 15, Resolve: 20},
			want: false,
		},
		{
			name: "invalid quickness below minimum",
			attr: character.CharacterAttributes{Vigor: 16, Might: 15, Quickness: 9, Acuity: 15, Resolve: 20},
			want: false,
		},
		{
			name: "invalid acuity below minimum",
			attr: character.CharacterAttributes{Vigor: 16, Might: 15, Quickness: 15, Acuity: 9, Resolve: 20},
			want: false,
		},
		{
			name: "invalid resolve below minimum",
			attr: character.CharacterAttributes{Vigor: 16, Might: 15, Quickness: 15, Acuity: 20, Resolve: 9},
			want: false,
		},
		{
			name: "invalid zero value attributes",
			attr: character.CharacterAttributes{},
			want: false,
		},
		{
			name: "invalid negative attribute with valid sum",
			attr: character.CharacterAttributes{Vigor: -5, Might: 20, Quickness: 20, Acuity: 20, Resolve: 20},
			want: false,
		},

		// Above maximum (> 25), even when total sum is 75
		{
			name: "invalid vigor above maximum",
			attr: character.CharacterAttributes{Vigor: 26, Might: 14, Quickness: 15, Acuity: 10, Resolve: 10},
			want: false,
		},
		{
			name: "invalid might above maximum",
			attr: character.CharacterAttributes{Vigor: 14, Might: 26, Quickness: 15, Acuity: 10, Resolve: 10},
			want: false,
		},
		{
			name: "invalid quickness above maximum",
			attr: character.CharacterAttributes{Vigor: 14, Might: 15, Quickness: 26, Acuity: 10, Resolve: 10},
			want: false,
		},
		{
			name: "invalid acuity above maximum",
			attr: character.CharacterAttributes{Vigor: 14, Might: 15, Quickness: 10, Acuity: 26, Resolve: 10},
			want: false,
		},
		{
			name: "invalid resolve above maximum",
			attr: character.CharacterAttributes{Vigor: 14, Might: 15, Quickness: 10, Acuity: 10, Resolve: 26},
			want: false,
		},

		// Invalid total sum (!= 75), even when every attribute is in [10, 25]
		{
			name: "invalid total sum 74",
			attr: character.CharacterAttributes{Vigor: 14, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
			want: false,
		},
		{
			name: "invalid total sum 76",
			attr: character.CharacterAttributes{Vigor: 16, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
			want: false,
		},
		{
			name: "invalid all at minimum sum 50",
			attr: character.CharacterAttributes{Vigor: 10, Might: 10, Quickness: 10, Acuity: 10, Resolve: 10},
			want: false,
		},
		{
			name: "invalid all at maximum sum 125",
			attr: character.CharacterAttributes{Vigor: 25, Might: 25, Quickness: 25, Acuity: 25, Resolve: 25},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			attr := tc.attr
			if got := attr.IsValid(); got != tc.want {
				t.Fatalf("CharacterAttributes(%+v).IsValid() = %v, want %v", tc.attr, got, tc.want)
			}
		})
	}
}

func TestCharacterAttributeValidationInConstructorsAndRespecialize(t *testing.T) {
	accountID := character.AccountID(uuid.New())
	validAttr := character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15}
	newValidAttr := character.CharacterAttributes{Vigor: 20, Might: 15, Quickness: 15, Acuity: 15, Resolve: 10}

	invalidAttrs := []struct {
		name string
		attr character.CharacterAttributes
	}{
		{
			name: "sum 74",
			attr: character.CharacterAttributes{Vigor: 14, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
		},
		{
			name: "value above 25",
			attr: character.CharacterAttributes{Vigor: 26, Might: 14, Quickness: 15, Acuity: 10, Resolve: 10},
		},
	}

	for _, tc := range invalidAttrs {
		t.Run("NewCharacter rejects "+tc.name, func(t *testing.T) {
			if _, err := character.NewCharacter(accountID, "Aldric", tc.attr); !errors.Is(err, character.ErrInvalidAttributes) {
				t.Fatalf("NewCharacter(%+v) error = %v, want ErrInvalidAttributes", tc.attr, err)
			}
		})
	}

	ch, err := character.NewCharacter(accountID, "Aldric", validAttr)
	if err != nil {
		t.Fatalf("NewCharacter(%+v) unexpected error: %v", validAttr, err)
	}
	if ch.Attributes != validAttr {
		t.Fatalf("NewCharacter attributes = %+v, want %+v", ch.Attributes, validAttr)
	}
	initialLastRespecializedAt := ch.LastRespecializedAt

	for _, tc := range invalidAttrs {
		t.Run("Respecialize rejects "+tc.name, func(t *testing.T) {
			if err := ch.Respecialize(tc.attr); !errors.Is(err, character.ErrInvalidAttributes) {
				t.Fatalf("Respecialize(%+v) error = %v, want ErrInvalidAttributes", tc.attr, err)
			}
			if ch.Attributes != validAttr {
				t.Fatalf("Respecialize mutated attributes on error: got %+v, want %+v", ch.Attributes, validAttr)
			}
			if ch.WaitPeriod != 0 {
				t.Fatalf("Respecialize mutated WaitPeriod on error: got %d, want 0", ch.WaitPeriod)
			}
			if !ch.LastRespecializedAt.Equal(initialLastRespecializedAt) {
				t.Fatalf("Respecialize mutated LastRespecializedAt on error: got %v, want %v", ch.LastRespecializedAt, initialLastRespecializedAt)
			}
		})
	}

	if err := ch.Respecialize(newValidAttr); err != nil {
		t.Fatalf("Respecialize(%+v) unexpected error: %v", newValidAttr, err)
	}
	if ch.Attributes != newValidAttr {
		t.Fatalf("Respecialize attributes = %+v, want %+v", ch.Attributes, newValidAttr)
	}
}

func TestCharacterRespecializeCooldownAndStateTransitions(t *testing.T) {
	accountID := character.AccountID(uuid.New())
	initialAttr := character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15}
	firstRespec := character.CharacterAttributes{Vigor: 20, Might: 15, Quickness: 15, Acuity: 15, Resolve: 10}
	secondRespec := character.CharacterAttributes{Vigor: 10, Might: 20, Quickness: 15, Acuity: 15, Resolve: 15}

	ch, err := character.NewCharacter(accountID, "Aldric", initialAttr)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if ch.WaitPeriod != 0 {
		t.Fatalf("initial WaitPeriod = %d, want 0", ch.WaitPeriod)
	}

	beforeFirstRespec := time.Now()
	if err := ch.Respecialize(firstRespec); err != nil {
		t.Fatalf("first Respecialize failed: %v", err)
	}
	if ch.Attributes != firstRespec {
		t.Fatalf("after first Respecialize attributes = %+v, want %+v", ch.Attributes, firstRespec)
	}
	if ch.WaitPeriod != character.RespecializationCooldownDays {
		t.Fatalf("after first Respecialize WaitPeriod = %d, want %d", ch.WaitPeriod, character.RespecializationCooldownDays)
	}
	if ch.LastRespecializedAt.Before(beforeFirstRespec) {
		t.Fatalf("LastRespecializedAt = %v, want >= %v", ch.LastRespecializedAt, beforeFirstRespec)
	}
	firstRespecAt := ch.LastRespecializedAt

	// Immediate second attempt should fail due to cooldown and preserve state.
	if err := ch.Respecialize(secondRespec); !errors.Is(err, character.ErrRespecializationCooldown) {
		t.Fatalf("immediate second Respecialize error = %v, want ErrRespecializationCooldown", err)
	}
	if ch.Attributes != firstRespec {
		t.Fatalf("cooldown rejection mutated attributes: got %+v, want %+v", ch.Attributes, firstRespec)
	}
	if ch.WaitPeriod != character.RespecializationCooldownDays {
		t.Fatalf("cooldown rejection mutated WaitPeriod: got %d, want %d", ch.WaitPeriod, character.RespecializationCooldownDays)
	}
	if !ch.LastRespecializedAt.Equal(firstRespecAt) {
		t.Fatalf("cooldown rejection mutated LastRespecializedAt: got %v, want %v", ch.LastRespecializedAt, firstRespecAt)
	}

	// Still on cooldown shortly before expiry.
	stillActiveAt := time.Now().Add(-time.Duration(ch.WaitPeriod)*24*time.Hour + time.Minute)
	ch.LastRespecializedAt = stillActiveAt
	if err := ch.Respecialize(secondRespec); !errors.Is(err, character.ErrRespecializationCooldown) {
		t.Fatalf("pre-expiry Respecialize error = %v, want ErrRespecializationCooldown", err)
	}
	if ch.Attributes != firstRespec {
		t.Fatalf("pre-expiry rejection mutated attributes: got %+v, want %+v", ch.Attributes, firstRespec)
	}
	if ch.WaitPeriod != character.RespecializationCooldownDays {
		t.Fatalf("pre-expiry rejection mutated WaitPeriod: got %d, want %d", ch.WaitPeriod, character.RespecializationCooldownDays)
	}
	if !ch.LastRespecializedAt.Equal(stillActiveAt) {
		t.Fatalf("pre-expiry rejection mutated LastRespecializedAt: got %v, want %v", ch.LastRespecializedAt, stillActiveAt)
	}

	// After cooldown expires, respecialization succeeds and updates state.
	expiredAt := time.Now().Add(-time.Duration(ch.WaitPeriod)*24*time.Hour - time.Second)
	ch.LastRespecializedAt = expiredAt
	if err := ch.Respecialize(secondRespec); err != nil {
		t.Fatalf("post-expiry Respecialize failed: %v", err)
	}
	if ch.Attributes != secondRespec {
		t.Fatalf("after post-expiry Respecialize attributes = %+v, want %+v", ch.Attributes, secondRespec)
	}
	if ch.WaitPeriod != character.RespecializationCooldownDays {
		t.Fatalf("after post-expiry Respecialize WaitPeriod = %d, want %d", ch.WaitPeriod, character.RespecializationCooldownDays)
	}
	if !ch.LastRespecializedAt.After(expiredAt) {
		t.Fatalf("post-expiry LastRespecializedAt = %v, want after %v", ch.LastRespecializedAt, expiredAt)
	}
}

func assertFloatClose(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
}

func TestDerivedResourceFormulas(t *testing.T) {
	vigorCases := []struct {
		vigor           int32
		wantHealth      int32
		wantStamina     int32
		wantStaminaRate float64
	}{
		{vigor: 10, wantHealth: 100, wantStamina: 100, wantStaminaRate: 10.0},
		{vigor: 15, wantHealth: 125, wantStamina: 110, wantStaminaRate: 11.0},
		{vigor: 20, wantHealth: 150, wantStamina: 120, wantStaminaRate: 12.0},
		{vigor: 25, wantHealth: 175, wantStamina: 130, wantStaminaRate: 13.0},
	}

	for _, tc := range vigorCases {
		t.Run(fmt.Sprintf("vigor_%d", tc.vigor), func(t *testing.T) {
			if got := character.MaxHealth(tc.vigor); got != tc.wantHealth {
				t.Fatalf("MaxHealth(%d) = %d, want %d", tc.vigor, got, tc.wantHealth)
			}
			if got := character.MaxStamina(tc.vigor); got != tc.wantStamina {
				t.Fatalf("MaxStamina(%d) = %d, want %d", tc.vigor, got, tc.wantStamina)
			}
			assertFloatClose(t, fmt.Sprintf("StaminaRegenPerSec(%d)", tc.vigor), character.StaminaRegenPerSec(tc.vigor), tc.wantStaminaRate)
		})
	}

	resolveCases := []struct {
		resolve       int32
		wantFocus     int32
		wantFocusRate float64
	}{
		{resolve: 10, wantFocus: 100, wantFocusRate: 2.5},
		{resolve: 15, wantFocus: 120, wantFocusRate: 3.0},
		{resolve: 20, wantFocus: 140, wantFocusRate: 3.5},
		{resolve: 25, wantFocus: 160, wantFocusRate: 4.0},
	}

	for _, tc := range resolveCases {
		t.Run(fmt.Sprintf("resolve_%d", tc.resolve), func(t *testing.T) {
			if got := character.MaxFocus(tc.resolve); got != tc.wantFocus {
				t.Fatalf("MaxFocus(%d) = %d, want %d", tc.resolve, got, tc.wantFocus)
			}
			assertFloatClose(t, fmt.Sprintf("FocusRegenPerSec(%d)", tc.resolve), character.FocusRegenPerSec(tc.resolve), tc.wantFocusRate)
		})
	}
}

func TestDerivedCombatAndConditionMultipliers(t *testing.T) {
	weaponCases := []struct {
		category string
		scaling  float64
		might    int32
		want     float64
	}{
		{category: "none", scaling: 0.0, might: 10, want: 1.00},
		{category: "none", scaling: 0.0, might: 15, want: 1.00},
		{category: "none", scaling: 0.0, might: 25, want: 1.00},
		{category: "light", scaling: 0.5, might: 10, want: 1.00},
		{category: "light", scaling: 0.5, might: 15, want: 1.05},
		{category: "light", scaling: 0.5, might: 25, want: 1.15},
		{category: "standard", scaling: 1.0, might: 10, want: 1.00},
		{category: "standard", scaling: 1.0, might: 15, want: 1.10},
		{category: "standard", scaling: 1.0, might: 25, want: 1.30},
		{category: "heavy", scaling: 1.5, might: 10, want: 1.00},
		{category: "heavy", scaling: 1.5, might: 15, want: 1.15},
		{category: "heavy", scaling: 1.5, might: 25, want: 1.45},
	}

	for _, tc := range weaponCases {
		t.Run(fmt.Sprintf("weapon_%s_might_%d", tc.category, tc.might), func(t *testing.T) {
			assertFloatClose(
				t,
				fmt.Sprintf("WeaponDamageMultiplier(%d, %v)", tc.might, tc.scaling),
				character.WeaponDamageMultiplier(tc.might, tc.scaling),
				tc.want,
			)
		})
	}

	quicknessCases := []struct {
		quickness int32
		want      float64
	}{
		{quickness: 10, want: 1.00},
		{quickness: 15, want: 1.05},
		{quickness: 25, want: 1.15},
	}

	for _, tc := range quicknessCases {
		t.Run(fmt.Sprintf("action_speed_quickness_%d", tc.quickness), func(t *testing.T) {
			assertFloatClose(
				t,
				fmt.Sprintf("ActionSpeedMultiplier(%d)", tc.quickness),
				character.ActionSpeedMultiplier(tc.quickness),
				tc.want,
			)
		})
	}

	acuityCases := []struct {
		acuity      int32
		wantCrit    float64
		wantPotency float64
	}{
		{acuity: 10, wantCrit: 1.50, wantPotency: 1.00},
		{acuity: 15, wantCrit: 1.60, wantPotency: 1.10},
		{acuity: 25, wantCrit: 1.80, wantPotency: 1.30},
	}

	for _, tc := range acuityCases {
		t.Run(fmt.Sprintf("acuity_%d", tc.acuity), func(t *testing.T) {
			assertFloatClose(
				t,
				fmt.Sprintf("CriticalDamageMultiplier(%d)", tc.acuity),
				character.CriticalDamageMultiplier(tc.acuity),
				tc.wantCrit,
			)
			assertFloatClose(
				t,
				fmt.Sprintf("PotencyMultiplier(%d)", tc.acuity),
				character.PotencyMultiplier(tc.acuity),
				tc.wantPotency,
			)
		})
	}

	resolveCases := []struct {
		resolve int32
		want    float64
	}{
		{resolve: 10, want: 1.00},
		{resolve: 15, want: 0.90},
		{resolve: 25, want: 0.70},
	}

	for _, tc := range resolveCases {
		t.Run(fmt.Sprintf("mental_duration_resolve_%d", tc.resolve), func(t *testing.T) {
			assertFloatClose(
				t,
				fmt.Sprintf("MentalConditionDurationMultiplier(%d)", tc.resolve),
				character.MentalConditionDurationMultiplier(tc.resolve),
				tc.want,
			)
		})
	}
}

func TestNewCharacterInitializesZeroDisciplines(t *testing.T) {
	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Aldric",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	if ch.Disciplines != (progression.Disciplines{}) {
		t.Fatalf("expected zero disciplines on new character, got %+v", ch.Disciplines)
	}
	if !ch.Disciplines.IsValid() {
		t.Fatal("expected initialized disciplines to be valid")
	}
}

func TestServiceAndMemoryStoreUpdateDisciplines(t *testing.T) {
	ctx := context.Background()
	store := character.NewMemoryCharacterStore()
	svc := character.New(store)
	accID := character.AccountID(uuid.New())

	ch, err := svc.Create(ctx, accID, "Kael", character.CharacterAttributes{
		Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	want := progression.Disciplines{
		HeavyArms:    120,
		Blades:       400,
		Stealth:      50,
		Marksmanship: 310,
		Wildcraft:    700,
		Artifice:     800,
		Arcana:       999,
		Restoration:  10,
		Unarmed:      250,
	}
	if err := svc.UpdateDisciplines(ctx, ch.ID, want); err != nil {
		t.Fatalf("UpdateDisciplines failed: %v", err)
	}

	got, err := svc.GetByIDAndAccount(ctx, ch.ID, accID)
	if err != nil {
		t.Fatalf("GetByIDAndAccount failed: %v", err)
	}
	if got.Disciplines != want {
		t.Fatalf("Disciplines = %+v, want %+v", got.Disciplines, want)
	}

	if err := svc.UpdateDisciplines(ctx, character.CharacterID(uuid.Nil), want); !errors.Is(err, character.ErrInvalidCharacterId) {
		t.Fatalf("expected ErrInvalidCharacterId, got %v", err)
	}

	invalid := want
	invalid.Blades = 1000
	if err := svc.UpdateDisciplines(ctx, ch.ID, invalid); !errors.Is(err, character.ErrInvalidDisciplines) {
		t.Fatalf("expected ErrInvalidDisciplines, got %v", err)
	}
	if err := store.Create(ctx, character.Character{
		ID:          character.NewCharacterID(),
		OwnerID:     accID,
		Name:        "BadDisc",
		Attributes:  ch.Attributes,
		Disciplines: invalid,
	}); !errors.Is(err, character.ErrInvalidDisciplines) {
		t.Fatalf("expected ErrInvalidDisciplines from Create, got %v", err)
	}

	if err := svc.UpdateDisciplines(ctx, character.NewCharacterID(), want); !errors.Is(err, character.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestAppearanceValidationSlotCapAndDelete(t *testing.T) {
	ctx := context.Background()
	store := character.NewMemoryCharacterStore()
	svc := character.New(store)
	accID := character.AccountID(uuid.New())
	attr := character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15}

	custom := character.CharacterAppearance{
		Body:        "female",
		SkinColor:   "olive",
		Hair:        "buns",
		HairColor:   "copper_red",
		Beard:       false,
		Outfit:      "ranger",
		OutfitColor: "forest",
		AccentColor: "ochre",
		Pauldron:    true,
		Hood:        false,
	}
	if !custom.IsValid() {
		t.Fatalf("expected custom appearance valid: %+v", custom)
	}

	bad := custom
	bad.Body = "orc"
	if bad.IsValid() {
		t.Fatalf("expected invalid body rejected")
	}
	if _, err := svc.CreateWithAppearance(ctx, accID, "Bad", attr, bad); !errors.Is(err, character.ErrInvalidAppearance) {
		t.Fatalf("expected ErrInvalidAppearance, got %v", err)
	}
	if bad.Normalize().Body != character.DefaultAppearance().Body {
		t.Fatalf("expected Normalize to fall back to default body")
	}

	c1, err := svc.CreateWithAppearance(ctx, accID, "Lyra", attr, custom)
	if err != nil {
		t.Fatalf("CreateWithAppearance c1: %v", err)
	}
	if c1.Appearance != custom {
		t.Fatalf("expected saved appearance %+v, got %+v", custom, c1.Appearance)
	}
	if _, err := svc.Create(ctx, accID, "Two", attr); err != nil {
		t.Fatalf("Create c2: %v", err)
	}
	if _, err := svc.Create(ctx, accID, "Three", attr); err != nil {
		t.Fatalf("Create c3: %v", err)
	}
	if _, err := svc.Create(ctx, accID, "Four", attr); !errors.Is(err, character.ErrTooManyCharacters) {
		t.Fatalf("expected ErrTooManyCharacters, got %v", err)
	}

	if err := svc.DeleteByIDAndAccount(ctx, c1.ID, accID); err != nil {
		t.Fatalf("DeleteByIDAndAccount: %v", err)
	}
	if err := svc.DeleteByIDAndAccount(ctx, c1.ID, accID); !errors.Is(err, character.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing character, got %v", err)
	}
}

func TestMemoryStoreConcurrentSlotCap(t *testing.T) {
	ctx := context.Background()
	store := character.NewMemoryCharacterStore()
	svc := character.New(store)
	accID := character.AccountID(uuid.New())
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
			_, err := svc.Create(ctx, accID, fmt.Sprintf("Hero%d", idx), attr)
			errs <- err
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

func TestAppearanceAccessoryRulesAndCustomCatalogEndToEnd(t *testing.T) {
	ctx := context.Background()
	attr := character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15}
	accID := character.AccountID(uuid.New())

	// Peasant outfit has supports_pauldron=false, supports_hood=false in default catalog.
	peasantWithPauldron := character.CharacterAppearance{
		Body:        "male",
		SkinColor:   "warm",
		Hair:        "simple_parted",
		HairColor:   "chestnut",
		Outfit:      "peasant",
		OutfitColor: "cobalt",
		AccentColor: "umber",
		Pauldron:    true,
		Hood:        false,
	}
	if peasantWithPauldron.IsValid() {
		t.Fatal("expected peasant with pauldron=true to be rejected by IsValid")
	}
	if peasantWithPauldron.Normalize().Pauldron {
		t.Fatal("expected Normalize to strip unsupported pauldron from peasant outfit")
	}
	peasantWithHood := peasantWithPauldron
	peasantWithHood.Pauldron = false
	peasantWithHood.Hood = true
	if peasantWithHood.IsValid() {
		t.Fatal("expected peasant with hood=true to be rejected by IsValid")
	}
	if peasantWithHood.Normalize().Hood {
		t.Fatal("expected Normalize to strip unsupported hood from peasant outfit")
	}

	// Custom catalog extending outfits, hairs, and outfit_colors beyond hardcoded defaults.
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

	store := character.NewMemoryCharacterStoreWithCatalog(customCat)
	svc := character.NewWithAppearanceCatalog(store, customCat)
	ch, err := svc.CreateWithAppearance(ctx, accID, "SirRowan", attr, customCat.Default)
	if err != nil {
		t.Fatalf("CreateWithAppearance with custom catalog: %v", err)
	}
	if ch.Appearance.Outfit != "knight" || ch.Appearance.Hair != "braids" || ch.Appearance.OutfitColor != "emerald" {
		t.Fatalf("unexpected custom appearance: %+v", ch.Appearance)
	}
	hoodedKnight := customCat.Default
	hoodedKnight.Hood = true
	if _, err := svc.CreateWithAppearance(ctx, accID, "BadKnight", attr, hoodedKnight); !errors.Is(err, character.ErrInvalidAppearance) {
		t.Fatalf("expected ErrInvalidAppearance for knight with hood=true, got %v", err)
	}
}
