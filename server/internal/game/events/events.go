package events

import (
	"github.com/google/uuid"
)

type Vec3 struct {
	X float64
	Y float64
	Z float64
}

type Quat struct {
	X float64
	Y float64
	Z float64
	W float64
}

type InteractableView struct {
	Action InteractionAction
	Label  string
	Range  float64
}

type DoorView struct {
	IsOpen bool
}

type HealthView struct {
	Current int32 `json:"current"`
	Maximum int32 `json:"maximum"`
}

type ResourceView struct {
	Current int32 `json:"current"`
	Maximum int32 `json:"maximum"`
}

type EntityView struct {
	ID           uuid.UUID
	Kind         string
	ArchetypeID  string
	ItemID       string
	Quantity     int32
	Position     Vec3
	Rotation     Quat
	Interactable *InteractableView
	Door         *DoorView
	Name         string      `json:"name,omitempty"`
	Health       *HealthView `json:"health,omitempty"`
}

type RejectionCode uint8

const (
	RejectionInvalidStageState RejectionCode = iota + 1
	RejectionStageNotFound
	RejectionEntityNotFound
	RejectionCannotMove
	RejectionNotInteractable
	RejectionOutOfRange
	RejectionInternal
	RejectionRateLimited
	RejectionServerBusy
)

type InteractionAction uint8

const (
	InteractionDoorOpen InteractionAction = iota + 1
	InteractionDoorClose
	InteractionNPCTalk
	InteractionTargetAttack
	InteractionItemPickup
	InteractionContainerOpen
	InteractionMerchantOpen
	InteractionContemplationOpen
)

func (a InteractionAction) String() string {
	switch a {
	case InteractionDoorOpen:
		return "door.open"
	case InteractionDoorClose:
		return "door.close"
	case InteractionNPCTalk:
		return "npc.talk"
	case InteractionTargetAttack:
		return "target.attack"
	case InteractionItemPickup:
		return "item.pickup"
	case InteractionContainerOpen:
		return "container.open"
	case InteractionMerchantOpen:
		return "merchant.open"
	case InteractionContemplationOpen:
		return "contemplation.open"
	default:
		return "unknown"
	}
}

// Inbound gameplay requests.

type StageLoadedRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	StageID       uuid.UUID
}

type MoveRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	X             float64
	Z             float64
	Y             *float64
}

type ChatRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	Text          string
}

type DoorOpenRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type DoorCloseRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type NPCTalkRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type DialogueChooseRequested struct {
	SessionID         uuid.UUID
	CorrelationID     string
	DialogueSessionID string
	NPCID             uuid.UUID
	NodeID            string
	ResponseID        string
}

type DialogueCloseRequested struct {
	SessionID         uuid.UUID
	CorrelationID     string
	DialogueSessionID string
}

type TargetAttackRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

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

type MerchantOpenRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type MerchantBuyRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
	ItemID        string
	Quantity      int32
}

type QuestAcceptRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	QuestID       string
}

type QuestAbandonRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	QuestID       string
}

type QuestCompleteRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	QuestID       string
}

type MerchantSellRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
	Slot          int
	Quantity      int32
}

// Outbound gameplay facts.

type StageBoundsView struct {
	MinX float64
	MaxX float64
	MinZ float64
	MaxZ float64
}

type StageLoadAssigned struct {
	SessionID   uuid.UUID
	StageID     uuid.UUID
	StageName   string
	StageSlug   string
	Bounds      *StageBoundsView
	VisualAsset string
}

type StageSnapshotUpdated struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	Tick       uint64
	Entities   []EntityView
	Initial    bool
	// LocalEntityID is the recipient's ephemeral in-world ECS entity ID
	// (distinct from CharacterID), set only on reliable initial stage-entry snapshots.
	LocalEntityID uuid.UUID
}

type PlayerJoinedStage struct {
	Recipients  []uuid.UUID
	StageID     uuid.UUID
	CharacterID uuid.UUID
	PlayerName  string
	Entity      EntityView
}

type PlayerLeftStage struct {
	Recipients  []uuid.UUID
	StageID     uuid.UUID
	CharacterID uuid.UUID
	EntityID    uuid.UUID
}

type ChatMessageBroadcast struct {
	Recipients  []uuid.UUID
	StageID     uuid.UUID
	CharacterID uuid.UUID
	PlayerName  string
	Text        string
}

type MoveResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	Success       bool
}

type InteractionResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	Action        InteractionAction
	TargetID      uuid.UUID
	Success       bool
	Message       string
}

type DialogueResponseOptionView struct {
	ID   string
	Text string
}

type DialogueStateUpdated struct {
	SessionID         uuid.UUID
	DialogueSessionID string
	NPCID             uuid.UUID
	NPCName           string
	NodeID            string
	Text              string
	Responses         []DialogueResponseOptionView
	IsTerminal        bool
}

type DialogueEnded struct {
	SessionID         uuid.UUID
	DialogueSessionID string
	Reason            string
}

type ActionRejected struct {
	SessionID     uuid.UUID
	CorrelationID string
	Code          RejectionCode
	Message       string
}

type SessionRejected struct {
	SessionID uuid.UUID
	Code      RejectionCode
	Message   string
}

