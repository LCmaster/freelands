package systems

import (
	"fmt"
	"math"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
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

type Attack struct{}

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
	stopAttack(s, attackerID, targetID, false)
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
			stopAttack(s, attackerID, targetID, true)
			continue
		}
		if _, ok := stage.Get[stage.DeathComponent](s.ECS, targetID); ok {
			stopAttack(s, attackerID, targetID, true)
			continue
		}
		targetTransform, ok := stage.Get[stage.Transform](s.ECS, targetID)
		if !ok {
			stopAttack(s, attackerID, targetID, true)
			continue
		}

		attackRange := attackCmp.Range
		if attackRange <= 0 {
			attackRange = defaultAttackRange
		}

		dx := targetTransform.Position.X - attackerTransform.Position.X
		dz := targetTransform.Position.Z - attackerTransform.Position.Z

		// Check attack range.
		if dx*dx+dz*dz > attackRange*attackRange {
			if attackCmp.ChaseRadius <= 0 {
				stopAttack(s, attackerID, targetID, true)
				continue
			}

			cdx := targetTransform.Position.X - attackCmp.LastAttackPosition.X
			cdz := targetTransform.Position.Z - attackCmp.LastAttackPosition.Z
			chaseR := float64(attackCmp.ChaseRadius)
			if cdx*cdx+cdz*cdz > chaseR*chaseR {
				stopAttack(s, attackerID, targetID, true)
				continue
			}

			mc, hasMove := stage.Get[stage.MovementComponent](s.ECS, attackerID)
			if !hasMove || mc.Speed <= 0 {
				stopAttack(s, attackerID, targetID, true)
				continue
			}

			dest := s.ClampPosition(stage.Vec3{
				X: targetTransform.Position.X,
				Y: attackerTransform.Position.Y,
				Z: targetTransform.Position.Z,
			})
			mc.Path = []stage.Vec3{dest}
			mc.NextWaypoint = 0
			continue
		}

		// Stop chasing once back inside melee range and face the target.
		if mc, ok := stage.Get[stage.MovementComponent](s.ECS, attackerID); ok && len(mc.Path) > 0 {
			mc.Path = nil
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
			// Execute attacks.
			if s.Events != nil {
				s.Events.Emit(stage.DamageEvent{
					StageID:    s.ID,
					Target:     targetID,
					Source:     attackerID,
					RawAmount:  dmg,
					FromAttack: true,
				})
			}
			stage.Set(s.ECS, attackerID, stage.AttackCooldownComponent{LastAttackedAt: now})
			attackCmp.LastAttackPosition = attackerTransform.Position
		}
	}
}

func resolveAttackStats(s *stage.Stage, attackerID stage.EntityID) (cooldown time.Duration, attackRange, damage float64) {
	if ident, ok := stage.Get[stage.IdentityComponent](s.ECS, attackerID); ok && ident.Kind == stage.EntityPlayer {
		profile := resolveWeaponProfile(s, attackerID)
		cooldown = profile.AttackInterval
		attackRange = profile.AttackRange
		damage = profile.BaseDamage

		if attr, ok := stage.Get[stage.AttributesComponent](s.ECS, attackerID); ok {
			damage = profile.BaseDamage * character.WeaponDamageMultiplier(attr.Might, profile.MightScaling)
			if speedMult := character.ActionSpeedMultiplier(attr.Quickness); speedMult > 0 {
				scaled := time.Duration(math.Round(float64(profile.AttackInterval) / speedMult))
				if scaled > 0 {
					cooldown = scaled
				}
			}
		}
		return cooldown, attackRange, damage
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
	return cooldown, attackRange, damage
}

// RefreshActiveAttackStats recalculates an attacker's active AttackComponent stats
// (e.g. after equipping or unequipping a weapon) while keeping AttackCooldownComponent intact.
func (a *Attack) RefreshActiveAttackStats(s *stage.Stage, attackerID stage.EntityID) {
	if s == nil || s.ECS == nil {
		return
	}
	attackCmp, ok := stage.Get[stage.AttackComponent](s.ECS, attackerID)
	if !ok {
		return
	}
	cooldown, attackRange, damage := resolveAttackStats(s, attackerID)
	attackCmp.Cooldown = cooldown
	attackCmp.Range = attackRange
	attackCmp.Damage = damage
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

	if dx*dx+dz*dz > interactableCmp.Range*interactableCmp.Range {
		return fmt.Errorf("target entity %s is out of interaction range", targetID)
	}

	cooldown, attackRange, damage := resolveAttackStats(s, attackerID)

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
		mc.NextWaypoint = 0
	}

	cooldown, attackRange, damage := resolveAttackStats(s, attackerID)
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
