package events

import "github.com/google/uuid"

type ItemPickupRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type InventoryEquipRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	Slot          int
}

type InventoryUnequipRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	Slot          string
}

type InventoryUseRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	Slot          int
}

type InventoryDropRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	Slot          int
	Quantity      int32
}

type ContainerOpenRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type ContainerTakeRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
	Slot          int
	Quantity      int32
}

type ItemSummaryView struct {
	DefinitionID     string
	InstanceID       string
	Name             string
	Category         string
	Type             string
	Slot             string
	Weight           int32
	MaxStack         int32
	Value            int64
	Quantity         int32
	Description      string
	BaseDamage       float64
	MightScaling     float64
	AttackIntervalMs int64
	Range            float64
	Mitigation       int32
	RestoreHealth    int32
	RestoreStamina   int32
	CooldownMs       int64
}

type InventorySlotView struct {
	Slot int
	Item ItemSummaryView
}

type PlayerInventoryUpdated struct {
	SessionID uuid.UUID
	StageID   uuid.UUID
	EntityID  uuid.UUID
	Capacity  int
	Slots     []InventorySlotView
	Equipment map[string]ItemSummaryView
}

type ContainerAction uint8

const (
	ContainerActionOpen ContainerAction = iota + 1
	ContainerActionTake
)

func (a ContainerAction) String() string {
	switch a {
	case ContainerActionOpen:
		return "container.open"
	case ContainerActionTake:
		return "container.take"
	default:
		return "unknown"
	}
}

type ContainerResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	Action        ContainerAction
	TargetID      uuid.UUID
	Name          string
	Items         []InventorySlotView
}

type InventoryUseResolved struct {
	SessionID       uuid.UUID
	CorrelationID   string
	Slot            int
	ItemID          string
	HealthRestored  int32
	StaminaRestored int32
	CooldownMs      int64
}

type InventoryDropResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	Slot          int
	ItemID        string
	Quantity      int32
	BagID         uuid.UUID
}
