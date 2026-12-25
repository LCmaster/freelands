package quest

import (
	"errors"
	"fmt"
	"strings"

	"github.com/LCmaster/freelands/server/internal/item"
)

type QuestID string
type ObjectiveID string
type ObjectiveType string
type Status string

const (
	ObjectiveKill     ObjectiveType = "kill"
	ObjectiveCollect  ObjectiveType = "collect"
	ObjectiveDeliver  ObjectiveType = "deliver"
	ObjectiveInteract ObjectiveType = "interact"
)

const (
	StatusActive    Status = "active"
	StatusCompleted Status = "completed"
	StatusAbandoned Status = "abandoned"
)

var (
	ErrInvalidQuest               = errors.New("quest: invalid definition")
	ErrQuestNotFound              = errors.New("quest: not found")
	ErrQuestAlreadyActive         = errors.New("quest: already active")
	ErrQuestAlreadyCompleted      = errors.New("quest: already completed")
	ErrQuestNotActive             = errors.New("quest: not active")
	ErrObjectivesIncomplete       = errors.New("quest: objectives incomplete")
	ErrRewardAlreadyGranted       = errors.New("quest: reward already granted")
	ErrInsufficientDeliveryItems  = errors.New("quest: insufficient delivery items")
	ErrInsufficientInventorySpace = errors.New("quest: insufficient inventory space for rewards")
	ErrTurnInTargetRequired       = errors.New("quest: must be turned in to the designated target")
)

func IsValidStatus(s Status) bool {
	switch s {
	case StatusActive, StatusCompleted, StatusAbandoned:
		return true
	default:
		return false
	}
}

type ObjectiveDef struct {
	ID                ObjectiveID           `json:"id"`
	Type              ObjectiveType         `json:"type"`
	Description       string                `json:"description,omitempty"`
	TargetArchetypeID string                `json:"target_archetype_id,omitempty"`
	ItemDefID         item.ItemDefinitionID `json:"item_def_id,omitempty"`
	TargetID          string                `json:"target_id,omitempty"`
	RequiredCount     int32                 `json:"required_count"`
}

type ItemReward struct {
	ItemDefID item.ItemDefinitionID `json:"item_def_id"`
	Quantity  int32                 `json:"quantity"`
}

