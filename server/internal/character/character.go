package character

import (
	"errors"
	"strings"
	"time"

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
	Vigor     uint8 `json:"vigor"`
	Might     uint8 `json:"might"`
	Quickness uint8 `json:"quickness"`
	Acuity    uint8 `json:"acuity"`
	Resolve   uint8 `json:"resolve"`
}

// Character holds the persistent, account-owned data for a playable character
// (identity, name, attributes, and respecialization history) independent of any
// live ECS stage. At runtime, stage.Player binds a Character to its ephemeral
// in-world ECS entity.
type Character struct {
	ID      CharacterID `json:"id"`
	OwnerID AccountID   `json:"owner"`

	Name                string              `json:"name"`
	Attributes          CharacterAttributes `json:"attributes"`
	WaitPeriod          uint8               `json:"wait_period"`
	LastRespecializedAt time.Time           `json:"last_respecialized_at"`

	CreatedAt time.Time `json:"created_at"`
}

func (attr *CharacterAttributes) IsValid() bool {
	attrLimitTest := []*uint8{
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
	if attrTotalSum != 75 {
		return false
	}

	return true
}

func NewCharacter(accountId AccountID, name string, attr CharacterAttributes) (Character, error) {
	if uuid.UUID(accountId) == uuid.Nil {
		return Character{}, ErrInvalidAccountId
	}
	if strings.TrimSpace(name) == "" {
		return Character{}, ErrNameEmpty
	}
	if !attr.IsValid() {
		return Character{}, ErrInvalidAttributes
	}
	createdAt := time.Now()
	return Character{
		ID:                  NewCharacterID(),
		OwnerID:             accountId,
		Name:                name,
		Attributes:          attr,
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

//TODO: GetCharacter(id) error
//TODO: DeleteCharacter(id) error
