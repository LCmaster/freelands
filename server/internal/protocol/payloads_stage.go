package protocol

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	MaxPlayerNameLength = 32
	MaxChatTextLength   = 256
)

type HandshakeRequestPayload struct {
	ProtocolVersion string `json:"protocol_version"`
	ClientVersion   string `json:"client_version"`
	Token           string `json:"token"`
	CharacterID     string `json:"character_id"`
}

func (p *HandshakeRequestPayload) Validate() error {
	if p.ProtocolVersion == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "protocol_version is required."}
	}
	if p.ProtocolVersion != ProtocolVersion {
		return &ProtocolError{Code: ErrUnsupportedVersion, Message: "Unsupported protocol version."}
	}
	if p.ClientVersion == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "client_version is required."}
	}

	p.Token = strings.TrimSpace(p.Token)
	if p.Token == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "token is required."}
	}

	uid, err := uuid.Parse(p.CharacterID)
	if err != nil {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "Invalid character id format."}
	}
	if uuid.UUID(uid) == uuid.Nil {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "Character id cannot be null."}
	}

	return nil
}

type HandshakeResponsePayload struct {
	Success         bool   `json:"success"`
	ProtocolVersion string `json:"protocol_version"`
	TickRateHz      int    `json:"tick_rate_hz"`
}

type ErrorPayload struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

type StageLoadedPayload struct {
	StageID string `json:"stage_id"`
}

func (p *StageLoadedPayload) Validate() error {
	id := strings.TrimSpace(p.StageID)
	if id == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "stage_id is required."}
	}
	p.StageID = id
	return nil
}

type MoveRequestPayload struct {
	X *float64 `json:"x"`
	Z *float64 `json:"z"`
	Y *float64 `json:"y,omitempty"`
}

type MoveResponsePayload struct {
	Success bool `json:"success"`
}

func (p *MoveRequestPayload) Validate() error {
	if p.X == nil || p.Z == nil {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "x and z are required."}
	}
	if math.IsNaN(*p.X) || math.IsInf(*p.X, 0) || math.IsNaN(*p.Z) || math.IsInf(*p.Z, 0) {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "x and z must be finite numbers."}
	}
	if p.Y != nil && (math.IsNaN(*p.Y) || math.IsInf(*p.Y, 0)) {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "y must be a finite number."}
	}
	return nil
}

type ChatSendPayload struct {
	Text string `json:"text"`
}

func (p *ChatSendPayload) Validate() error {
	text := strings.TrimSpace(p.Text)
	n := utf8.RuneCountInString(text)
	if n == 0 || n > MaxChatTextLength {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "text must be between 1 and 256 characters."}
	}
	p.Text = text
	return nil
}

type ChatEventPayload struct {
	StageID     string `json:"stage_id"`
	CharacterID string `json:"character_id"`
	PlayerName  string `json:"player_name"`
	Text        string `json:"text"`
}

type InteractRequestPayload struct {
	TargetID string `json:"target_id"`
}

func (p *InteractRequestPayload) Validate() error {
	id := strings.TrimSpace(p.TargetID)
	if id == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "target_id is required."}
	}
	p.TargetID = id
	return nil
}

type InteractResponsePayload struct {
	TargetID string `json:"target_id"`
	Success  bool   `json:"success"`
	Message  string `json:"message,omitempty"`
}

type StageBoundsPayload struct {
	MinX float64 `json:"min_x"`
	MaxX float64 `json:"max_x"`
	MinZ float64 `json:"min_z"`
	MaxZ float64 `json:"max_z"`
}

type StageCameraPayload struct {
	Offset       []float64 `json:"offset,omitempty"`
	ViewSpan     *float64  `json:"view_span,omitempty"`
	Near         *float64  `json:"near,omitempty"`
	Far          *float64  `json:"far,omitempty"`
	MinZoom      *float64  `json:"min_zoom,omitempty"`
	MaxZoom      *float64  `json:"max_zoom,omitempty"`
	ShadowExtent *float64  `json:"shadow_extent,omitempty"`
}

type StagePointLightPayload struct {
	Position  []float64 `json:"position"`
	Color     string    `json:"color"`
	Intensity float64   `json:"intensity"`
	Distance  *float64  `json:"distance,omitempty"`
	Decay     *float64  `json:"decay,omitempty"`
}

type StageLightingPayload struct {
	HemisphereSky        string                   `json:"hemisphere_sky,omitempty"`
	HemisphereGround     string                   `json:"hemisphere_ground,omitempty"`
	HemisphereIntensity  *float64                 `json:"hemisphere_intensity,omitempty"`
	DirectionalColor     string                   `json:"directional_color,omitempty"`
	DirectionalIntensity *float64                 `json:"directional_intensity,omitempty"`
	DirectionalOffset    []float64                `json:"directional_offset,omitempty"`
	PointLights          []StagePointLightPayload `json:"point_lights,omitempty"`
}

