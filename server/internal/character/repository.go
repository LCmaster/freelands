package character

import (
	"context"
	"errors"
	"time"

	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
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
	DiscoveredTechniques []progression.TechniqueID
	Loadout              []progression.TechniqueID
}

type ProgressionStore interface {
	LoadCharacterProgression(ctx context.Context, characterID CharacterID) (ProgressionRecord, error)
	AddDiscoveredTechnique(ctx context.Context, characterID CharacterID, techniqueID progression.TechniqueID) error
	SaveLoadout(ctx context.Context, characterID CharacterID, loadout []progression.TechniqueID) error
}

type QuestRecord struct {
	QuestID       quest.QuestID
	Status        quest.Status
	Objectives    map[quest.ObjectiveID]int32
	RewardGranted bool
	AcceptedAt    time.Time
	UpdatedAt     time.Time
	CompletedAt   *time.Time
	AbandonedAt   *time.Time
}

func (r QuestRecord) Clone() QuestRecord {
	objs := make(map[quest.ObjectiveID]int32, len(r.Objectives))
	for k, v := range r.Objectives {
		objs[k] = v
	}
	var completedAt *time.Time
	if r.CompletedAt != nil {
		t := *r.CompletedAt
		completedAt = &t
	}
	var abandonedAt *time.Time
	if r.AbandonedAt != nil {
		t := *r.AbandonedAt
		abandonedAt = &t
	}
	return QuestRecord{
		QuestID:       r.QuestID,
		Status:        r.Status,
		Objectives:    objs,
		RewardGranted: r.RewardGranted,
		AcceptedAt:    r.AcceptedAt,
		UpdatedAt:     r.UpdatedAt,
		CompletedAt:   completedAt,
		AbandonedAt:   abandonedAt,
	}
}

type QuestStore interface {
	LoadCharacterQuests(ctx context.Context, characterID CharacterID) ([]QuestRecord, error)
	SaveCharacterQuest(ctx context.Context, characterID CharacterID, record QuestRecord) error
	CompleteQuestTurnIn(ctx context.Context, characterID CharacterID, record QuestRecord, itemRecords []ItemRecord) error
}
