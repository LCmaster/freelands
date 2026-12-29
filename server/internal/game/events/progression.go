package events

import "github.com/google/uuid"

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
