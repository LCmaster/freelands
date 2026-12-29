package progression

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

const MaxEquippedTechniques = 5

var (
	ErrTechniqueNotFound            = errors.New("progression: technique not found")
	ErrTechniqueAlreadyDiscovered   = errors.New("progression: technique already discovered")
	ErrTechniqueNotDiscovered       = errors.New("progression: technique not discovered")
	ErrTechniqueRequirementsMet     = errors.New("progression: technique proficiency requirements not met")
	ErrTechniquePrerequisitesNotMet = errors.New("progression: technique prerequisites not met")
	ErrTooManyTechniques            = errors.New("progression: cannot equip more than 5 techniques")
	ErrDuplicateTechnique           = errors.New("progression: duplicate technique in loadout")
	ErrGlobalCapacityExceeded       = errors.New("progression: global specialization capacity exceeded")
	ErrDisciplineAllocExceeded      = errors.New("progression: discipline specialization allocation exceeded")
	ErrNotAtPlaceOfContemplation    = errors.New("progression: must be at a Place of Contemplation to change loadout")
	ErrTechniqueNotEquipped         = errors.New("progression: technique is not equipped")
	ErrTechniqueNotSustained        = errors.New("progression: technique is not sustained")
	ErrTechniqueIncompatibleEquip   = errors.New("progression: technique is incompatible with current equipment")
	ErrInvalidCatalog               = errors.New("progression: invalid technique catalog")
)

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

type TechniqueEffectKind string

const (
	EffectWeaponStrike          TechniqueEffectKind = "weapon_strike"
	EffectSelfHeal              TechniqueEffectKind = "self_heal"
	EffectPassiveWeaponDamage   TechniqueEffectKind = "passive_weapon_damage"
	EffectSustainedStaminaRegen TechniqueEffectKind = "sustained_stamina_regen"
)

type TechniqueEffectDef struct {
	Kind                   TechniqueEffectKind `json:"kind"`
	DamageMultiplier       float64             `json:"damage_multiplier,omitempty"`
	BonusArmorPen          float64             `json:"bonus_armor_pen,omitempty"`
	HealAmount             int32               `json:"heal_amount,omitempty"`
	BonusDamagePercent     float64             `json:"bonus_damage_percent,omitempty"`
	StaminaRegenMultiplier float64             `json:"stamina_regen_multiplier,omitempty"`
	FocusUpkeepPerSec      float64             `json:"focus_upkeep_per_sec,omitempty"`
}

type QueuedTechnique struct {
	TechniqueID TechniqueID
	ExpiresAt   time.Time
}

type DisciplineRequirement struct {
	DisciplineID   DisciplineID `json:"discipline_id"`
	MinProficiency uint16       `json:"min_proficiency"`
}

type DisciplineAllocation struct {
	DisciplineID DisciplineID `json:"discipline_id"`
	Amount       uint16       `json:"amount"`
}

type TechniqueDef struct {
	ID                        TechniqueID             `json:"id"`
	Name                      string                  `json:"name"`
	ShortSummary              string                  `json:"short_summary,omitempty"`
	Description               string                  `json:"description"`
	Stratum                   Stratum                 `json:"stratum,omitempty"`
	SeamID                    SeamID                  `json:"seam_id,omitempty"`
	DisciplineIDs             []DisciplineID          `json:"discipline_ids,omitempty"`
	Requirements              []DisciplineRequirement `json:"discipline_requirements"`
	PrerequisiteTechniqueIDs  []TechniqueID           `json:"prerequisite_technique_ids,omitempty"`
	RelatedTechniqueIDs       []TechniqueID           `json:"related_technique_ids,omitempty"`
	Lifecycle                 TechniqueLifecycle      `json:"lifecycle"`
	Resource                  ResourceKind            `json:"resource"`
	ResourceCost              int32                   `json:"resource_cost,omitempty"`
	CooldownMs                int64                   `json:"cooldown_ms,omitempty"`
	GlobalCost                uint16                  `json:"global_cost"`
	Allocations               []DisciplineAllocation  `json:"discipline_allocations"`
	RequiredWeaponDisciplines []DisciplineID          `json:"required_weapon_disciplines,omitempty"`
	EffectSummary             string                  `json:"effect_summary,omitempty"`
	Effect                    *TechniqueEffectDef     `json:"effect,omitempty"`
	EffectDefined             bool                    `json:"effect_defined"`
}

