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

type DialogueChooseRequestPayload struct {
	SessionID  string `json:"session_id"`
	NPCID      string `json:"npc_id"`
	NodeID     string `json:"node_id"`
	ResponseID string `json:"response_id"`
}

func (p *DialogueChooseRequestPayload) Validate() error {
	p.SessionID = strings.TrimSpace(p.SessionID)
	p.NPCID = strings.TrimSpace(p.NPCID)
	p.NodeID = strings.TrimSpace(p.NodeID)
	p.ResponseID = strings.TrimSpace(p.ResponseID)
	if p.SessionID == "" || p.NPCID == "" || p.NodeID == "" || p.ResponseID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "session_id, npc_id, node_id, and response_id are required."}
	}
	return nil
}

type DialogueCloseRequestPayload struct {
	SessionID string `json:"session_id"`
}

func (p *DialogueCloseRequestPayload) Validate() error {
	p.SessionID = strings.TrimSpace(p.SessionID)
	if p.SessionID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "session_id is required."}
	}
	return nil
}

type DialogueResponseOptionSnapshot struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type DialogueStatePayload struct {
	SessionID  string                           `json:"session_id"`
	NPCID      string                           `json:"npc_id"`
	NPCName    string                           `json:"npc_name"`
	NodeID     string                           `json:"node_id"`
	Text       string                           `json:"text"`
	Responses  []DialogueResponseOptionSnapshot `json:"responses"`
	IsTerminal bool                             `json:"is_terminal"`
}

type DialogueEndedPayload struct {
	SessionID string `json:"session_id"`
	Reason    string `json:"reason"`
}

type HandshakeResponsePayload struct {
	Success         bool   `json:"success"`
	ProtocolVersion string `json:"protocol_version"`
	TickRateHz      int    `json:"tick_rate_hz"`
}

type StageBoundsPayload struct {
	MinX float64 `json:"min_x"`
	MaxX float64 `json:"max_x"`
	MinZ float64 `json:"min_z"`
	MaxZ float64 `json:"max_z"`
}

type LoadStagePayload struct {
	StageID     string              `json:"stage_id"`
	StageName   string              `json:"stage_name"`
	StageSlug   string              `json:"stage_slug,omitempty"`
	Bounds      *StageBoundsPayload `json:"bounds,omitempty"`
	VisualAsset string              `json:"visual_asset,omitempty"`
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

type EntitySnapshot struct {
	ID           string                `json:"id"`
	Kind         string                `json:"kind"`
	ArchetypeID  string                `json:"archetype_id,omitempty"`
	ItemID       string                `json:"item_id,omitempty"`
	Quantity     int32                 `json:"quantity,omitempty"`
	Name         string                `json:"name,omitempty"`
	Position     Vec3Payload           `json:"position"`
	Rotation     QuatPayload           `json:"rotation"`
	Health       *HealthSnapshot       `json:"health,omitempty"`
	Interactable *InteractableSnapshot `json:"interactable,omitempty"`
	Door         *DoorSnapshot         `json:"door,omitempty"`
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

type EntityDiedPayload struct {
	StageID  string `json:"stage_id"`
	EntityID string `json:"entity_id"`
	KillerID string `json:"killer_id,omitempty"`
}

type PlayerRespawnedPayload struct {
	StageID     string      `json:"stage_id"`
	CharacterID string      `json:"character_id"`
	EntityID    string      `json:"entity_id"`
	Position    Vec3Payload `json:"position"`
	Rotation    QuatPayload `json:"rotation"`
}

type AttackStartedPayload struct {
	StageID    string `json:"stage_id"`
	AttackerID string `json:"attacker_id"`
	TargetID   string `json:"target_id"`
}

type AttackExecutedPayload struct {
	StageID    string `json:"stage_id"`
	AttackerID string `json:"attacker_id"`
	TargetID   string `json:"target_id"`
	Damage     int32  `json:"damage"`
}
type AttackStoppedPayload struct {
	StageID    string `json:"stage_id"`
	AttackerID string `json:"attacker_id"`
	TargetID   string `json:"target_id"`
}

type ChatEventPayload struct {
	StageID     string `json:"stage_id"`
	CharacterID string `json:"character_id"`
	PlayerName  string `json:"player_name"`
	Text        string `json:"text"`
}

type ErrorPayload struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

type ItemSummarySnapshot struct {
	DefinitionID     string  `json:"definition_id"`
	InstanceID       string  `json:"instance_id,omitempty"`
	Name             string  `json:"name"`
	Category         string  `json:"category,omitempty"`
	Type             string  `json:"type"`
	Slot             string  `json:"slot"`
	Weight           int32   `json:"weight"`
	MaxStack         int32   `json:"max_stack"`
	Value            int64   `json:"value"`
	Quantity         int32   `json:"quantity"`
	Description      string  `json:"description,omitempty"`
	BaseDamage       float64 `json:"base_damage,omitempty"`
	MightScaling     float64 `json:"might_scaling,omitempty"`
	AttackIntervalMs int64   `json:"attack_interval_ms,omitempty"`
	Range            float64 `json:"range,omitempty"`
	Mitigation       int32   `json:"mitigation,omitempty"`
	RestoreHealth    int32   `json:"restore_health,omitempty"`
	RestoreStamina   int32   `json:"restore_stamina,omitempty"`
	CooldownMs       int64   `json:"cooldown_ms,omitempty"`
}

type InventorySlotSnapshot struct {
	Slot int                 `json:"slot"`
	Item ItemSummarySnapshot `json:"item"`
}

type PlayerInventoryPayload struct {
	StageID   string                         `json:"stage_id"`
	EntityID  string                         `json:"entity_id"`
	Capacity  int                            `json:"capacity"`
	Slots     []InventorySlotSnapshot        `json:"slots"`
	Equipment map[string]ItemSummarySnapshot `json:"equipment"`
}

type InventoryEquipPayload struct {
	Slot *int `json:"slot"`
}

func (p *InventoryEquipPayload) Validate() error {
	if p.Slot == nil || *p.Slot < 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "slot must be >= 0."}
	}
	return nil
}

