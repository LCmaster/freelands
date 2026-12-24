package systems

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/progression"
)

const (
	QueuedTechniqueTTL = 8 * time.Second
	StaminaRegenDelay  = 1500 * time.Millisecond
)

var (
	ErrTechniqueOnCooldown             = errors.New("technique is on cooldown")
	ErrTechniquePassiveNotUsable       = errors.New("passive techniques cannot be activated manually")
	ErrTechniqueReactiveNotImplemented = errors.New("reactive technique execution is not implemented")
	ErrTechniqueEffectUnavailable      = errors.New("technique effect is not implemented")
	ErrTechniqueInsufficientStam       = errors.New("insufficient stamina")
	ErrTechniqueInsufficientFocus      = errors.New("insufficient focus")
	ErrTechniqueAttackerDead           = errors.New("cannot use techniques while dead")
	ErrTechniqueProgressionMissing     = errors.New("progression state unavailable")
)

type TechniqueUseResult struct {
	TechniqueID    progression.TechniqueID
	Queued         bool
	Active         bool
	CooldownMs     int64
	RestoredHealth int32
}

type Technique struct {
	Now                  func() time.Time
	OnProgressionChanged func(s *stage.Stage, entityID stage.EntityID)
}

func NewTechnique() *Technique {
	return &Technique{Now: time.Now}
}

func (t *Technique) Name() string { return "technique" }

