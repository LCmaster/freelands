package systems

import (
	"fmt"
	"math"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

const (
	defaultAttackCooldown = time.Second
	defaultChaseRadius    = int32(10)
	defaultAttackRange    = 2.5
	defaultAttackDamage   = 5.0
)

var attackQuery = stage.NewQuery(
	stage.Comp[stage.AttackComponent](),
	stage.Comp[stage.TargetComponent](),
).Without(
	stage.Comp[stage.DeathComponent](),
)

var targetQuery = stage.NewQuery(
	stage.Comp[stage.TargetComponent](),
)

type Attack struct {
	// Optional finalized Unarmed base damage endpoints.
	// While unset (<= 0), Unarmed falls back to unarmedProfile.BaseDamage.
	UnarmedNoviceBase         float64
	UnarmedEliteBase          float64
	Catalog                   *progression.Catalog
	TechniqueSys              *Technique
	OnQueuedTechniqueConsumed func(s *stage.Stage, attackerID stage.EntityID)
	OnQueuedTechniqueFailed   func(s *stage.Stage, attackerID stage.EntityID, techID progression.TechniqueID, reason string)
}

func NewAttack() *Attack { return &Attack{} }

func (s *Attack) Name() string { return "attack" }

func stopAttack(s *stage.Stage, attackerID, targetID stage.EntityID, clearPath bool) {
	stage.Remove[stage.TargetComponent](s.ECS, attackerID)
	stage.Remove[stage.AttackComponent](s.ECS, attackerID)
	if clearPath {
		if mc, ok := stage.Get[stage.MovementComponent](s.ECS, attackerID); ok {
			mc.Path = nil
			mc.NextWaypoint = 0
		}
	}
	if s.Events != nil {
		s.Events.Emit(stage.AttackStoppedEvent{StageID: s.ID, SourceID: attackerID, TargetID: targetID})
	}
}

func (a *Attack) stopAttack(s *stage.Stage, attackerID, targetID stage.EntityID, clearPath bool) {
	if a != nil && a.TechniqueSys != nil && a.TechniqueSys.ClearQueued(s, attackerID) {
		if a.OnQueuedTechniqueConsumed != nil {
			a.OnQueuedTechniqueConsumed(s, attackerID)
		}
	}
	stopAttack(s, attackerID, targetID, clearPath)
}

func (a *Attack) Stop(s *stage.Stage, attackerID stage.EntityID) {
	if s == nil || s.ECS == nil {
		return
	}
	if !stage.Has[stage.AttackComponent](s.ECS, attackerID) {
		return
	}
	targetID := uuid.Nil
	if targetCmp, ok := stage.Get[stage.TargetComponent](s.ECS, attackerID); ok {
		targetID = targetCmp.TargetID
	}
	a.stopAttack(s, attackerID, targetID, false)
}

func (a *Attack) ClearTarget(s *stage.Stage, targetID stage.EntityID) []stage.EntityID {
	if s == nil || s.ECS == nil || targetID == uuid.Nil {
		return nil
	}

	var matching []stage.EntityID
	for attackerID := range targetQuery.Iter(s.ECS) {
		if targetCmp, ok := stage.Get[stage.TargetComponent](s.ECS, attackerID); ok && targetCmp.TargetID == targetID {
			matching = append(matching, attackerID)
		}
	}

	var stopped []stage.EntityID
	for _, attackerID := range matching {
		wasAttacking := stage.Has[stage.AttackComponent](s.ECS, attackerID)
		stage.Remove[stage.TargetComponent](s.ECS, attackerID)
		stage.Remove[stage.AttackComponent](s.ECS, attackerID)
		if mc, ok := stage.Get[stage.MovementComponent](s.ECS, attackerID); ok {
			mc.Path = nil
			mc.NextWaypoint = 0
		}
		if wasAttacking {
			stopped = append(stopped, attackerID)
		}
	}
	return stopped
}

func (a *Attack) Tick(s *stage.Stage, dt float64) {
	if s == nil || s.ECS == nil {
		return
	}

	// Find entities with TargetComponent and AttackComponent.
	for attackerID := range attackQuery.Iter(s.ECS) {
		// Validate their current targets.
		attackerTransform, ok := stage.Get[stage.Transform](s.ECS, attackerID)
		if !ok {
			continue
		}

		targetCmp, _ := stage.Get[stage.TargetComponent](s.ECS, attackerID)
		attackCmp, _ := stage.Get[stage.AttackComponent](s.ECS, attackerID)
		targetID := targetCmp.TargetID
		if _, ok := stage.Get[stage.AttackableComponent](s.ECS, targetID); !ok {
			a.stopAttack(s, attackerID, targetID, true)
			continue
		}
		if _, ok := stage.Get[stage.DeathComponent](s.ECS, targetID); ok {
			a.stopAttack(s, attackerID, targetID, true)
			continue
		}
		targetTransform, ok := stage.Get[stage.Transform](s.ECS, targetID)
		if !ok {
			a.stopAttack(s, attackerID, targetID, true)
			continue
		}

		attackRange := attackCmp.Range
		if attackRange <= 0 {
			attackRange = defaultAttackRange
		}

		dx := targetTransform.Position.X - attackerTransform.Position.X
		dz := targetTransform.Position.Z - attackerTransform.Position.Z
		dy := math.Abs(targetTransform.Position.Y - attackerTransform.Position.Y)

		// Check attack range (horizontal + vertical).
		if dx*dx+dz*dz > attackRange*attackRange || dy > stage.MaxInteractElevationDelta {
			if attackCmp.ChaseRadius <= 0 {
				a.stopAttack(s, attackerID, targetID, true)
				continue
			}

			cdx := targetTransform.Position.X - attackCmp.LastAttackPosition.X
			cdz := targetTransform.Position.Z - attackCmp.LastAttackPosition.Z
			chaseR := float64(attackCmp.ChaseRadius)
			if cdx*cdx+cdz*cdz > chaseR*chaseR {
				a.stopAttack(s, attackerID, targetID, true)
				continue
			}

			mc, hasMove := stage.Get[stage.MovementComponent](s.ECS, attackerID)
			if !hasMove || mc.Speed <= 0 {
				a.stopAttack(s, attackerID, targetID, true)
				continue
			}

			if s.NavGrid != nil {
				needRepath := len(mc.Waypoints) == 0
				if !needRepath {
					lastWP := mc.Waypoints[len(mc.Waypoints)-1].Pos
					if math.Hypot(lastWP.X-targetTransform.Position.X, lastWP.Z-targetTransform.Position.Z) > 0.5 ||
						math.Abs(lastWP.Y-targetTransform.Position.Y) > 0.75 {
						needRepath = true
					}
				}
				if needRepath {
					surfID := resolveEntitySurface(s, attackerID, attackerTransform.Position)
					ty := targetTransform.Position.Y
					if wps, err := s.NavGrid.FindPath(attackerTransform.Position, surfID, targetTransform.Position.X, targetTransform.Position.Z, &ty); err == nil {
						mc.Path = nil
						mc.Waypoints = wps
						mc.NextWaypoint = 0
					} else {
						a.stopAttack(s, attackerID, targetID, true)
					}
				}
				continue
			}

			dest := s.ClampPosition(stage.Vec3{
				X: targetTransform.Position.X,
				Y: attackerTransform.Position.Y,
				Z: targetTransform.Position.Z,
			})
			mc.Waypoints = nil
			mc.Path = []stage.Vec3{dest}
			mc.NextWaypoint = 0
			continue
		}

		// Stop chasing once back inside melee range and face the target.
		if mc, ok := stage.Get[stage.MovementComponent](s.ECS, attackerID); ok && (len(mc.Path) > 0 || len(mc.Waypoints) > 0) {
			mc.Path = nil
			mc.Waypoints = nil
			mc.NextWaypoint = 0
		}
		attackerTransform.LookAt(targetTransform.Position)

		// Check cooldown.
		now := time.Now()
		var lastAttackedAt time.Time
		if cd, ok := stage.Get[stage.AttackCooldownComponent](s.ECS, attackerID); ok {
			lastAttackedAt = cd.LastAttackedAt
		}
		if now.After(lastAttackedAt.Add(attackCmp.Cooldown)) {
			dmg := attackCmp.Damage
			if dmg <= 0 {
				dmg = defaultAttackDamage
			}
			armorPen := attackCmp.ArmorPenetration
			if a != nil && a.TechniqueSys != nil && a.Catalog != nil {
				damageMult, bonusPen, consumed, failTechID, failReason := a.TechniqueSys.ConsumeQueuedWeaponStrike(
					s, attackerID, a.Catalog, attackCmp.WeaponDiscipline,
				)
				if consumed {
					dmg *= damageMult
					armorPen = math.Min(1.0, armorPen+bonusPen)
					if a.OnQueuedTechniqueConsumed != nil {
						a.OnQueuedTechniqueConsumed(s, attackerID)
					}
				} else if failReason != "" && a.OnQueuedTechniqueFailed != nil {
					a.OnQueuedTechniqueFailed(s, attackerID, failTechID, failReason)
				}
			}
			// Execute attacks.
			if s.Events != nil {
				s.Events.Emit(stage.DamageEvent{
					ActionID:         uuid.New(),
					StageID:          s.ID,
					Target:           targetID,
					Source:           attackerID,
					RawAmount:        dmg,
					ArmorPenetration: armorPen,
					WeaponDiscipline: attackCmp.WeaponDiscipline,
					FromAttack:       true,
				})
			}
			stage.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: now})
			attackCmp.LastAttackPosition = attackerTransform.Position
		}
	}
}

