package protocol

import "strings"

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
