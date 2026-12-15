package character_test

import (
	"errors"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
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
