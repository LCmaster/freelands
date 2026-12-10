package systems

import (
	"math"

	"github.com/LCmaster/freelands/server/internal/game/stage"
)

var movingQuery = stage.NewQuery(
	stage.Comp[stage.MovementComponent](),
	stage.Comp[stage.Transform](),
).Without(
	stage.Comp[stage.DeathComponent](),
)

type Movement struct{}

func NewMovement() *Movement {
	return &Movement{}
}

func (m *Movement) Name() string {
	return "movement"
}

func (m *Movement) Move(s *stage.Stage, entityID stage.EntityID, x, z float64) error {
	if s == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return stage.ErrCannotMove
	}
	if stage.Has[stage.DeathComponent](s.ECS, entityID) {
		return stage.ErrCannotMove
	}

	tr, hasTr := stage.Get[stage.Transform](s.ECS, entityID)
	mc, hasMove := stage.Get[stage.MovementComponent](s.ECS, entityID)
	if !hasTr || !hasMove || mc.Speed <= 0 {
		return stage.ErrCannotMove
	}

	// ClampPosition enforces rectangular stage bounds only; walkability and
	// obstacle reachability are separate concerns not yet modeled here.
	dest := s.ClampPosition(stage.Vec3{
		X: x,
		Y: tr.Position.Y,
		Z: z,
	})
	if !isFiniteVec3(dest) {
		return stage.ErrCannotMove
	}
	mc.Path = []stage.Vec3{dest}
	mc.NextWaypoint = 0

	if s.Events != nil {
		s.Events.Emit(stage.MovementStartedEvent{
			StageID:     s.ID,
			EntityID:    entityID,
			Destination: dest,
			Path:        []stage.Vec3{dest},
		})
	}
	return nil
}

func (m *Movement) Tick(s *stage.Stage, dt float64) {
	if dt <= 0 {
		return
	}

	for id := range movingQuery.Iter(s.ECS) {
		mc, _ := stage.Get[stage.MovementComponent](s.ECS, id)
		if mc.Speed <= 0 || mc.NextWaypoint >= len(mc.Path) {
			continue
		}
		tr, _ := stage.Get[stage.Transform](s.ECS, id)

		remaining := mc.Speed * dt
		for remaining > 0 && mc.NextWaypoint < len(mc.Path) {
			target := s.ClampPosition(mc.Path[mc.NextWaypoint])
			delta := target.Sub(tr.Position)
			dist := delta.Length()

			if dist <= remaining {
				tr.Position = target
				remaining -= dist
				mc.NextWaypoint++
				if dist > 0 {
					tr.LookAt(target)
				}
			} else {
				tr.LookAt(target)
				tr.Position = s.ClampPosition(
					tr.Position.Add(delta.Normalize().Scale(remaining)),
				)
				remaining = 0
			}
		}

		if mc.NextWaypoint >= len(mc.Path) {
			mc.Path = nil
			mc.NextWaypoint = 0
		}
	}
}

func isFiniteVec3(v stage.Vec3) bool {
	return !math.IsNaN(v.X) && !math.IsInf(v.X, 0) &&
		!math.IsNaN(v.Y) && !math.IsInf(v.Y, 0) &&
		!math.IsNaN(v.Z) && !math.IsInf(v.Z, 0)
}
