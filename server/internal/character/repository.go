package character

import (
	"context"
	"errors"
)

type ItemContainer string

const (
	ContainerInventory ItemContainer = "inventory"
	ContainerEquipment ItemContainer = "equipment"
)

var (
	ErrDuplicateItemInstance = errors.New("character: duplicate item instance id")
	ErrNegativeGold          = errors.New("character: gold cannot be negative")
)

type ItemRecord struct {
	Container    ItemContainer
	Slot         string
	DefinitionID string
	InstanceID   string
	Quantity     int32
}

type CharacterRepository interface {
	Create(ctx context.Context, character Character) error
	GetByIDAndAccount(ctx context.Context, id CharacterID, accountID AccountID) (Character, bool, error)
	ListByAccount(ctx context.Context, accountID AccountID) ([]Character, error)
	DeleteByIDAndAccount(ctx context.Context, id CharacterID, accountID AccountID) error
}

type ItemStore interface {
	LoadCharacterItems(ctx context.Context, characterID CharacterID) ([]ItemRecord, int64, error)
	SaveCharacterState(ctx context.Context, characterID CharacterID, records []ItemRecord, gold int64) error
}