type InventoryUnequipPayload struct {
	Slot string `json:"slot"`
}

func (p *InventoryUnequipPayload) Validate() error {
	slot := strings.TrimSpace(p.Slot)
	if slot == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "slot is required."}
	}
	p.Slot = slot
	return nil
}

type InventoryUsePayload struct {
	Slot *int `json:"slot"`
}

func (p *InventoryUsePayload) Validate() error {
	if p.Slot == nil || *p.Slot < 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "slot must be >= 0."}
	}
	return nil
}

type InventoryUseResponsePayload struct {
	Slot            int    `json:"slot"`
	ItemID          string `json:"item_id"`
	HealthRestored  int32  `json:"health_restored,omitempty"`
	StaminaRestored int32  `json:"stamina_restored,omitempty"`
	CooldownMs      int64  `json:"cooldown_ms,omitempty"`
}

type InventoryDropPayload struct {
	Slot     *int   `json:"slot"`
	Quantity *int32 `json:"quantity,omitempty"`
}

func (p *InventoryDropPayload) Validate() error {
	if p.Slot == nil || *p.Slot < 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "slot must be >= 0."}
	}
	if p.Quantity != nil && *p.Quantity <= 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quantity must be > 0."}
	}
	return nil
}

type InventoryDropResponsePayload struct {
	Slot     int    `json:"slot"`
	ItemID   string `json:"item_id"`
	Quantity int32  `json:"quantity"`
	BagID    string `json:"bag_id"`
}

type ContainerTakePayload struct {
	TargetID string `json:"target_id"`
	Slot     *int   `json:"slot"`
	Quantity *int32 `json:"quantity,omitempty"`
}

func (p *ContainerTakePayload) Validate() error {
	id := strings.TrimSpace(p.TargetID)
	if id == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "target_id is required."}
	}
	if p.Slot == nil || *p.Slot < 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "slot must be >= 0."}
	}
	if p.Quantity != nil && *p.Quantity <= 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quantity must be > 0."}
	}
	p.TargetID = id
	return nil
}

type ContainerResponsePayload struct {
	TargetID string                  `json:"target_id"`
	Name     string                  `json:"name"`
	Items    []InventorySlotSnapshot `json:"items"`
}

type MerchantBuyPayload struct {
	TargetID string `json:"target_id"`
	ItemID   string `json:"item_id"`
	Quantity *int32 `json:"quantity"`
}

func (p *MerchantBuyPayload) Validate() error {
	p.TargetID = strings.TrimSpace(p.TargetID)
	p.ItemID = strings.TrimSpace(p.ItemID)
	if p.TargetID == "" || p.ItemID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "target_id and item_id are required."}
	}
	if p.Quantity == nil || *p.Quantity <= 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quantity must be > 0."}
	}
	return nil
}

type MerchantSellPayload struct {
	TargetID string `json:"target_id"`
	Slot     *int   `json:"slot"`
	Quantity *int32 `json:"quantity"`
}