type Definition struct {
	ID             QuestID        `json:"id"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Repeatable     bool           `json:"repeatable"`
	TurnInTargetID string         `json:"turn_in_target_id,omitempty"`
	Objectives     []ObjectiveDef `json:"objectives"`
	Rewards        []ItemReward   `json:"rewards"`
}

func (d Definition) Validate(items *item.Catalog, archetypeExists func(string) bool) error {
	if strings.TrimSpace(string(d.ID)) == "" {
		return fmt.Errorf("%w: quest id cannot be empty", ErrInvalidQuest)
	}
	if strings.TrimSpace(d.Title) == "" {
		return fmt.Errorf("%w: quest %q title cannot be empty", ErrInvalidQuest, d.ID)
	}
	if strings.TrimSpace(d.Description) == "" {
		return fmt.Errorf("%w: quest %q description cannot be empty", ErrInvalidQuest, d.ID)
	}
	if len(d.Objectives) == 0 {
		return fmt.Errorf("%w: quest %q must define at least one objective", ErrInvalidQuest, d.ID)
	}
	if d.TurnInTargetID != "" {
		if strings.TrimSpace(d.TurnInTargetID) == "" {
			return fmt.Errorf("%w: quest %q turn_in_target_id cannot be blank", ErrInvalidQuest, d.ID)
		}
		if archetypeExists != nil && !archetypeExists(d.TurnInTargetID) {
			return fmt.Errorf("%w: quest %q references unknown turn_in_target_id %q", ErrInvalidQuest, d.ID, d.TurnInTargetID)
		}
	}

	seenObj := make(map[ObjectiveID]struct{}, len(d.Objectives))
	for i, obj := range d.Objectives {
		if strings.TrimSpace(string(obj.ID)) == "" {
			return fmt.Errorf("%w: quest %q objectives[%d] id cannot be empty", ErrInvalidQuest, d.ID, i)
		}
		if _, dup := seenObj[obj.ID]; dup {
			return fmt.Errorf("%w: quest %q has duplicate objective id %q", ErrInvalidQuest, d.ID, obj.ID)
		}
		seenObj[obj.ID] = struct{}{}

		if obj.RequiredCount <= 0 {
			return fmt.Errorf("%w: quest %q objective %q required_count must be > 0", ErrInvalidQuest, d.ID, obj.ID)
		}

		switch obj.Type {
		case ObjectiveKill:
			if strings.TrimSpace(obj.TargetArchetypeID) == "" {
				return fmt.Errorf("%w: quest %q objective %q kill requires target_archetype_id", ErrInvalidQuest, d.ID, obj.ID)
			}
			if obj.ItemDefID != "" || obj.TargetID != "" {
				return fmt.Errorf("%w: quest %q objective %q kill must not specify item_def_id or target_id", ErrInvalidQuest, d.ID, obj.ID)
			}
			if archetypeExists != nil && !archetypeExists(obj.TargetArchetypeID) {
				return fmt.Errorf("%w: quest %q objective %q references unknown archetype %q", ErrInvalidQuest, d.ID, obj.ID, obj.TargetArchetypeID)
			}
		case ObjectiveCollect, ObjectiveDeliver:
			if strings.TrimSpace(string(obj.ItemDefID)) == "" {
				return fmt.Errorf("%w: quest %q objective %q %s requires item_def_id", ErrInvalidQuest, d.ID, obj.ID, obj.Type)
			}
			if obj.TargetArchetypeID != "" || obj.TargetID != "" {
				return fmt.Errorf("%w: quest %q objective %q %s must not specify target_archetype_id or target_id", ErrInvalidQuest, d.ID, obj.ID, obj.Type)
			}
			if items == nil {
				return fmt.Errorf("%w: quest %q objective %q references item %q without item catalog", ErrInvalidQuest, d.ID, obj.ID, obj.ItemDefID)
			}
			if _, ok := items.Get(obj.ItemDefID); !ok {
				return fmt.Errorf("%w: quest %q objective %q references unknown item %q", ErrInvalidQuest, d.ID, obj.ID, obj.ItemDefID)
			}
		case ObjectiveInteract:
			if strings.TrimSpace(obj.TargetID) == "" {
				return fmt.Errorf("%w: quest %q objective %q interact requires target_id", ErrInvalidQuest, d.ID, obj.ID)
			}
			if obj.TargetArchetypeID != "" || obj.ItemDefID != "" {
				return fmt.Errorf("%w: quest %q objective %q interact must not specify target_archetype_id or item_def_id", ErrInvalidQuest, d.ID, obj.ID)
			}
			if archetypeExists != nil && !archetypeExists(obj.TargetID) {
				return fmt.Errorf("%w: quest %q objective %q references unknown target_id %q", ErrInvalidQuest, d.ID, obj.ID, obj.TargetID)
			}
		default:
			return fmt.Errorf("%w: quest %q objective %q has unknown type %q", ErrInvalidQuest, d.ID, obj.ID, obj.Type)
		}
	}

	for i, reward := range d.Rewards {
		if strings.TrimSpace(string(reward.ItemDefID)) == "" {
			return fmt.Errorf("%w: quest %q rewards[%d] item_def_id cannot be empty", ErrInvalidQuest, d.ID, i)
		}
		if reward.Quantity <= 0 {
			return fmt.Errorf("%w: quest %q rewards[%d] quantity must be > 0", ErrInvalidQuest, d.ID, i)
		}
		if items == nil {
			return fmt.Errorf("%w: quest %q rewards[%d] references item %q without item catalog", ErrInvalidQuest, d.ID, i, reward.ItemDefID)
		}
		if _, ok := items.Get(reward.ItemDefID); !ok {
			return fmt.Errorf("%w: quest %q rewards[%d] references unknown item %q", ErrInvalidQuest, d.ID, i, reward.ItemDefID)
		}
	}

	return nil
}
