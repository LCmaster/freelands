package character

import (
	"context"
	"errors"

	"github.com/LCmaster/freelands/server/internal/progression"
)

type ItemContainer string

const (
	ContainerInventory ItemContainer = "inventory"
	ContainerEquipment ItemContainer = "equipment"
)

var ErrDuplicateItemInstance = errors.New("character: duplicate item instance id")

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
	UpdateDisciplines(ctx context.Context, id CharacterID, disciplines progression.Disciplines) error
	DeleteByIDAndAccount(ctx context.Context, id CharacterID, accountID AccountID) error
}

type ItemStore interface {
	LoadCharacterItems(ctx context.Context, characterID CharacterID) ([]ItemRecord, error)
	SaveCharacterState(ctx context.Context, characterID CharacterID, records []ItemRecord) error
}

type ProgressionRecord struct {
	DiscoveredNodes      []progression.NodeID
	DiscoveredTechniques []progression.TechniqueID
	Loadout              []progression.TechniqueID
}

type ProgressionStore interface {
	LoadCharacterProgression(ctx context.Context, characterID CharacterID) (ProgressionRecord, error)
	AddDiscoveredNode(ctx context.Context, characterID CharacterID, nodeID progression.NodeID) error
	AddDiscoveredTechnique(ctx context.Context, characterID CharacterID, techniqueID progression.TechniqueID) error
	SaveLoadout(ctx context.Context, characterID CharacterID, loadout []progression.TechniqueID) error
}