func (p *MerchantSellPayload) Validate() error {
	p.TargetID = strings.TrimSpace(p.TargetID)
	if p.TargetID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "target_id is required."}
	}
	if p.Slot == nil || *p.Slot < 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "slot must be >= 0."}
	}
	if p.Quantity == nil || *p.Quantity <= 0 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quantity must be > 0."}
	}
	return nil
}

type MerchantOfferSnapshot struct {
	Item  ItemSummarySnapshot `json:"item"`
	Price int64               `json:"price"`
	Stock int32               `json:"stock"`
}

type MerchantResponsePayload struct {
	TargetID string                  `json:"target_id"`
	Name     string                  `json:"name"`
	Greeting string                  `json:"greeting,omitempty"`
	Offers   []MerchantOfferSnapshot `json:"offers"`
}

type TechniqueDiscoverRequestPayload struct {
	TechniqueID string `json:"technique_id"`
}

func (p *TechniqueDiscoverRequestPayload) Validate() error {
	p.TechniqueID = strings.TrimSpace(p.TechniqueID)
	if p.TechniqueID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "technique_id is required."}
	}
	return nil
}

type TechniqueDiscoverResponsePayload struct {
	TechniqueID string `json:"technique_id"`
	Success     bool   `json:"success"`
}

type LoadoutUpdateRequestPayload struct {
	TechniqueIDs []string `json:"technique_ids"`
}

func (p *LoadoutUpdateRequestPayload) Validate() error {
	if len(p.TechniqueIDs) > 5 {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "Cannot equip more than 5 techniques."}
	}
	seen := make(map[string]struct{}, len(p.TechniqueIDs))
	cleaned := make([]string, len(p.TechniqueIDs))
	for i, raw := range p.TechniqueIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			return &ProtocolError{Code: ErrInvalidPayload, Message: "technique_id cannot be empty."}
		}
		if _, dup := seen[id]; dup {
			return &ProtocolError{Code: ErrInvalidPayload, Message: "Duplicate technique in loadout."}
		}
		seen[id] = struct{}{}
		cleaned[i] = id
	}
	p.TechniqueIDs = cleaned
	return nil
}

type LoadoutUpdateResponsePayload struct {
	Success bool     `json:"success"`
	Loadout []string `json:"loadout"`
}

type TechniqueToggleRequestPayload struct {
	TechniqueID string `json:"technique_id"`
	Active      *bool  `json:"active"`
}

func (p *TechniqueToggleRequestPayload) Validate() error {
	p.TechniqueID = strings.TrimSpace(p.TechniqueID)
	if p.TechniqueID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "technique_id is required."}
	}
	if p.Active == nil {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "active is required."}
	}
	return nil
}

type TechniqueToggleResponsePayload struct {
	TechniqueID string `json:"technique_id"`
	Active      bool   `json:"active"`
}

type TechniqueUseRequestPayload struct {
	TechniqueID string `json:"technique_id"`
}

func (p *TechniqueUseRequestPayload) Validate() error {
	p.TechniqueID = strings.TrimSpace(p.TechniqueID)
	if p.TechniqueID == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "technique_id is required."}
	}
	return nil
}

type TechniqueUseResponsePayload struct {
	TechniqueID    string `json:"technique_id"`
	Queued         bool   `json:"queued,omitempty"`
	Active         bool   `json:"active,omitempty"`
	CooldownMs     int64  `json:"cooldown_ms,omitempty"`
	RestoredHealth int32  `json:"restored_health,omitempty"`
}

type MasteryEffectSnapshot struct {
	Label            string   `json:"label"`
	Qualitative      bool     `json:"qualitative,omitempty"`
	EndpointsPending bool     `json:"endpoints_pending,omitempty"`
	CurrentPercent   *float64 `json:"current_percent,omitempty"`
	MaxPercent       *float64 `json:"max_percent,omitempty"`
}

type DisciplineMasterySnapshot struct {
	DisciplineID string                `json:"discipline_id"`
	Primary      MasteryEffectSnapshot `json:"primary"`
	Secondary    MasteryEffectSnapshot `json:"secondary"`
}

type DisciplineMetaSnapshot struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	LeftID      string `json:"left_id"`
	RightID     string `json:"right_id"`
}

type SeamDefSnapshot struct {
	ID            string `json:"id"`
	LeftID        string `json:"left_id"`
	RightID       string `json:"right_id"`
	ArchetypeName string `json:"archetype_name"`
	Theme         string `json:"theme"`
}

type DisciplineRequirementSnapshot struct {
	DisciplineID   string `json:"discipline_id"`
	MinProficiency uint16 `json:"min_proficiency"`
}

type DisciplineAllocationSnapshot struct {
	DisciplineID string `json:"discipline_id"`
	Amount       uint16 `json:"amount"`
}