type EntityDied struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	EntityID   uuid.UUID
	KillerID   uuid.UUID
}
type PlayerRespawned struct {
	Recipients  []uuid.UUID
	StageID     uuid.UUID
	CharacterID uuid.UUID
	EntityID    uuid.UUID
	Position    Vec3
	Rotation    Quat
}

type AttackStarted struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	AttackerID uuid.UUID
	TargetID   uuid.UUID
}

type AttackExecuted struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	AttackerID uuid.UUID
	TargetID   uuid.UUID
	Damage     int32
}

type AttackStopped struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	AttackerID uuid.UUID
	TargetID   uuid.UUID
}

type PlayerResourcesUpdated struct {
	SessionID uuid.UUID
	StageID   uuid.UUID
	EntityID  uuid.UUID
	Stamina   *ResourceView
	Focus     *ResourceView
	Reliable  bool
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

type MerchantAction uint8

const (
	MerchantActionOpen MerchantAction = iota + 1
	MerchantActionBuy
)

func (a MerchantAction) String() string {
	switch a {
	case MerchantActionOpen:
		return "merchant.open"
	case MerchantActionBuy:
		return "merchant.buy"
	default:
		return "unknown"
	}
}

type MerchantOfferView struct {
	Item  ItemSummaryView
	Price int64
	Stock int32
}

type MerchantResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	Action        MerchantAction
	TargetID      uuid.UUID
	Name          string
	Greeting      string
	Offers        []MerchantOfferView
}

// Progression & Specialization events.

type ContemplationOpenRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type TechniqueDiscoverRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TechniqueID   string
}

type TechniqueDiscoverResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	TechniqueID   string
	Success       bool
}

type LoadoutUpdateRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TechniqueIDs  []string
}

type LoadoutUpdateResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	Success       bool
	Loadout       []string
}

type TechniqueToggleRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TechniqueID   string
	Active        bool
}

type TechniqueToggleResolved struct {
	SessionID     uuid.UUID
	CorrelationID string
	TechniqueID   string
	Active        bool
}

type TechniqueUseRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TechniqueID   string
}

type TechniqueUseResolved struct {
	SessionID      uuid.UUID
	CorrelationID  string
	TechniqueID    string
	Queued         bool
	Active         bool
	CooldownMs     int64
	RestoredHealth int32
}

type MasteryEffectView struct {
	Label            string
	Qualitative      bool
	EndpointsPending bool
	CurrentPercent   *float64
	MaxPercent       *float64
}

type DisciplineMasteryView struct {
	DisciplineID string
	Primary      MasteryEffectView
	Secondary    MasteryEffectView
}

type DisciplineMetaView struct {
	ID          string
	Name        string
	Description string
	LeftID      string
	RightID     string
}

type SeamDefView struct {
	ID            string
	LeftID        string
	RightID       string
	ArchetypeName string
	Theme         string
}

type DisciplineRequirementView struct {
	DisciplineID   string
	MinProficiency uint16
}

type DisciplineAllocationView struct {
	DisciplineID string
	Amount       uint16
}

type TechniqueDefView struct {
	ID                        string
	Name                      string
	ShortSummary              string
	Description               string
	Stratum                   string
	SeamID                    string
	DisciplineIDs             []string
	Requirements              []DisciplineRequirementView
	PrerequisiteTechniqueIDs  []string
	RelatedTechniqueIDs       []string
	Lifecycle                 string
	Resource                  string
	ResourceCost              int32
	CooldownMs                int64
	GlobalCost                uint16
	Allocations               []DisciplineAllocationView
	RequiredWeaponDisciplines []string
	EffectKind                string
	EffectSummary             string
	EffectDefined             bool
}

type ProgressionCatalogView struct {
	Disciplines []DisciplineMetaView
	Seams       []SeamDefView
	Techniques  []TechniqueDefView
}

type EquippedTechniqueStatusView struct {
	TechniqueID       string
	Usable            bool
	UnavailableReason string
	SustainedActive   bool
}

type PlayerProgressionUpdated struct {
	SessionID              uuid.UUID
	StageID                uuid.UUID
	EntityID               uuid.UUID
	Proficiencies          map[string]uint16
	HighestStratum         string
	GlobalCapacity         uint16
	Masteries              []DisciplineMasteryView
	DiscoveredTechniques   []string
	Loadout                []string
	EquippedStatus         []EquippedTechniqueStatusView
	AtPlaceOfContemplation bool
	QueuedTechniqueID      string
	CooldownsMs            map[string]int64
	Catalog                *ProgressionCatalogView
}

type QuestObjectiveView struct {
	ID          string
	Type        string
	Description string
	Current     int32
	Required    int32
	Completed   bool
}

type QuestRewardView struct {
	ItemDefID string
	Name      string
	Quantity  int32
}

type QuestEntryView struct {
	QuestID       string
	Title         string
	Description   string
	Status        string
	Repeatable    bool
	RewardGranted bool
	CanComplete   bool
	Objectives    []QuestObjectiveView
	Rewards       []QuestRewardView
}

type QuestStateUpdated struct {
	SessionID uuid.UUID
	Quests    []QuestEntryView
}

type QuestUpdated struct {
	SessionID uuid.UUID
	Quest     QuestEntryView
}

type QuestCompleted struct {
	SessionID uuid.UUID
	Quest     QuestEntryView
}

type QuestAbandoned struct {
	SessionID uuid.UUID
	QuestID   string
	Quest     QuestEntryView
}
