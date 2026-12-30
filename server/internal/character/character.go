package character

import (
	"errors"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

const RespecializationCooldownDays = 7

var (
	ErrNotFound                 = errors.New("character: not found")
	ErrNameEmpty                = errors.New("character: name empty")
	ErrNameTaken                = errors.New("character: name is already taken")
	ErrInvalidAccountId         = errors.New("character: invalid account id")
	ErrInvalidCharacterId       = errors.New("character: invalid id")
	ErrInvalidAttributes        = errors.New("character: invalid attributes")
	ErrInvalidDisciplines       = errors.New("character: invalid disciplines")
	ErrRespecializationCooldown = errors.New("character: respecialization is on cooldown")
)

type AccountID uuid.UUID
type CharacterID uuid.UUID

func NewCharacterID() CharacterID {
	return CharacterID(uuid.New())
}

func (aid AccountID) String() string {
	return uuid.UUID(aid).String()
}
func (aid AccountID) IsNil() bool {
	return uuid.UUID(aid) == uuid.Nil
}
func (cid CharacterID) String() string {
	return uuid.UUID(cid).String()
}
func (cid CharacterID) IsNil() bool {
	return uuid.UUID(cid) == uuid.Nil
}

func (aid AccountID) MarshalText() ([]byte, error) { return uuid.UUID(aid).MarshalText() }
func (aid *AccountID) UnmarshalText(b []byte) error {
	return (*uuid.UUID)(aid).UnmarshalText(b)
}
func (cid CharacterID) MarshalText() ([]byte, error) { return uuid.UUID(cid).MarshalText() }
func (cid *CharacterID) UnmarshalText(b []byte) error {
	return (*uuid.UUID)(cid).UnmarshalText(b)
}

func ParseAccountID(idStr string) (AccountID, error) {
	id, err := uuid.Parse(idStr)
	if err != nil {
		return AccountID(uuid.Nil), ErrInvalidAccountId
	}

	return AccountID(id), nil
}
func ParseCharacterID(idStr string) (CharacterID, error) {
	id, err := uuid.Parse(idStr)
	if err != nil {
		return CharacterID(uuid.Nil), ErrInvalidCharacterId
	}

	return CharacterID(id), nil
}

type CharacterAttributes struct {
	Vigor     int32 `json:"vigor"`
	Might     int32 `json:"might"`
	Quickness int32 `json:"quickness"`
	Acuity    int32 `json:"acuity"`
	Resolve   int32 `json:"resolve"`
}

func MaxHealth(vigor int32) int32 {
	return 100 + 5*(vigor-10)
}

func MaxStamina(vigor int32) int32 {
	return 100 + 2*(vigor-10)
}

func StaminaRegenPerSec(vigor int32) float64 {
	return 10 + 0.2*float64(vigor-10)
}

func MaxFocus(resolve int32) int32 {
	return 100 + 4*(resolve-10)
}

func FocusRegenPerSec(resolve int32) float64 {
	return 2.5 + 0.1*float64(resolve-10)
}

func WeaponDamageMultiplier(might int32, scaling float64) float64 {
	return 1 + scaling*0.02*float64(might-10)
}

func ActionSpeedMultiplier(quickness int32) float64 {
	return 1 + 0.01*float64(quickness-10)
}

func CriticalDamageMultiplier(acuity int32) float64 {
	return 1.50 + 0.02*float64(acuity-10)
}

func PotencyMultiplier(acuity int32) float64 {
	return 1 + 0.02*float64(acuity-10)
}

func MentalConditionDurationMultiplier(resolve int32) float64 {
	return 1 - 0.02*float64(resolve-10)
}

// Character holds the persistent, account-owned data for a playable character
// (identity, name, attributes, and respecialization history) independent of any
// live ECS stage. At runtime, stage.Player binds a Character to its ephemeral
// in-world ECS entity.
type Character struct {
	ID      CharacterID `json:"id"`
	OwnerID AccountID   `json:"owner"`

	Name                string                  `json:"name"`
	Attributes          CharacterAttributes     `json:"attributes"`
	Appearance          CharacterAppearance     `json:"appearance"`
	Disciplines         progression.Disciplines `json:"disciplines"`
	WaitPeriod          uint8                   `json:"wait_period"`
	LastRespecializedAt time.Time               `json:"last_respecialized_at"`

	CreatedAt time.Time `json:"created_at"`
}

func (attr *CharacterAttributes) IsValid() bool {
	attrLimitTest := []*int32{
		&attr.Vigor,
		&attr.Might,
		&attr.Quickness,
		&attr.Acuity,
		&attr.Resolve,
	}
	for _, a := range attrLimitTest {
		if *a < 10 || *a > 25 {
			return false
		}
	}

	attrTotalSum := attr.Vigor + attr.Might + attr.Quickness + attr.Acuity + attr.Resolve
	return attrTotalSum == 75
}

func NewCharacter(accountId AccountID, name string, attr CharacterAttributes) (Character, error) {
	return NewCharacterWithAppearance(accountId, name, attr, DefaultAppearance())
}

func NewCharacterWithAppearance(accountId AccountID, name string, attr CharacterAttributes, appearance CharacterAppearance) (Character, error) {
	return NewCharacterWithCatalog(accountId, name, attr, appearance, defaultAppearanceCatalog)
}

func NewCharacterWithCatalog(accountId AccountID, name string, attr CharacterAttributes, appearance CharacterAppearance, cat *AppearanceCatalog) (Character, error) {
	if cat == nil {
		cat = defaultAppearanceCatalog
	}
	if uuid.UUID(accountId) == uuid.Nil {
		return Character{}, ErrInvalidAccountId
	}
	if strings.TrimSpace(name) == "" {
		return Character{}, ErrNameEmpty
	}
	if !attr.IsValid() {
		return Character{}, ErrInvalidAttributes
	}
	if !cat.IsValid(appearance) {
		return Character{}, ErrInvalidAppearance
	}
	createdAt := time.Now()
	return Character{
		ID:                  NewCharacterID(),
		OwnerID:             accountId,
		Name:                name,
		Attributes:          attr,
		Appearance:          appearance,
		Disciplines:         progression.Disciplines{},
		WaitPeriod:          0,
		LastRespecializedAt: createdAt,
		CreatedAt:           createdAt,
	}, nil
}

func (ch *Character) Respecialize(attr CharacterAttributes) error {
	if !attr.IsValid() {
		return ErrInvalidAttributes
	}

	cooldownExpiration := ch.LastRespecializedAt.Add(
		time.Duration(ch.WaitPeriod) * 24 * time.Hour,
	)
	if time.Now().Before(cooldownExpiration) {
		return ErrRespecializationCooldown
	}

	ch.Attributes = attr
	ch.WaitPeriod = RespecializationCooldownDays
	ch.LastRespecializedAt = time.Now()
	return nil
}