func resolveAttackStats(s *stage.Stage, attackerID stage.EntityID) (cooldown time.Duration, attackRange, damage float64) {
	var zero Attack
	cooldown, attackRange, damage, _, _ = zero.resolveAttackStats(s, attackerID)
	return cooldown, attackRange, damage
}

func (a *Attack) resolveAttackStats(s *stage.Stage, attackerID stage.EntityID) (cooldown time.Duration, attackRange, damage, armorPen float64, weaponDisc progression.DisciplineID) {
	if ident, ok := stage.Get[stage.IdentityComponent](s.ECS, attackerID); ok && ident.Kind == stage.EntityPlayer {
		profile := resolveWeaponProfile(s, attackerID)
		cooldown = profile.AttackInterval
		attackRange = profile.AttackRange
		baseDamage := profile.BaseDamage
		weaponDisc = profile.Discipline

		var prof uint16
		var hasDisc bool
		if discCmp, ok := stage.Get[stage.DisciplinesComponent](s.ECS, attackerID); ok && weaponDisc != "" {
			if v, err := discCmp.Disciplines.Get(weaponDisc); err == nil {
				prof = v
				hasDisc = true
			}
		}

		// Unarmed mastery scales base damage directly when finalized endpoints are configured;
		// Might is applied afterward.
		if weaponDisc == progression.DisciplineUnarmed && hasDisc && a != nil && a.UnarmedNoviceBase > 0 && a.UnarmedEliteBase >= a.UnarmedNoviceBase {
			if scaled, err := progression.UnarmedBaseDamage(prof, a.UnarmedNoviceBase, a.UnarmedEliteBase); err == nil {
				baseDamage = scaled
			}
		}

		var disciplineDmgBonus float64
		if hasDisc {
			switch weaponDisc {
			case progression.DisciplineHeavyArms:
				disciplineDmgBonus, _ = progression.HeavyArmsDamageBonus(prof)
				armorPen, _ = progression.HeavyArmsArmorPenetration(prof)
			case progression.DisciplineBlades:
				disciplineDmgBonus, _ = progression.BladesDamageBonus(prof)
			case progression.DisciplineMarksmanship:
				disciplineDmgBonus, _ = progression.MarksmanshipDamageBonus(prof)
			}
		}

		var passiveDmgBonus float64
		if a != nil && a.Catalog != nil {
			passiveDmgBonus = PassiveWeaponDamageBonus(s, attackerID, a.Catalog, weaponDisc)
		}

		attr, hasAttr := stage.Get[stage.AttributesComponent](s.ECS, attackerID)
		if weaponDisc == progression.DisciplineUnarmed {
			// Might applies after proficiency-scaled unarmed base damage; compatible passive bonuses stack cleanly.
			// Unarmed never inherits Heavy Arms/Blades/Marksmanship mastery or armor penetration.
			mightMult := 1.0
			if hasAttr {
				mightMult = character.WeaponDamageMultiplier(attr.Might, profile.MightScaling)
			}
			damage = baseDamage * mightMult * (1.0 + passiveDmgBonus)
		} else {
			// Heavy Arms, Blades, and Marksmanship damage masteries stack additively with Might.
			totalBonus := disciplineDmgBonus + passiveDmgBonus
			if hasAttr {
				damage = baseDamage * progression.PhysicalWeaponDamageMultiplier(attr.Might, profile.MightScaling, totalBonus)
			} else {
				damage = baseDamage * (1.0 + totalBonus)
			}
		}
		if hasAttr {
			if speedMult := character.ActionSpeedMultiplier(attr.Quickness); speedMult > 0 {
				scaled := time.Duration(math.Round(float64(profile.AttackInterval) / speedMult))
				if scaled > 0 {
					cooldown = scaled
				}
			}
		}
		return cooldown, attackRange, damage, armorPen, weaponDisc
	}

	cooldown = defaultAttackCooldown
	attackRange = defaultAttackRange
	damage = defaultAttackDamage
	if stats, ok := stage.Get[stage.AttackStatsComponent](s.ECS, attackerID); ok {
		if stats.Cooldown > 0 {
			cooldown = time.Duration(stats.Cooldown)
		}
		if stats.Range > 0 {
			attackRange = stats.Range
		}
		if stats.Damage > 0 {
			damage = stats.Damage
		}
	}
	return cooldown, attackRange, damage, 0, ""
}

