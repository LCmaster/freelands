package systems

import (
	"fmt"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
)

var attackQuery = stage.NewQuery(
	stage.Comp[stage.AttackComponent](),
	stage.Comp[stage.TargetComponent](),
).Without(
	stage.Comp[stage.DeathComponent](),
)

type Attack struct{}

func NewAttack() *Attack { return &Attack{} }

func (s *Attack) Name() string { return "attack" }

func (a *Attack) Tick(s *stage.Stage, dt float64) {
	// Find entities with TargetComponent and AttackComponent.
	for attackerID := range attackQuery.Iter(s.ECS) {
		// Validate their current targets.
		attackerTransform, ok := stage.Get[stage.Transform](s.ECS, attackerID)
		if !ok {
			continue
		}

		targetCmp, _ := stage.Get[stage.TargetComponent](s.ECS, attackerID)
		targetID := targetCmp.TargetID
		if _, ok := stage.Get[stage.AttackableComponent](s.ECS, targetID); !ok {
			stage.Remove[stage.TargetComponent](s.ECS, attackerID)
			stage.Remove[stage.AttackComponent](s.ECS, attackerID)
			s.Events.Emit(stage.AttackStoppedEvent{StageID: s.ID, SourceID: attackerID, TargetID: targetID})
			continue
		}
		if _, ok := stage.Get[stage.DeathComponent](s.ECS, targetID); ok {
			stage.Remove[stage.TargetComponent](s.ECS, attackerID)
			stage.Remove[stage.AttackComponent](s.ECS, attackerID)
			s.Events.Emit(stage.AttackStoppedEvent{StageID: s.ID, SourceID: attackerID, TargetID: targetID})
			continue
		}
		targetTransform, ok := stage.Get[stage.Transform](s.ECS, targetID)
		if !ok {
			stage.Remove[stage.TargetComponent](s.ECS, attackerID)
			stage.Remove[stage.AttackComponent](s.ECS, attackerID)
			s.Events.Emit(stage.AttackStoppedEvent{StageID: s.ID, SourceID: attackerID, TargetID: targetID})
			continue
		}
		interactableCmp, ok := stage.Get[stage.InteractableComponent](s.ECS, targetID)
		if !ok {
			stage.Remove[stage.TargetComponent](s.ECS, attackerID)
			stage.Remove[stage.AttackComponent](s.ECS, attackerID)
			s.Events.Emit(stage.AttackStoppedEvent{StageID: s.ID, SourceID: attackerID, TargetID: targetID})
			continue
		}

		dx := targetTransform.Position.X - attackerTransform.Position.X
		dz := targetTransform.Position.Z - attackerTransform.Position.Z

		// Check attack range.
		if dx*dx+dz*dz > interactableCmp.Range*interactableCmp.Range {
			if _, ok := stage.Get[stage.AttackComponent](s.ECS, attackerID); ok {
				s.Events.Emit(stage.AttackStoppedEvent{StageID: s.ID, SourceID: attackerID, TargetID: targetID})
				stage.Remove[stage.TargetComponent](s.ECS, attackerID)
				stage.Remove[stage.AttackComponent](s.ECS, attackerID)
			}
			continue
		}
		// Check cooldown.
		attackCmp, _ := stage.Get[stage.AttackComponent](s.ECS, attackerID)
		if time.Now().After(attackCmp.LastAttackedAt.Add(attackCmp.Cooldown)) {
			// Execute attacks.
			s.Events.Emit(stage.DamageEvent{StageID: s.ID, Target: targetID, Source: attackerID, RawAmount: 5})
			s.Events.Emit(stage.AttackExecutedEvent{StageID: s.ID, SourceID: attackerID, TargetID: targetID, Damage: 5})
			stage.Set(s.ECS, attackerID, stage.AttackComponent{LastAttackedAt: time.Now(), Cooldown: time.Second})
		}
	}
}

func (a *Attack) Attack(s *stage.Stage, attackerID, targetID stage.EntityID) error {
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

	if _, ok := stage.Get[stage.AttackComponent](s.ECS, attackerID); ok {
		if targetCmp, ok := stage.Get[stage.TargetComponent](s.ECS, attackerID); ok && targetCmp.TargetID != targetID {
			stage.Set(s.ECS, attackerID, stage.TargetComponent{TargetID: targetID})
			s.Events.Emit(stage.AttackStartedEvent{
				StageID:  s.ID,
				SourceID: attackerID,
				TargetID: targetID,
			})
			return nil
		}
	}

	if _, ok := stage.Get[stage.AttackComponent](s.ECS, attackerID); !ok {
		stage.Set(s.ECS, attackerID, stage.TargetComponent{TargetID: targetID})
		stage.Set(s.ECS, attackerID, stage.AttackComponent{
			Cooldown: time.Second,
		})

		s.Events.Emit(stage.AttackStartedEvent{
			StageID:  s.ID,
			SourceID: attackerID,
			TargetID: targetID,
		})
		return nil
	}

	return fmt.Errorf("you are already attacking entity %s", targetID)

}
