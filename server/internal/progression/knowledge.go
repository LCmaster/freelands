package progression

import (
	"errors"
	"fmt"
	"slices"
)

const MaxEquippedTechniques = 5

var (
	ErrNodeNotFound               = errors.New("progression: knowledge node not found")
	ErrNodeAlreadyDiscovered      = errors.New("progression: knowledge node already discovered")
	ErrNodePendingDesign          = errors.New("progression: knowledge node content is pending design")
	ErrNodeRequirementsNotMet     = errors.New("progression: knowledge node requirements not met")
	ErrNodePrerequisitesNotMet    = errors.New("progression: knowledge node prerequisites not met")
	ErrTechniqueNotFound          = errors.New("progression: technique not found")
	ErrTechniqueAlreadyDiscovered = errors.New("progression: technique already discovered")
	ErrTechniqueNotUnlocked       = errors.New("progression: technique not unlocked by discovered knowledge")
	ErrTechniqueNotDiscovered     = errors.New("progression: technique not discovered")
	ErrTechniqueRequirementsMet   = errors.New("progression: technique proficiency requirements not met")
	ErrTooManyTechniques          = errors.New("progression: cannot equip more than 5 techniques")
	ErrDuplicateTechnique         = errors.New("progression: duplicate technique in loadout")
	ErrGlobalCapacityExceeded     = errors.New("progression: global specialization capacity exceeded")
	ErrDisciplineAllocExceeded    = errors.New("progression: discipline specialization allocation exceeded")
	ErrNotAtPlaceOfContemplation  = errors.New("progression: must be at a Place of Contemplation to change loadout")
	ErrTechniqueNotEquipped       = errors.New("progression: technique is not equipped")
	ErrTechniqueNotSustained      = errors.New("progression: technique is not sustained")
	ErrTechniqueIncompatibleEquip = errors.New("progression: technique is incompatible with current equipment")
	ErrInvalidCatalog             = errors.New("progression: invalid knowledge catalog")
)

type NodeID string
type TechniqueID string

type TechniqueLifecycle string

const (
	LifecycleOneTime   TechniqueLifecycle = "one_time"
	LifecycleSustained TechniqueLifecycle = "sustained"
	LifecyclePassive   TechniqueLifecycle = "passive"
	LifecycleReactive  TechniqueLifecycle = "reactive"
)

type ResourceKind string

const (
	ResourceNone    ResourceKind = "none"
	ResourceStamina ResourceKind = "stamina"
	ResourceFocus   ResourceKind = "focus"
)

type DisciplineRequirement struct {
	DisciplineID   DisciplineID `json:"discipline_id"`
	MinProficiency uint16       `json:"min_proficiency"`
}

type DisciplineAllocation struct {
	DisciplineID DisciplineID `json:"discipline_id"`
	Amount       uint16       `json:"amount"`
}

type KnowledgeNode struct {
	ID                  NodeID                  `json:"id"`
	Name                string                  `json:"name"`
	ShortSummary        string                  `json:"short_summary"`
	Description         string                  `json:"description"`
	Stratum             Stratum                 `json:"stratum"`
	IsPassive           bool                    `json:"is_passive,omitempty"`
	PendingDesign       bool                    `json:"pending_design,omitempty"`
	DisciplineIDs       []DisciplineID          `json:"discipline_ids"`
	SeamID              SeamID                  `json:"seam_id,omitempty"`
	Requirements        []DisciplineRequirement `json:"discipline_requirements"`
	PrerequisiteNodeIDs []NodeID                `json:"prerequisite_node_ids"`
	RelatedNodeIDs      []NodeID                `json:"related_node_ids,omitempty"`
	TechniqueIDs        []TechniqueID           `json:"technique_ids"`
}

