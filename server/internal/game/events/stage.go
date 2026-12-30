package events

import "github.com/google/uuid"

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

type CharacterAppearanceView struct {
	Body        string `json:"body"`
	SkinColor   string `json:"skin_color"`
	Hair        string `json:"hair"`
	HairColor   string `json:"hair_color"`
	Beard       bool   `json:"beard"`
	Outfit      string `json:"outfit"`
	OutfitColor string `json:"outfit_color"`
	AccentColor string `json:"accent_color"`
	Pauldron    bool   `json:"pauldron"`
	Hood        bool   `json:"hood"`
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
	Name         string                   `json:"name,omitempty"`
	Health       *HealthView              `json:"health,omitempty"`
	Appearance   *CharacterAppearanceView `json:"appearance,omitempty"`
}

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

type StageBoundsView struct {
	MinX float64
	MaxX float64
	MinZ float64
	MaxZ float64
}

type StageCameraView struct {
	Offset       []float64
	ViewSpan     *float64
	Near         *float64
	Far          *float64
	MinZoom      *float64
	MaxZoom      *float64
	ShadowExtent *float64
}

type StagePointLightView struct {
	Position  []float64
	Color     string
	Intensity float64
	Distance  *float64
	Decay     *float64
}

type StageLightingView struct {
	HemisphereSky        string
	HemisphereGround     string
	HemisphereIntensity  *float64
	DirectionalColor     string
	DirectionalIntensity *float64
	DirectionalOffset    []float64
	PointLights          []StagePointLightView
}

type StageBloomView struct {
	Enabled   bool
	Threshold float64
	Strength  float64
	Radius    float64
}

type StageFogView struct {
	Color string
	Near  float64
	Far   float64
}

type StageAtmosphereView struct {
	ToneMappingExposure  *float64
	EnvironmentIntensity *float64
	Fog                  *StageFogView
	Bloom                *StageBloomView
}

type StagePresentationView struct {
	BackgroundColor    string
	HideAuthoredShells *bool
	Camera             *StageCameraView
	Lighting           *StageLightingView
	Atmosphere         *StageAtmosphereView
}

type StageLoadAssigned struct {
	SessionID    uuid.UUID
	StageID      uuid.UUID
	StageName    string
	StageSlug    string
	Bounds       *StageBoundsView
	VisualAsset  string
	Presentation *StagePresentationView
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

type PlayerRespawned struct {
	Recipients  []uuid.UUID
	StageID     uuid.UUID
	CharacterID uuid.UUID
	EntityID    uuid.UUID
	Position    Vec3
	Rotation    Quat
}

type PlayerResourcesUpdated struct {
	SessionID uuid.UUID
	StageID   uuid.UUID
	EntityID  uuid.UUID
	Stamina   *ResourceView
	Focus     *ResourceView
	Reliable  bool
}