// RefreshActiveAttackStats recalculates an attacker's active AttackComponent stats
// (e.g. after equipping/unequipping a weapon or gaining proficiency) while keeping AttackCooldownComponent intact.
func (a *Attack) RefreshActiveAttackStats(s *stage.Stage, attackerID stage.EntityID) {
	if s == nil || s.ECS == nil {
		return
	}
	attackCmp, ok := stage.Get[stage.AttackComponent](s.ECS, attackerID)
	if !ok {
		return
	}
	cooldown, attackRange, damage, armorPen, weaponDisc := a.resolveAttackStats(s, attackerID)
	attackCmp.Cooldown = cooldown
	attackCmp.Range = attackRange
	attackCmp.Damage = damage
	attackCmp.ArmorPenetration = armorPen
	attackCmp.WeaponDiscipline = weaponDisc
}

func (a *Attack) Attack(s *stage.Stage, attackerID, targetID stage.EntityID) error {
	if s == nil || s.ECS == nil {
		return fmt.Errorf("stage is nil")
	}
	if attackerID == uuid.Nil || targetID == uuid.Nil || attackerID == targetID {
		return fmt.Errorf("invalid attacker or target entity")
	}
	if !s.ECS.HasEntity(attackerID) {
		return fmt.Errorf("attacker entity %s not found", attackerID)
	}
	if !s.ECS.HasEntity(targetID) {
		return fmt.Errorf("target entity %s not found", targetID)
	}
	if _, ok := stage.Get[stage.DeathComponent](s.ECS, attackerID); ok {
		return fmt.Errorf("attacker %s is dead", attackerID)
	}

	if _, ok := stage.Get[stage.AttackableComponent](s.ECS, targetID); !ok {
		return fmt.Errorf("entity %s is not attackable", targetID)
	}

	if _, ok := stage.Get[stage.DeathComponent](s.ECS, targetID); ok {
		return fmt.Errorf("entity %s is dead", targetID)
	}

	interactableCmp, ok := stage.Get[stage.InteractableComponent](s.ECS, targetID)
	if !ok {
		return fmt.Errorf("entity %s is not interactable", targetID)
	}
	if interactableCmp.Action != stage.ActionTargetAttack {
		return fmt.Errorf("entity %s does not support %s", targetID, stage.ActionTargetAttack)
	}

	attackerTransform, ok := stage.Get[stage.Transform](s.ECS, attackerID)
	if !ok {
		return fmt.Errorf("attacker entity %s has no transform", attackerID)
	}

	targetTransform, ok := stage.Get[stage.Transform](s.ECS, targetID)
	if !ok {
		return fmt.Errorf("target entity %s has no transform", targetID)
	}

	dx := targetTransform.Position.X - attackerTransform.Position.X
	dz := targetTransform.Position.Z - attackerTransform.Position.Z

	if dx*dx+dz*dz > interactableCmp.Range*interactableCmp.Range ||
		math.Abs(targetTransform.Position.Y-attackerTransform.Position.Y) > stage.MaxInteractElevationDelta {
		return fmt.Errorf("target entity %s is out of interaction range", targetID)
	}

	cooldown, attackRange, damage, armorPen, weaponDisc := a.resolveAttackStats(s, attackerID)

	if attackCmp, ok := stage.Get[stage.AttackComponent](s.ECS, attackerID); ok {
		if targetCmp, ok := stage.Get[stage.TargetComponent](s.ECS, attackerID); ok && targetCmp.TargetID != targetID {
			oldTargetID := targetCmp.TargetID
			if s.Events != nil {
				s.Events.Emit(stage.AttackStoppedEvent{
					StageID:  s.ID,
					SourceID: attackerID,
					TargetID: oldTargetID,
				})
			}
			stage.Set(s.ECS, attackerID, stage.TargetComponent{TargetID: targetID})
			attackCmp.LastAttackPosition = attackerTransform.Position
			attackCmp.Cooldown = cooldown
			attackCmp.Range = attackRange
			attackCmp.Damage = damage
			attackCmp.ArmorPenetration = armorPen
			attackCmp.WeaponDiscipline = weaponDisc
			if s.Events != nil {
				s.Events.Emit(stage.AttackStartedEvent{
					StageID:  s.ID,
					SourceID: attackerID,
					TargetID: targetID,
				})
			}
			return nil
		}
		return fmt.Errorf("you are already attacking entity %s", targetID)
	}

	stage.Set(s.ECS, attackerID, stage.TargetComponent{TargetID: targetID})
	stage.Set(s.ECS, attackerID, stage.AttackComponent{
		Cooldown:           cooldown,
		ChaseRadius:        defaultChaseRadius,
		LastAttackPosition: attackerTransform.Position,
		Range:              attackRange,
		Damage:             damage,
		ArmorPenetration:   armorPen,
		WeaponDiscipline:   weaponDisc,
	})

	if s.Events != nil {
		s.Events.Emit(stage.AttackStartedEvent{
			StageID:  s.ID,
			SourceID: attackerID,
			TargetID: targetID,
		})
	}
	return nil
}