type TechniqueDef struct {
	ID                        TechniqueID             `json:"id"`
	Name                      string                  `json:"name"`
	Description               string                  `json:"description"`
	DisciplineIDs             []DisciplineID          `json:"discipline_ids"`
	Requirements              []DisciplineRequirement `json:"discipline_requirements"`
	Lifecycle                 TechniqueLifecycle      `json:"lifecycle"`
	Resource                  ResourceKind            `json:"resource"`
	GlobalCost                uint16                  `json:"global_cost"`
	Allocations               []DisciplineAllocation  `json:"discipline_allocations"`
	RequiredWeaponDisciplines []DisciplineID          `json:"required_weapon_disciplines,omitempty"`
	EffectDefined             bool                    `json:"effect_defined"`
}

// ActiveTechniqueEffect models an already-applied temporary effect whose lifecycle
// is independent of subsequent loadout changes.
type ActiveTechniqueEffect struct {
	TechniqueID TechniqueID `json:"technique_id"`
	RemainingMs int64       `json:"remaining_ms"`
}

// CharacterState stores a character's discovered knowledge, techniques, equipped loadout,
// active sustained toggles, and independent temporary effects.
type CharacterState struct {
	DiscoveredNodes      map[NodeID]bool
	DiscoveredTechniques map[TechniqueID]bool
	Loadout              []TechniqueID
	ActiveSustained      map[TechniqueID]bool
	ActiveEffects        []ActiveTechniqueEffect
}

func NewCharacterState() CharacterState {
	return CharacterState{
		DiscoveredNodes:      make(map[NodeID]bool),
		DiscoveredTechniques: make(map[TechniqueID]bool),
		ActiveSustained:      make(map[TechniqueID]bool),
	}
}

func (s CharacterState) Clone() CharacterState {
	out := NewCharacterState()
	for id, ok := range s.DiscoveredNodes {
		if ok {
			out.DiscoveredNodes[id] = true
		}
	}
	for id, ok := range s.DiscoveredTechniques {
		if ok {
			out.DiscoveredTechniques[id] = true
		}
	}
	if len(s.Loadout) > 0 {
		out.Loadout = slices.Clone(s.Loadout)
	}
	for id, ok := range s.ActiveSustained {
		if ok {
			out.ActiveSustained[id] = true
		}
	}
	if len(s.ActiveEffects) > 0 {
		out.ActiveEffects = slices.Clone(s.ActiveEffects)
	}
	return out
}

func (s *CharacterState) ensureMaps() {
	if s.DiscoveredNodes == nil {
		s.DiscoveredNodes = make(map[NodeID]bool)
	}
	if s.DiscoveredTechniques == nil {
		s.DiscoveredTechniques = make(map[TechniqueID]bool)
	}
	if s.ActiveSustained == nil {
		s.ActiveSustained = make(map[TechniqueID]bool)
	}
}

func (s *CharacterState) ApplyLoadout(proposed []TechniqueID) {
	s.ensureMaps()
	s.Loadout = slices.Clone(proposed)
	// Deactivate sustained toggles for techniques removed from the loadout.
	// ActiveEffects intentionally persist independently of loadout changes.
	equipped := make(map[TechniqueID]bool, len(proposed))
	for _, id := range proposed {
		equipped[id] = true
	}
	for id := range s.ActiveSustained {
		if !equipped[id] {
			delete(s.ActiveSustained, id)
		}
	}
}

// OnEquipmentChanged deactivates sustained techniques that are no longer compatible
// with the equipped weapon discipline without altering Loadout or auto-reactivating anything.
func (s *CharacterState) OnEquipmentChanged(cat *Catalog, equippedWeaponDiscipline DisciplineID) []TechniqueID {
	if s == nil || cat == nil || len(s.ActiveSustained) == 0 {
		return nil
	}
	var deactivated []TechniqueID
	for techID, active := range s.ActiveSustained {
		if !active {
			continue
		}
		tech, ok := cat.Technique(techID)
		if !ok {
			continue
		}
		if usable, _ := CheckTechniqueEquipmentCompatibility(tech, equippedWeaponDiscipline); !usable {
			delete(s.ActiveSustained, techID)
			deactivated = append(deactivated, techID)
		}
	}
	return deactivated
}