type StageBloomPayload struct {
	Enabled   bool    `json:"enabled"`
	Threshold float64 `json:"threshold"`
	Strength  float64 `json:"strength"`
	Radius    float64 `json:"radius"`
}

type StageFogPayload struct {
	Color string  `json:"color"`
	Near  float64 `json:"near"`
	Far   float64 `json:"far"`
}

type StageAtmospherePayload struct {
	ToneMappingExposure  *float64           `json:"tone_mapping_exposure,omitempty"`
	EnvironmentIntensity *float64           `json:"environment_intensity,omitempty"`
	Fog                  *StageFogPayload   `json:"fog,omitempty"`
	Bloom                *StageBloomPayload `json:"bloom,omitempty"`
}

type StagePresentationPayload struct {
	BackgroundColor    string                  `json:"background_color,omitempty"`
	HideAuthoredShells *bool                   `json:"hide_authored_shells,omitempty"`
	Camera             *StageCameraPayload     `json:"camera,omitempty"`
	Lighting           *StageLightingPayload   `json:"lighting,omitempty"`
	Atmosphere         *StageAtmospherePayload `json:"atmosphere,omitempty"`
}

type LoadStagePayload struct {
	StageID      string                    `json:"stage_id"`
	StageName    string                    `json:"stage_name"`
	StageSlug    string                    `json:"stage_slug,omitempty"`
	Bounds       *StageBoundsPayload       `json:"bounds,omitempty"`
	VisualAsset  string                    `json:"visual_asset,omitempty"`
	Presentation *StagePresentationPayload `json:"presentation,omitempty"`
}

type Vec3Payload struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

type QuatPayload struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
	W float64 `json:"w"`
}

type InteractableSnapshot struct {
	Action Action  `json:"action"`
	Label  string  `json:"label"`
	Range  float64 `json:"range"`
}

type DoorSnapshot struct {
	IsOpen bool `json:"is_open"`
}

type HealthSnapshot struct {
	Current int32 `json:"current"`
	Maximum int32 `json:"maximum"`
}

type ResourceSnapshot struct {
	Current int32 `json:"current"`
	Maximum int32 `json:"maximum"`
}

type PlayerResourcesPayload struct {
	StageID  string            `json:"stage_id"`
	EntityID string            `json:"entity_id"`
	Stamina  *ResourceSnapshot `json:"stamina,omitempty"`
	Focus    *ResourceSnapshot `json:"focus,omitempty"`
}

type CharacterAppearanceSnapshot struct {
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

type EntitySnapshot struct {
	ID           string                       `json:"id"`
	Kind         string                       `json:"kind"`
	ArchetypeID  string                       `json:"archetype_id,omitempty"`
	ItemID       string                       `json:"item_id,omitempty"`
	Quantity     int32                        `json:"quantity,omitempty"`
	Name         string                       `json:"name,omitempty"`
	Position     Vec3Payload                  `json:"position"`
	Rotation     QuatPayload                  `json:"rotation"`
	Health       *HealthSnapshot              `json:"health,omitempty"`
	Interactable *InteractableSnapshot        `json:"interactable,omitempty"`
	Door         *DoorSnapshot                `json:"door,omitempty"`
	Appearance   *CharacterAppearanceSnapshot `json:"appearance,omitempty"`
}

type StageSnapshotPayload struct {
	StageID  string           `json:"stage_id"`
	Tick     uint64           `json:"tick"`
	Entities []EntitySnapshot `json:"entities"`
	// LocalEntityID is the recipient's ephemeral in-world ECS entity ID
	// (distinct from character_id), sent only on the reliable initial stage-entry snapshot.
	LocalEntityID string `json:"local_entity_id,omitempty"`
}

type PlayerJoinedPayload struct {
	StageID     string         `json:"stage_id"`
	CharacterID string         `json:"character_id"`
	PlayerName  string         `json:"player_name"`
	Entity      EntitySnapshot `json:"entity"`
}

type PlayerLeftPayload struct {
	StageID     string `json:"stage_id"`
	CharacterID string `json:"character_id"`
	EntityID    string `json:"entity_id"`
}

type PlayerRespawnedPayload struct {
	StageID     string      `json:"stage_id"`
	CharacterID string      `json:"character_id"`
	EntityID    string      `json:"entity_id"`
	Position    Vec3Payload `json:"position"`
	Rotation    QuatPayload `json:"rotation"`
}