type TechniqueDefSnapshot struct {
	ID                        string                          `json:"id"`
	Name                      string                          `json:"name"`
	ShortSummary              string                          `json:"short_summary,omitempty"`
	Description               string                          `json:"description"`
	Stratum                   string                          `json:"stratum,omitempty"`
	SeamID                    string                          `json:"seam_id,omitempty"`
	DisciplineIDs             []string                        `json:"discipline_ids"`
	Requirements              []DisciplineRequirementSnapshot `json:"discipline_requirements"`
	PrerequisiteTechniqueIDs  []string                        `json:"prerequisite_technique_ids"`
	RelatedTechniqueIDs       []string                        `json:"related_technique_ids,omitempty"`
	Lifecycle                 string                          `json:"lifecycle"`
	Resource                  string                          `json:"resource"`
	ResourceCost              int32                           `json:"resource_cost,omitempty"`
	CooldownMs                int64                           `json:"cooldown_ms,omitempty"`
	GlobalCost                uint16                          `json:"global_cost"`
	Allocations               []DisciplineAllocationSnapshot  `json:"discipline_allocations"`
	RequiredWeaponDisciplines []string                        `json:"required_weapon_disciplines,omitempty"`
	EffectKind                string                          `json:"effect_kind,omitempty"`
	EffectSummary             string                          `json:"effect_summary,omitempty"`
	EffectDefined             bool                            `json:"effect_defined"`
}

type ProgressionCatalogSnapshot struct {
	Disciplines []DisciplineMetaSnapshot `json:"disciplines"`
	Seams       []SeamDefSnapshot        `json:"seams"`
	Techniques  []TechniqueDefSnapshot   `json:"techniques"`
}

type EquippedTechniqueStatusSnapshot struct {
	TechniqueID       string `json:"technique_id"`
	Usable            bool   `json:"usable"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
	SustainedActive   bool   `json:"sustained_active,omitempty"`
}

type PlayerProgressionPayload struct {
	StageID                string                            `json:"stage_id"`
	EntityID               string                            `json:"entity_id"`
	Proficiencies          map[string]uint16                 `json:"proficiencies"`
	HighestStratum         string                            `json:"highest_stratum"`
	GlobalCapacity         uint16                            `json:"global_capacity"`
	Masteries              []DisciplineMasterySnapshot       `json:"masteries"`
	DiscoveredTechniques   []string                          `json:"discovered_techniques"`
	Loadout                []string                          `json:"loadout"`
	EquippedStatus         []EquippedTechniqueStatusSnapshot `json:"equipped_status"`
	AtPlaceOfContemplation bool                              `json:"at_place_of_contemplation"`
	QueuedTechniqueID      string                            `json:"queued_technique_id,omitempty"`
	CooldownsMs            map[string]int64                  `json:"cooldowns_ms,omitempty"`
	Catalog                *ProgressionCatalogSnapshot       `json:"catalog,omitempty"`
}

type QuestActionRequestPayload struct {
	QuestID string `json:"quest_id"`
}

func (p *QuestActionRequestPayload) Validate() error {
	id := strings.TrimSpace(p.QuestID)
	if id == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quest_id is required."}
	}
	p.QuestID = id
	return nil
}

type QuestObjectiveSnapshot struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Current     int32  `json:"current"`
	Required    int32  `json:"required"`
	Completed   bool   `json:"completed"`
}

type QuestRewardSnapshot struct {
	ItemDefID string `json:"item_def_id"`
	Name      string `json:"name"`
	Quantity  int32  `json:"quantity"`
}

type QuestEntrySnapshot struct {
	QuestID       string                   `json:"quest_id"`
	Title         string                   `json:"title"`
	Description   string                   `json:"description"`
	Status        string                   `json:"status"`
	Repeatable    bool                     `json:"repeatable"`
	RewardGranted bool                     `json:"reward_granted"`
	CanComplete   bool                     `json:"can_complete"`
	Objectives    []QuestObjectiveSnapshot `json:"objectives"`
	Rewards       []QuestRewardSnapshot    `json:"rewards"`
}

type QuestStatePayload struct {
	Quests []QuestEntrySnapshot `json:"quests"`
}

type QuestUpdatedPayload struct {
	Quest QuestEntrySnapshot `json:"quest"`
}

type QuestCompletedPayload struct {
	Quest QuestEntrySnapshot `json:"quest"`
}

type QuestAbandonedPayload struct {
	QuestID string             `json:"quest_id"`
	Quest   QuestEntrySnapshot `json:"quest"`
}