func (s *CharacterState) ToggleSustained(cat *Catalog, techID TechniqueID, active bool, equippedWeaponDiscipline DisciplineID) error {
	if cat == nil {
		return ErrTechniqueNotFound
	}
	s.ensureMaps()
	tech, ok := cat.Technique(techID)
	if !ok {
		return ErrTechniqueNotFound
	}
	if !slices.Contains(s.Loadout, techID) {
		return ErrTechniqueNotEquipped
	}
	if tech.Lifecycle != LifecycleSustained {
		return ErrTechniqueNotSustained
	}
	if !active {
		delete(s.ActiveSustained, techID)
		return nil
	}
	if usable, reason := CheckTechniqueEquipmentCompatibility(tech, equippedWeaponDiscipline); !usable {
		return fmt.Errorf("%w: %s", ErrTechniqueIncompatibleEquip, reason)
	}
	s.ActiveSustained[techID] = true
	return nil
}

type Catalog struct {
	Disciplines   [9]DisciplineMeta
	Seams         [9]SeamDef
	Nodes         []KnowledgeNode
	Techniques    map[TechniqueID]TechniqueDef
	nodesByID     map[NodeID]int
	unlockSources map[TechniqueID][]NodeID
}

func (c *Catalog) Node(id NodeID) (KnowledgeNode, bool) {
	if c == nil {
		return KnowledgeNode{}, false
	}
	idx, ok := c.nodesByID[id]
	if !ok {
		return KnowledgeNode{}, false
	}
	return c.Nodes[idx], true
}

func (c *Catalog) Technique(id TechniqueID) (TechniqueDef, bool) {
	if c == nil {
		return TechniqueDef{}, false
	}
	t, ok := c.Techniques[id]
	return t, ok
}

func (c *Catalog) UnlockSources(id TechniqueID) []NodeID {
	if c == nil {
		return nil
	}
	return slices.Clone(c.unlockSources[id])
}

