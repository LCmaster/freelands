package protocol

import "strings"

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
