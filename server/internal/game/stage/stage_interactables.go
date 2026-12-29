package stage

import (
	"fmt"
	"math"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/google/uuid"
)

var contemplationQuery = ecs.NewQuery(
	ecs.Comp[ContemplationComponent](),
	ecs.Comp[spatial.Transform](),
)

// IsAtPlaceOfContemplation reports whether entityID is within the radius of any
// Place of Contemplation entity in the stage.
func IsAtPlaceOfContemplation(s *Stage, entityID ecs.EntityID) bool {
	if s == nil || s.ECS == nil || entityID == uuid.Nil {
		return false
	}
	actorTr, ok := s.WorldTransform(entityID)
	if !ok {
		return false
	}
	for spotID := range contemplationQuery.Iter(s.ECS) {
		spot, ok := ecs.Get[ContemplationComponent](s.ECS, spotID)
		if !ok || spot.Radius <= 0 {
			continue
		}
		spotTr, ok := s.WorldTransform(spotID)
		if !ok {
			continue
		}
		dx := actorTr.Position.X - spotTr.Position.X
		dz := actorTr.Position.Z - spotTr.Position.Z
		if math.Abs(actorTr.Position.Y-spotTr.Position.Y) > MaxInteractElevationDelta {
			continue
		}
		if dx*dx+dz*dz <= spot.Radius*spot.Radius {
			return true
		}
	}
	return false
}

func (s *Stage) ResolveInteractable(actorID, targetID ecs.EntityID, expectedAction string) error {
	if ecs.Has[DeathComponent](s.ECS, actorID) {
		return fmt.Errorf("%w: dead actor cannot interact", ErrNotInteractable)
	}
	ic, ok := ecs.Get[InteractableComponent](s.ECS, targetID)
	if !ok {
		return fmt.Errorf("%w: target is not interactable", ErrNotInteractable)
	}
	if ic.Action != expectedAction {
		return fmt.Errorf("%w: target does not support this action", ErrNotInteractable)
	}

	actorTr, ok := s.WorldTransform(actorID)
	if !ok {
		return fmt.Errorf("%w: player entity not found", ErrEntityNotFound)
	}
	targetTr, ok := s.WorldTransform(targetID)
	if !ok {
		return fmt.Errorf("%w: target entity not found", ErrEntityNotFound)
	}

	dx := targetTr.Position.X - actorTr.Position.X
	dz := targetTr.Position.Z - actorTr.Position.Z
	dist := spatial.Vec3{X: dx, Z: dz}.Length()
	if dist > ic.Range+interactRangeTolerance || math.Abs(targetTr.Position.Y-actorTr.Position.Y) > MaxInteractElevationDelta {
		return fmt.Errorf("%w: target is out of range", ErrOutOfRange)
	}

	return nil
}