func (c *Catalog) Validate() error {
	if c == nil {
		return ErrInvalidCatalog
	}
	c.nodesByID = make(map[NodeID]int, len(c.Nodes))
	c.unlockSources = make(map[TechniqueID][]NodeID)

	pureCount := make(map[DisciplineID]int, 9)
	pureStrata := make(map[DisciplineID]map[Stratum]int, 9)
	seamCount := make(map[SeamID]int, 9)
	seamStrata := make(map[SeamID]map[Stratum]int, 9)

	for i, node := range c.Nodes {
		if node.ID == "" {
			return fmt.Errorf("%w: empty node id", ErrInvalidCatalog)
		}
		if _, dup := c.nodesByID[node.ID]; dup {
			return fmt.Errorf("%w: duplicate node id %q", ErrInvalidCatalog, node.ID)
		}
		c.nodesByID[node.ID] = i

		for _, dID := range node.DisciplineIDs {
			if !IsValidDiscipline(dID) {
				return fmt.Errorf("%w: node %q references unknown discipline %q", ErrInvalidCatalog, node.ID, dID)
			}
		}

		switch len(node.DisciplineIDs) {
		case 1:
			dID := node.DisciplineIDs[0]
			pureCount[dID]++
			if pureStrata[dID] == nil {
				pureStrata[dID] = make(map[Stratum]int)
			}
			pureStrata[dID][node.Stratum]++
		case 2:
			seam, ok := FindSeam(node.DisciplineIDs[0], node.DisciplineIDs[1])
			if !ok {
				return fmt.Errorf("%w: node %q uses non-adjacent disciplines %v", ErrInvalidCatalog, node.ID, node.DisciplineIDs)
			}
			if node.SeamID != seam.ID {
				return fmt.Errorf("%w: node %q seam_id %q does not match %q", ErrInvalidCatalog, node.ID, node.SeamID, seam.ID)
			}
			seamCount[seam.ID]++
			if seamStrata[seam.ID] == nil {
				seamStrata[seam.ID] = make(map[Stratum]int)
			}
			seamStrata[seam.ID][node.Stratum]++
		default:
			return fmt.Errorf("%w: node %q must belong to 1 discipline or 1 adjacent seam", ErrInvalidCatalog, node.ID)
		}

		if !node.PendingDesign {
			if len(node.Requirements) != len(node.DisciplineIDs) {
				return fmt.Errorf("%w: node %q requirements must match discipline count", ErrInvalidCatalog, node.ID)
			}
			for _, req := range node.Requirements {
				if !IsValidDiscipline(req.DisciplineID) || req.MinProficiency > MaxProficiency {
					return fmt.Errorf("%w: node %q has invalid requirement %+v", ErrInvalidCatalog, node.ID, req)
				}
				if len(node.DisciplineIDs) == 2 && req.MinProficiency < 200 {
					return fmt.Errorf("%w: seam node %q requires >= 200 in both disciplines", ErrInvalidCatalog, node.ID)
				}
			}
		}

		for _, techID := range node.TechniqueIDs {
			if _, ok := c.Techniques[techID]; !ok {
				return fmt.Errorf("%w: node %q references unknown technique %q", ErrInvalidCatalog, node.ID, techID)
			}
			c.unlockSources[techID] = append(c.unlockSources[techID], node.ID)
		}
	}

	if len(c.Nodes) != 117 {
		return fmt.Errorf("%w: expected 117 nodes, got %d", ErrInvalidCatalog, len(c.Nodes))
	}

	for _, dID := range AllDisciplines() {
		if pureCount[dID] != 9 {
			return fmt.Errorf("%w: discipline %q has %d pure nodes, want 9", ErrInvalidCatalog, dID, pureCount[dID])
		}
		st := pureStrata[dID]
		if st[Novice] != 3 || st[Apprentice] != 2 || st[Adept] != 2 || st[Veteran] != 1 || st[Elite] != 1 {
			return fmt.Errorf("%w: discipline %q stratum distribution %v != 3/2/2/1/1", ErrInvalidCatalog, dID, st)
		}
	}

	for _, seam := range AllSeams() {
		if seamCount[seam.ID] != 4 {
			return fmt.Errorf("%w: seam %q has %d nodes, want 4", ErrInvalidCatalog, seam.ID, seamCount[seam.ID])
		}
		st := seamStrata[seam.ID]
		if st[Apprentice] != 2 || st[Adept] != 1 || st[Elite] != 1 {
			return fmt.Errorf("%w: seam %q stratum distribution %v != 2/1/1", ErrInvalidCatalog, seam.ID, st)
		}
	}

	for _, node := range c.Nodes {
		for _, pre := range node.PrerequisiteNodeIDs {
			if _, ok := c.nodesByID[pre]; !ok {
				return fmt.Errorf("%w: node %q references unknown prerequisite %q", ErrInvalidCatalog, node.ID, pre)
			}
		}
		for _, rel := range node.RelatedNodeIDs {
			if _, ok := c.nodesByID[rel]; !ok {
				return fmt.Errorf("%w: node %q references unknown related node %q", ErrInvalidCatalog, node.ID, rel)
			}
		}
	}

	return nil
}

func CanDiscoverNode(cat *Catalog, nodeID NodeID, disciplines Disciplines, discovered map[NodeID]bool) error {
	if !disciplines.IsValid() {
		return ErrInvalidProficiency
	}
	node, ok := cat.Node(nodeID)
	if !ok {
		return ErrNodeNotFound
	}
	if discovered[nodeID] {
		return ErrNodeAlreadyDiscovered
	}
	if node.PendingDesign {
		return ErrNodePendingDesign
	}
	for _, req := range node.Requirements {
		cur, err := disciplines.Get(req.DisciplineID)
		if err != nil {
			return err
		}
		if cur < req.MinProficiency {
			return ErrNodeRequirementsNotMet
		}
	}
	for _, preID := range node.PrerequisiteNodeIDs {
		if !discovered[preID] {
			return ErrNodePrerequisitesNotMet
		}
	}
	return nil
}