func (a *Attack) Engage(s *stage.Stage, attackerID, targetID stage.EntityID) error {
	if s == nil || s.ECS == nil {
		return fmt.Errorf("stage is nil")
	}
	if attackerID == uuid.Nil || targetID == uuid.Nil || attackerID == targetID {
		return fmt.Errorf("invalid attacker or target entity")
	}
	if _, ok := stage.Get[stage.DeathComponent](s.ECS, attackerID); ok {
		return fmt.Errorf("attacker %s is dead", attackerID)
	}
	attackerTransform, ok := stage.Get[stage.Transform](s.ECS, attackerID)
	if !ok {
		return fmt.Errorf("attacker entity %s has no transform", attackerID)
	}
	if _, ok := stage.Get[stage.AttackableComponent](s.ECS, targetID); !ok {
		return fmt.Errorf("entity %s is not attackable", targetID)
	}
	if _, ok := stage.Get[stage.DeathComponent](s.ECS, targetID); ok {
		return fmt.Errorf("entity %s is dead", targetID)
	}
	if _, ok := stage.Get[stage.Transform](s.ECS, targetID); !ok {
		return fmt.Errorf("target entity %s has no transform", targetID)
	}

	if stage.Has[stage.AttackComponent](s.ECS, attackerID) {
		return nil
	}

	if mc, ok := stage.Get[stage.MovementComponent](s.ECS, attackerID); ok {
		mc.Path = nil
		mc.Waypoints = nil
		mc.NextWaypoint = 0
	}

	cooldown, attackRange, damage, armorPen, weaponDisc := a.resolveAttackStats(s, attackerID)
	chaseRadius := defaultChaseRadius
	if behavior, ok := stage.Get[stage.AIBehaviorComponent](s.ECS, attackerID); ok && behavior.LeashRange > 0 {
		// Use 2*LeashRange so rolling LastAttackPosition does not break chase before AI leash checks SpawnOrigin.
		chaseRadius = int32(math.Ceil(behavior.LeashRange * 2))
	}

	now := time.Now()
	if cd, ok := stage.Get[stage.AttackCooldownComponent](s.ECS, attackerID); !ok || now.After(cd.LastAttackedAt) {
		stage.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: now})
	}

	stage.Set(s.ECS, attackerID, stage.TargetComponent{TargetID: targetID})
	stage.Set(s.ECS, attackerID, stage.AttackComponent{
		Cooldown:           cooldown,
		ChaseRadius:        chaseRadius,
		LastAttackPosition: attackerTransform.Position,
		Range:              attackRange,
		Damage:             damage,
		ArmorPenetration:   armorPen,
		WeaponDiscipline:   weaponDisc,
	})

	if s.Events != nil {
		s.Events.Emit(stage.AttackStartedEvent{
			StageID:  s.ID,
			SourceID: attackerID,
			TargetID: targetID,
		})
	}
	return nil
}