// ActiveTechniqueEffect models an already-applied temporary effect whose lifecycle
// is independent of subsequent loadout changes.
type ActiveTechniqueEffect struct {
	TechniqueID TechniqueID `json:"technique_id"`
	RemainingMs int64       `json:"remaining_ms"`
}

// CharacterState stores a character's discovered techniques, equipped loadout,
// active sustained toggles, queued weapon strike, cooldowns, and independent temporary effects.
type CharacterState struct {
	DiscoveredTechniques map[TechniqueID]bool
	Loadout              []TechniqueID
	ActiveSustained      map[TechniqueID]bool
	ActiveEffects        []ActiveTechniqueEffect
	QueuedTechnique      *QueuedTechnique
	Cooldowns            map[TechniqueID]time.Time
}

func NewCharacterState() CharacterState {
	return CharacterState{
		DiscoveredTechniques: make(map[TechniqueID]bool),
		ActiveSustained:      make(map[TechniqueID]bool),
		Cooldowns:            make(map[TechniqueID]time.Time),
	}
}

func (s CharacterState) Clone() CharacterState {
	out := NewCharacterState()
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
	if s.QueuedTechnique != nil {
		q := *s.QueuedTechnique
		out.QueuedTechnique = &q
	}
	for id, readyAt := range s.Cooldowns {
		out.Cooldowns[id] = readyAt
	}
	return out
}

func (s *CharacterState) ensureMaps() {
	if s.DiscoveredTechniques == nil {
		s.DiscoveredTechniques = make(map[TechniqueID]bool)
	}
	if s.ActiveSustained == nil {
		s.ActiveSustained = make(map[TechniqueID]bool)
	}
	if s.Cooldowns == nil {
		s.Cooldowns = make(map[TechniqueID]time.Time)
	}
}

// TickActiveEffects decrements RemainingMs on all independent active temporary effects,
// removing any that reach <= 0. It returns true if at least one effect expired.
func (s *CharacterState) TickActiveEffects(dtMs int64) bool {
	if s == nil || dtMs <= 0 || len(s.ActiveEffects) == 0 {
		return false
	}
	write := 0
	expired := false
	for _, eff := range s.ActiveEffects {
		eff.RemainingMs -= dtMs
		if eff.RemainingMs > 0 {
			s.ActiveEffects[write] = eff
			write++
		} else {
			expired = true
		}
	}
	if expired {
		clear(s.ActiveEffects[write:])
		s.ActiveEffects = s.ActiveEffects[:write]
	}
	return expired
}

func (s *CharacterState) ApplyLoadout(proposed []TechniqueID) {
	s.ensureMaps()
	s.Loadout = slices.Clone(proposed)
	// Deactivate sustained toggles and clear queued weapon strikes for techniques removed from the loadout.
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
	if s.QueuedTechnique != nil && !equipped[s.QueuedTechnique.TechniqueID] {
		s.QueuedTechnique = nil
	}
}