func CanDiscoverTechnique(
	cat *Catalog,
	techID TechniqueID,
	disciplines Disciplines,
	discoveredNodes map[NodeID]bool,
	discoveredTechniques map[TechniqueID]bool,
) error {
	if !disciplines.IsValid() {
		return ErrInvalidProficiency
	}
	tech, ok := cat.Technique(techID)
	if !ok {
		return ErrTechniqueNotFound
	}
	if discoveredTechniques[techID] {
		return ErrTechniqueAlreadyDiscovered
	}
	unlocked := false
	for _, sourceNodeID := range cat.unlockSources[techID] {
		if discoveredNodes[sourceNodeID] {
			unlocked = true
			break
		}
	}
	if !unlocked {
		return ErrTechniqueNotUnlocked
	}
	for _, req := range tech.Requirements {
		cur, err := disciplines.Get(req.DisciplineID)
		if err != nil {
			return err
		}
		if cur < req.MinProficiency {
			return ErrTechniqueRequirementsMet
		}
	}
	return nil
}

func ValidateLoadout(
	cat *Catalog,
	proposed []TechniqueID,
	disciplines Disciplines,
	discoveredTechniques map[TechniqueID]bool,
	atPlaceOfContemplation bool,
) error {
	if !atPlaceOfContemplation {
		return ErrNotAtPlaceOfContemplation
	}
	if !disciplines.IsValid() {
		return ErrInvalidProficiency
	}
	if len(proposed) > MaxEquippedTechniques {
		return ErrTooManyTechniques
	}
	capacity, err := disciplines.SpecializationCapacity()
	if err != nil {
		return err
	}

	seen := make(map[TechniqueID]bool, len(proposed))
	var globalUsed uint32
	allocUsed := make(map[DisciplineID]uint32)

	for _, techID := range proposed {
		if seen[techID] {
			return fmt.Errorf("%w: %s", ErrDuplicateTechnique, techID)
		}
		seen[techID] = true

		tech, ok := cat.Technique(techID)
		if !ok {
			return fmt.Errorf("%w: %s", ErrTechniqueNotFound, techID)
		}
		if !discoveredTechniques[techID] {
			return fmt.Errorf("%w: %s", ErrTechniqueNotDiscovered, techID)
		}
		for _, req := range tech.Requirements {
			cur, err := disciplines.Get(req.DisciplineID)
			if err != nil {
				return err
			}
			if cur < req.MinProficiency {
				return fmt.Errorf("%w: %s", ErrTechniqueRequirementsMet, techID)
			}
		}

		// Hybrid techniques charge GlobalCost exactly once.
		globalUsed += uint32(tech.GlobalCost)
		for _, alloc := range tech.Allocations {
			allocUsed[alloc.DisciplineID] += uint32(alloc.Amount)
		}
	}

	if globalUsed > uint32(capacity) {
		return fmt.Errorf("%w: %d > %d", ErrGlobalCapacityExceeded, globalUsed, capacity)
	}
	for dID, used := range allocUsed {
		cur, err := disciplines.Get(dID)
		if err != nil {
			return err
		}
		if used > uint32(cur) {
			return fmt.Errorf("%w: %s (%d > %d)", ErrDisciplineAllocExceeded, dID, used, cur)
		}
	}
	return nil
}

func CheckTechniqueEquipmentCompatibility(tech TechniqueDef, equippedWeaponDiscipline DisciplineID) (bool, string) {
	if len(tech.RequiredWeaponDisciplines) == 0 {
		return true, ""
	}
	if slices.Contains(tech.RequiredWeaponDisciplines, equippedWeaponDiscipline) {
		return true, ""
	}
	return false, fmt.Sprintf("Requires compatible weapon (%s)", tech.RequiredWeaponDisciplines[0])
}