func (t *Technique) now() time.Time {
	if t != nil && t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Tick expires queued weapon strikes and decrements independent ActiveTechniqueEffect timers.
func (t *Technique) Tick(s *stage.Stage, dt float64) {
	if s == nil || s.ECS == nil {
		return
	}
	t.ExpireQueued(s, t.OnProgressionChanged)
	if dt <= 0 || math.IsNaN(dt) || math.IsInf(dt, 0) {
		return
	}
	dtMs := int64(math.Round(dt * 1000))
	if dtMs <= 0 {
		return
	}
	for _, p := range s.Players {
		if p == nil || p.EntityID == (stage.EntityID{}) {
			continue
		}
		progCmp, ok := stage.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
		if !ok || len(progCmp.State.ActiveEffects) == 0 {
			continue
		}
		expired := progCmp.State.TickActiveEffects(dtMs)
		p.Progression = progCmp.State.Clone()
		if expired && t.OnProgressionChanged != nil {
			t.OnProgressionChanged(s, p.EntityID)
		}
	}
}

// SetSustained validates and applies an authoritative sustained technique activation/deactivation.
// All checks run before any state mutation so failures never leave partial state behind.
// Cooldown is applied on activation only so players can always deactivate an active upkeep drain.
func (t *Technique) SetSustained(
	s *stage.Stage,
	p *stage.Player,
	cat *progression.Catalog,
	techID progression.TechniqueID,
	active bool,
) (TechniqueUseResult, error) {
	if s == nil || s.ECS == nil || p == nil || p.EntityID == (stage.EntityID{}) {
		return TechniqueUseResult{}, ErrTechniqueProgressionMissing
	}
	if health, ok := stage.Get[stage.HealthComponent](s.ECS, p.EntityID); !ok || health.IsDead() {
		return TechniqueUseResult{}, ErrTechniqueAttackerDead
	}
	if stage.Has[stage.DeathComponent](s.ECS, p.EntityID) {
		return TechniqueUseResult{}, ErrTechniqueAttackerDead
	}
	progCmp, ok := stage.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
	if !ok {
		return TechniqueUseResult{}, ErrTechniqueProgressionMissing
	}
	tech, ok := cat.Technique(techID)
	if !ok {
		return TechniqueUseResult{}, progression.ErrTechniqueNotFound
	}
	if !slices.Contains(progCmp.State.Loadout, techID) {
		return TechniqueUseResult{}, progression.ErrTechniqueNotEquipped
	}
	if tech.Lifecycle != progression.LifecycleSustained {
		return TechniqueUseResult{}, progression.ErrTechniqueNotSustained
	}
	if tech.Effect == nil {
		return TechniqueUseResult{}, ErrTechniqueEffectUnavailable
	}

	currentlyActive := progCmp.State.ActiveSustained[techID]
	if active == currentlyActive {
		return TechniqueUseResult{TechniqueID: techID, Active: active}, nil
	}

	now := t.now()
	weaponDisc := resolveWeaponProfile(s, p.EntityID).Discipline
	var disc progression.Disciplines
	if discCmp, ok := stage.Get[stage.DisciplinesComponent](s.ECS, p.EntityID); ok {
		disc = discCmp.Disciplines
	}
	var activationCost int32
	if active {
		if usable, reason := progression.CheckTechniqueEquipmentCompatibility(tech, weaponDisc); !usable {
			return TechniqueUseResult{}, fmt.Errorf("%w: %s", progression.ErrTechniqueIncompatibleEquip, reason)
		}
		if readyAt, onCD := progCmp.State.Cooldowns[techID]; onCD && now.Before(readyAt) {
			return TechniqueUseResult{}, ErrTechniqueOnCooldown
		}
		if tech.Effect.FocusUpkeepPerSec > 0 {
			if focus, ok := stage.Get[stage.FocusComponent](s.ECS, p.EntityID); !ok || focus.Current <= 0 {
				return TechniqueUseResult{}, ErrTechniqueInsufficientFocus
			}
		}
		if tech.ResourceCost > 0 {
			activationCost = progression.EffectiveResourceCost(tech, disc)
			switch tech.Resource {
			case progression.ResourceStamina:
				if stam, ok := stage.Get[stage.StaminaComponent](s.ECS, p.EntityID); !ok || stam.Current < activationCost {
					return TechniqueUseResult{}, ErrTechniqueInsufficientStam
				}
			case progression.ResourceFocus:
				if focus, ok := stage.Get[stage.FocusComponent](s.ECS, p.EntityID); !ok || focus.Current < activationCost {
					return TechniqueUseResult{}, ErrTechniqueInsufficientFocus
				}
			}
		}
	}

	if err := progCmp.State.ToggleSustained(cat, techID, active, weaponDisc); err != nil {
		return TechniqueUseResult{}, err
	}
	if active && activationCost > 0 {
		switch tech.Resource {
		case progression.ResourceStamina:
			if stam, ok := stage.Get[stage.StaminaComponent](s.ECS, p.EntityID); ok {
				stam.Current -= activationCost
				stam.RegenResumeAt = now.Add(StaminaRegenDelay)
				stam.RegenAccum = 0
				p.Stamina = *stam
			}
		case progression.ResourceFocus:
			if focus, ok := stage.Get[stage.FocusComponent](s.ECS, p.EntityID); ok {
				focus.Current -= activationCost
				p.Focus = *focus
			}
		}
	}
	var appliedCooldownMs int64
	if active && tech.CooldownMs > 0 {
		if progCmp.State.Cooldowns == nil {
			progCmp.State.Cooldowns = make(map[progression.TechniqueID]time.Time)
		}
		progCmp.State.Cooldowns[techID] = now.Add(time.Duration(tech.CooldownMs) * time.Millisecond)
		appliedCooldownMs = tech.CooldownMs
	}
	p.Progression = progCmp.State.Clone()
	return TechniqueUseResult{
		TechniqueID: techID,
		Active:      active,
		CooldownMs:  appliedCooldownMs,
	}, nil
}

func (t *Technique) Use(
	s *stage.Stage,
	p *stage.Player,
	cat *progression.Catalog,
	techID progression.TechniqueID,
) (TechniqueUseResult, error) {
	if s == nil || s.ECS == nil || p == nil || p.EntityID == (stage.EntityID{}) {
		return TechniqueUseResult{}, ErrTechniqueProgressionMissing
	}
	if health, ok := stage.Get[stage.HealthComponent](s.ECS, p.EntityID); !ok || health.IsDead() {
		return TechniqueUseResult{}, ErrTechniqueAttackerDead
	}
	if stage.Has[stage.DeathComponent](s.ECS, p.EntityID) {
		return TechniqueUseResult{}, ErrTechniqueAttackerDead
	}
	progCmp, ok := stage.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
	if !ok {
		return TechniqueUseResult{}, ErrTechniqueProgressionMissing
	}
	if !slices.Contains(progCmp.State.Loadout, techID) {
		return TechniqueUseResult{}, progression.ErrTechniqueNotEquipped
	}
	tech, ok := cat.Technique(techID)
	if !ok {
		return TechniqueUseResult{}, progression.ErrTechniqueNotFound
	}
	if tech.Lifecycle == progression.LifecyclePassive {
		return TechniqueUseResult{}, ErrTechniquePassiveNotUsable
	}
	if tech.Lifecycle == progression.LifecycleReactive {
		return TechniqueUseResult{}, ErrTechniqueReactiveNotImplemented
	}
	if tech.Effect == nil {
		return TechniqueUseResult{}, ErrTechniqueEffectUnavailable
	}

	now := t.now()
	weaponDisc := resolveWeaponProfile(s, p.EntityID).Discipline

	if tech.Lifecycle == progression.LifecycleSustained {
		return t.SetSustained(s, p, cat, techID, !progCmp.State.ActiveSustained[techID])
	}

	if usable, reason := progression.CheckTechniqueEquipmentCompatibility(tech, weaponDisc); !usable {
		return TechniqueUseResult{}, fmt.Errorf("%w: %s", progression.ErrTechniqueIncompatibleEquip, reason)
	}
	if readyAt, onCD := progCmp.State.Cooldowns[techID]; onCD && now.Before(readyAt) {
		return TechniqueUseResult{}, ErrTechniqueOnCooldown
	}

	var disc progression.Disciplines
	if discCmp, ok := stage.Get[stage.DisciplinesComponent](s.ECS, p.EntityID); ok {
		disc = discCmp.Disciplines
	}

	switch tech.Effect.Kind {
	case progression.EffectWeaponStrike:
		// Toggle off if the same weapon technique is already queued and still active.
		if progCmp.State.QueuedTechnique != nil &&
			progCmp.State.QueuedTechnique.TechniqueID == techID &&
			now.Before(progCmp.State.QueuedTechnique.ExpiresAt) {
			progCmp.State.QueuedTechnique = nil
			p.Progression = progCmp.State.Clone()
			return TechniqueUseResult{TechniqueID: techID, Queued: false}, nil
		}
		progCmp.State.QueuedTechnique = &progression.QueuedTechnique{
			TechniqueID: techID,
			ExpiresAt:   now.Add(QueuedTechniqueTTL),
		}
		p.Progression = progCmp.State.Clone()
		return TechniqueUseResult{TechniqueID: techID, Queued: true}, nil

	case progression.EffectSelfHeal:
		cost := progression.EffectiveResourceCost(tech, disc)
		focus, hasFocus := stage.Get[stage.FocusComponent](s.ECS, p.EntityID)
		if !hasFocus || focus.Current < cost {
			return TechniqueUseResult{}, ErrTechniqueInsufficientFocus
		}
		focus.Current -= cost
		p.Focus = *focus

		var acuity int32 = 10
		if attr, ok := stage.Get[stage.AttributesComponent](s.ECS, p.EntityID); ok {
			acuity = attr.Acuity
		}
		restorationBonus, _ := progression.RestorationHealingPotencyBonus(disc.Restoration)
		healAmount := int32(math.Round(float64(tech.Effect.HealAmount) * progression.AcuityPotencyMultiplier(acuity, restorationBonus)))
		if healAmount < 1 {
			healAmount = 1
		}

		health, _ := stage.Get[stage.HealthComponent](s.ECS, p.EntityID)
		prev := health.Current
		next := prev + healAmount
		if next > health.Maximum {
			next = health.Maximum
		}
		restored := next - prev
		health.Current = next
		p.Health = *health

		if tech.CooldownMs > 0 {
			if progCmp.State.Cooldowns == nil {
				progCmp.State.Cooldowns = make(map[progression.TechniqueID]time.Time)
			}
			progCmp.State.Cooldowns[techID] = now.Add(time.Duration(tech.CooldownMs) * time.Millisecond)
		}
		p.Progression = progCmp.State.Clone()
		return TechniqueUseResult{
			TechniqueID:    techID,
			CooldownMs:     tech.CooldownMs,
			RestoredHealth: restored,
		}, nil

	default:
		return TechniqueUseResult{}, ErrTechniqueEffectUnavailable
	}
}

// ConsumeQueuedWeaponStrike validates and consumes the attacker's queued weapon strike
// when an auto-attack swing fires. On failure (insufficient stamina, incompatible weapon,
// or cooldown), it clears the queue and returns failReason so the caller falls back cleanly
// to a normal basic auto-attack.
func (t *Technique) ConsumeQueuedWeaponStrike(
	s *stage.Stage,
	attackerID stage.EntityID,
	cat *progression.Catalog,
	weaponDisc progression.DisciplineID,
) (damageMult, bonusArmorPen float64, consumed bool, failTechID progression.TechniqueID, failReason string) {
	damageMult = 1.0
	if s == nil || s.ECS == nil || cat == nil {
		return damageMult, 0, false, "", ""
	}
	progCmp, ok := stage.Get[stage.ProgressionComponent](s.ECS, attackerID)
	if !ok || progCmp.State.QueuedTechnique == nil {
		return damageMult, 0, false, "", ""
	}
	q := *progCmp.State.QueuedTechnique
	progCmp.State.QueuedTechnique = nil
	syncPlayerProgression(s, attackerID, progCmp)

	now := t.now()
	if !now.Before(q.ExpiresAt) {
		return damageMult, 0, false, "", ""
	}
	tech, ok := cat.Technique(q.TechniqueID)
	if !ok || tech.Effect == nil || tech.Effect.Kind != progression.EffectWeaponStrike {
		return damageMult, 0, false, q.TechniqueID, "Technique is no longer available."
	}
	if !slices.Contains(progCmp.State.Loadout, q.TechniqueID) {
		return damageMult, 0, false, q.TechniqueID, "Technique is no longer equipped."
	}
	if usable, reason := progression.CheckTechniqueEquipmentCompatibility(tech, weaponDisc); !usable {
		return damageMult, 0, false, q.TechniqueID, reason
	}
	if readyAt, onCD := progCmp.State.Cooldowns[q.TechniqueID]; onCD && now.Before(readyAt) {
		return damageMult, 0, false, q.TechniqueID, "Technique is on cooldown."
	}

	var disc progression.Disciplines
	if discCmp, ok := stage.Get[stage.DisciplinesComponent](s.ECS, attackerID); ok {
		disc = discCmp.Disciplines
	}
	cost := progression.EffectiveResourceCost(tech, disc)
	if cost > 0 {
		stamina, hasStam := stage.Get[stage.StaminaComponent](s.ECS, attackerID)
		if !hasStam || stamina.Current < cost {
			return damageMult, 0, false, q.TechniqueID, fmt.Sprintf("%s cancelled: not enough Stamina (%d needed).", tech.Name, cost)
		}
		stamina.Current -= cost
		stamina.RegenResumeAt = now.Add(StaminaRegenDelay)
		stamina.RegenAccum = 0
		syncPlayerStamina(s, attackerID, *stamina)
	}

	if tech.CooldownMs > 0 {
		if progCmp.State.Cooldowns == nil {
			progCmp.State.Cooldowns = make(map[progression.TechniqueID]time.Time)
		}
		progCmp.State.Cooldowns[q.TechniqueID] = now.Add(time.Duration(tech.CooldownMs) * time.Millisecond)
		syncPlayerProgression(s, attackerID, progCmp)
	}

	return tech.Effect.DamageMultiplier, tech.Effect.BonusArmorPen, true, "", ""
}

// ClearQueued removes any pending weapon strike technique on attackerID and returns true
// if a queued technique was actually cleared.
func (t *Technique) ClearQueued(s *stage.Stage, attackerID stage.EntityID) bool {
	if s == nil || s.ECS == nil {
		return false
	}
	progCmp, ok := stage.Get[stage.ProgressionComponent](s.ECS, attackerID)
	if !ok || progCmp.State.QueuedTechnique == nil {
		return false
	}
	progCmp.State.QueuedTechnique = nil
	syncPlayerProgression(s, attackerID, progCmp)
	return true
}

// ExpireQueued clears any expired queued weapon strike techniques on players in the stage.
func (t *Technique) ExpireQueued(s *stage.Stage, onExpired func(s *stage.Stage, entityID stage.EntityID)) {
	if s == nil || s.ECS == nil {
		return
	}
	now := t.now()
	for _, p := range s.Players {
		if p == nil || p.EntityID == (stage.EntityID{}) {
			continue
		}
		progCmp, ok := stage.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
		if !ok || progCmp.State.QueuedTechnique == nil {
			continue
		}
		if !now.Before(progCmp.State.QueuedTechnique.ExpiresAt) {
			progCmp.State.QueuedTechnique = nil
			p.Progression = progCmp.State.Clone()
			if onExpired != nil {
				onExpired(s, p.EntityID)
			}
		}
	}
}

// PassiveWeaponDamageBonus sums bonus weapon damage percentages from compatible equipped
// passive techniques (e.g. Blades Edge Alignment).
func PassiveWeaponDamageBonus(
	s *stage.Stage,
	attackerID stage.EntityID,
	cat *progression.Catalog,
	weaponDisc progression.DisciplineID,
) float64 {
	if s == nil || s.ECS == nil || cat == nil {
		return 0
	}
	progCmp, ok := stage.Get[stage.ProgressionComponent](s.ECS, attackerID)
	if !ok || len(progCmp.State.Loadout) == 0 {
		return 0
	}
	var total float64
	for _, techID := range progCmp.State.Loadout {
		tech, ok := cat.Technique(techID)
		if !ok || tech.Lifecycle != progression.LifecyclePassive || tech.Effect == nil {
			continue
		}
		if tech.Effect.Kind != progression.EffectPassiveWeaponDamage {
			continue
		}
		if usable, _ := progression.CheckTechniqueEquipmentCompatibility(tech, weaponDisc); usable {
			total += tech.Effect.BonusDamagePercent
		}
	}
	return total
}

func syncPlayerProgression(s *stage.Stage, entityID stage.EntityID, progCmp *stage.ProgressionComponent) {
	for _, p := range s.Players {
		if p != nil && p.EntityID == entityID {
			p.Progression = progCmp.State.Clone()
			return
		}
	}
}

func syncPlayerStamina(s *stage.Stage, entityID stage.EntityID, stamina stage.StaminaComponent) {
	for _, p := range s.Players {
		if p != nil && p.EntityID == entityID {
			p.Stamina = stamina
			return
		}
	}
}