// OnEquipmentChanged deactivates sustained techniques and clears queued weapon strikes
// that are no longer compatible with the equipped weapon discipline without altering Loadout
// or auto-reactivating anything.
func (s *CharacterState) OnEquipmentChanged(cat *Catalog, equippedWeaponDiscipline DisciplineID) []TechniqueID {
	if s == nil || cat == nil {
		return nil
	}
	if s.QueuedTechnique != nil {
		if tech, ok := cat.Technique(s.QueuedTechnique.TechniqueID); !ok {
			s.QueuedTechnique = nil
		} else if usable, _ := CheckTechniqueEquipmentCompatibility(tech, equippedWeaponDiscipline); !usable {
			s.QueuedTechnique = nil
		}
	}
	if len(s.ActiveSustained) == 0 {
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
	Disciplines [9]DisciplineMeta
	Seams       [9]SeamDef
	Techniques  map[TechniqueID]TechniqueDef
}

func (c *Catalog) Technique(id TechniqueID) (TechniqueDef, bool) {
	if c == nil {
		return TechniqueDef{}, false
	}
	t, ok := c.Techniques[id]
	return t, ok
}

func (c *Catalog) Validate() error {
	if c == nil {
		return ErrInvalidCatalog
	}
	for techID, tech := range c.Techniques {
		if tech.ID == "" || tech.ID != techID {
			return fmt.Errorf("%w: invalid technique map entry %q (id=%q)", ErrInvalidCatalog, techID, tech.ID)
		}
		for _, dID := range tech.DisciplineIDs {
			if !IsValidDiscipline(dID) {
				return fmt.Errorf("%w: technique %q references unknown discipline %q", ErrInvalidCatalog, techID, dID)
			}
		}
		switch len(tech.DisciplineIDs) {
		case 1:
			if tech.SeamID != "" {
				return fmt.Errorf("%w: pure technique %q must not specify seam_id %q", ErrInvalidCatalog, techID, tech.SeamID)
			}
		case 2:
			seam, ok := FindSeam(tech.DisciplineIDs[0], tech.DisciplineIDs[1])
			if !ok {
				return fmt.Errorf("%w: technique %q uses non-adjacent disciplines %v", ErrInvalidCatalog, techID, tech.DisciplineIDs)
			}
			if tech.SeamID != "" && tech.SeamID != seam.ID {
				return fmt.Errorf("%w: technique %q seam_id %q does not match %q", ErrInvalidCatalog, techID, tech.SeamID, seam.ID)
			}
			if tech.SeamID == "" {
				tech.SeamID = seam.ID
				c.Techniques[techID] = tech
			}
		default:
			return fmt.Errorf("%w: technique %q must belong to 1 discipline or 1 adjacent seam", ErrInvalidCatalog, techID)
		}

		for _, dID := range tech.RequiredWeaponDisciplines {
			if !IsValidDiscipline(dID) {
				return fmt.Errorf("%w: technique %q references unknown weapon discipline %q", ErrInvalidCatalog, techID, dID)
			}
		}
		for _, req := range tech.Requirements {
			if !IsValidDiscipline(req.DisciplineID) || req.MinProficiency > MaxProficiency {
				return fmt.Errorf("%w: technique %q has invalid requirement %+v", ErrInvalidCatalog, techID, req)
			}
			if len(tech.DisciplineIDs) == 2 && req.MinProficiency < 200 {
				return fmt.Errorf("%w: seam technique %q requires >= 200 in both disciplines", ErrInvalidCatalog, techID)
			}
		}
		for _, alloc := range tech.Allocations {
			if !IsValidDiscipline(alloc.DisciplineID) || alloc.Amount > MaxProficiency {
				return fmt.Errorf("%w: technique %q has invalid allocation %+v", ErrInvalidCatalog, techID, alloc)
			}
		}
		switch tech.Lifecycle {
		case LifecycleOneTime, LifecycleSustained, LifecyclePassive, LifecycleReactive:
		default:
			return fmt.Errorf("%w: technique %q has invalid lifecycle %q", ErrInvalidCatalog, techID, tech.Lifecycle)
		}
		switch tech.Resource {
		case ResourceNone, ResourceStamina, ResourceFocus:
		default:
			return fmt.Errorf("%w: technique %q has invalid resource %q", ErrInvalidCatalog, techID, tech.Resource)
		}
		if tech.ResourceCost < 0 {
			return fmt.Errorf("%w: technique %q has negative resource_cost %d", ErrInvalidCatalog, techID, tech.ResourceCost)
		}
		if tech.CooldownMs < 0 {
			return fmt.Errorf("%w: technique %q has negative cooldown_ms %d", ErrInvalidCatalog, techID, tech.CooldownMs)
		}
		if tech.Effect != nil {
			if err := validateTechniqueEffect(tech.ID, *tech.Effect); err != nil {
				return err
			}
		}
	}

	for techID, tech := range c.Techniques {
		for _, pre := range tech.PrerequisiteTechniqueIDs {
			if pre == techID {
				return fmt.Errorf("%w: technique %q cannot reference itself as a prerequisite", ErrInvalidCatalog, techID)
			}
			if _, ok := c.Techniques[pre]; !ok {
				return fmt.Errorf("%w: technique %q references unknown prerequisite %q", ErrInvalidCatalog, techID, pre)
			}
		}
		for _, rel := range tech.RelatedTechniqueIDs {
			if _, ok := c.Techniques[rel]; !ok {
				return fmt.Errorf("%w: technique %q references unknown related technique %q", ErrInvalidCatalog, techID, rel)
			}
		}
	}

	return nil
}

func validateTechniqueEffect(techID TechniqueID, eff TechniqueEffectDef) error {
	switch eff.Kind {
	case EffectWeaponStrike:
		if eff.DamageMultiplier <= 0 {
			return fmt.Errorf("%w: technique %q weapon_strike damage_multiplier must be > 0", ErrInvalidCatalog, techID)
		}
		if eff.BonusArmorPen < 0 || eff.BonusArmorPen > 1 {
			return fmt.Errorf("%w: technique %q weapon_strike bonus_armor_pen must be in [0, 1]", ErrInvalidCatalog, techID)
		}
	case EffectSelfHeal:
		if eff.HealAmount <= 0 {
			return fmt.Errorf("%w: technique %q self_heal heal_amount must be > 0", ErrInvalidCatalog, techID)
		}
	case EffectPassiveWeaponDamage:
		if eff.BonusDamagePercent <= 0 {
			return fmt.Errorf("%w: technique %q passive_weapon_damage bonus_damage_percent must be > 0", ErrInvalidCatalog, techID)
		}
	case EffectSustainedStaminaRegen:
		if eff.StaminaRegenMultiplier <= 0 {
			return fmt.Errorf("%w: technique %q sustained_stamina_regen stamina_regen_multiplier must be > 0", ErrInvalidCatalog, techID)
		}
		if eff.FocusUpkeepPerSec < 0 {
			return fmt.Errorf("%w: technique %q sustained_stamina_regen focus_upkeep_per_sec must be >= 0", ErrInvalidCatalog, techID)
		}
	default:
		return fmt.Errorf("%w: technique %q has invalid effect kind %q", ErrInvalidCatalog, techID, eff.Kind)
	}
	return nil
}

func techniqueCostMultiplier(tech TechniqueDef, disc Disciplines) float64 {
	if len(tech.DisciplineIDs) == 0 {
		return 1.0
	}
	best := 1.0
	for _, dID := range tech.DisciplineIDs {
		prof, err := disc.Get(dID)
		if err != nil {
			continue
		}
		var m float64 = 1.0
		switch tech.Resource {
		case ResourceStamina:
			switch dID {
			case DisciplineBlades:
				if v, err := BladesStaminaCostMultiplier(prof); err == nil {
					m = v
				}
			case DisciplineUnarmed:
				if v, err := UnarmedStaminaCostMultiplier(prof); err == nil {
					m = v
				}
			}
		case ResourceFocus:
			switch dID {
			case DisciplineArcana:
				if v, err := ArcanaFocusCostMultiplier(prof); err == nil {
					m = v
				}
			case DisciplineRestoration:
				if v, err := RestorationFocusCostMultiplier(prof); err == nil {
					m = v
				}
			}
		}
		if m < best {
			best = m
		}
	}
	return best
}

// EffectiveResourceCost returns a technique's resource cost after applying relevant
// discipline mastery reductions (minimum 1 when base cost is positive).
func EffectiveResourceCost(tech TechniqueDef, disc Disciplines) int32 {
	if tech.ResourceCost <= 0 {
		return 0
	}
	scaled := int32(math.Round(float64(tech.ResourceCost) * techniqueCostMultiplier(tech, disc)))
	if scaled < 1 {
		return 1
	}
	return scaled
}

// EffectiveFocusUpkeepPerSec returns a sustained technique's per-second Focus upkeep
// after applying relevant discipline mastery reductions.
func EffectiveFocusUpkeepPerSec(tech TechniqueDef, disc Disciplines) float64 {
	if tech.Effect == nil || tech.Effect.FocusUpkeepPerSec <= 0 {
		return 0
	}
	return tech.Effect.FocusUpkeepPerSec * techniqueCostMultiplier(tech, disc)
}

func CanDiscoverTechnique(
	cat *Catalog,
	techID TechniqueID,
	disciplines Disciplines,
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
	for _, req := range tech.Requirements {
		cur, err := disciplines.Get(req.DisciplineID)
		if err != nil {
			return err
		}
		if cur < req.MinProficiency {
			return ErrTechniqueRequirementsMet
		}
	}
	for _, preID := range tech.PrerequisiteTechniqueIDs {
		if !discoveredTechniques[preID] {
			return ErrTechniquePrerequisitesNotMet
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
