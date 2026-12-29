package systems

import (
	"math"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
)

const moveSubstepLen = 0.25

var movingQuery = ecs.NewQuery(
	ecs.Comp[stage.MovementComponent](),
	ecs.Comp[spatial.Transform](),
).Without(
	ecs.Comp[stage.DeathComponent](),
)

type Movement struct{}

func NewMovement() *Movement {
	return &Movement{}
}

func (m *Movement) Name() string {
	return "movement"
}

func (m *Movement) Move(s *stage.Stage, entityID ecs.EntityID, x, z float64, targetY *float64) error {
	if s == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return stage.ErrCannotMove
	}
	if targetY != nil && (math.IsNaN(*targetY) || math.IsInf(*targetY, 0)) {
		return stage.ErrCannotMove
	}
	if ecs.Has[stage.DeathComponent](s.ECS, entityID) {
		return stage.ErrCannotMove
	}

	tr, hasTr := ecs.Get[spatial.Transform](s.ECS, entityID)
	mc, hasMove := ecs.Get[stage.MovementComponent](s.ECS, entityID)
	if !hasTr || !hasMove || mc.Speed <= 0 {
		return stage.ErrCannotMove
	}

	if s.NavGrid != nil {
		surfID := resolveEntitySurface(s, entityID, tr.Position)
		clamped := s.ClampPosition(spatial.Vec3{X: x, Y: tr.Position.Y, Z: z})
		waypoints, err := s.NavGrid.FindPath(tr.Position, surfID, clamped.X, clamped.Z, targetY)
		if err != nil {
			return err
		}
		mc.Path = nil
		mc.Waypoints = waypoints
		mc.NextWaypoint = 0
		return nil
	}

	// Legacy flat stages preserve straight-line clamped movement.
	dest := s.ClampPosition(spatial.Vec3{
		X: x,
		Y: tr.Position.Y,
		Z: z,
	})
	if !isFiniteVec3(dest) {
		return stage.ErrCannotMove
	}
	mc.Waypoints = nil
	mc.Path = []spatial.Vec3{dest}
	mc.NextWaypoint = 0
	return nil
}

func resolveEntitySurface(s *stage.Stage, entityID ecs.EntityID, pos spatial.Vec3) int {
	if sc, ok := ecs.Get[stage.TraversalSurfaceComponent](s.ECS, entityID); ok {
		return sc.SurfaceID
	}
	if s.Traversal != nil {
		py := pos.Y
		if sid, _, ok := s.Traversal.ResolvePoint(pos.X, pos.Z, &py, 1.5); ok {
			ecs.Set(s.ECS, entityID, stage.TraversalSurfaceComponent{SurfaceID: sid})
			return sid
		}
	}
	return -1
}

func (m *Movement) Tick(s *stage.Stage, dt float64) {
	if dt <= 0 {
		return
	}

	for id := range movingQuery.Iter(s.ECS) {
		mc, _ := ecs.Get[stage.MovementComponent](s.ECS, id)
		if mc.Speed <= 0 {
			continue
		}
		tr, _ := ecs.Get[spatial.Transform](s.ECS, id)

		if len(mc.Waypoints) > 0 {
			tickWaypoints(s, id, mc, tr, dt)
			continue
		}
		if mc.NextWaypoint >= len(mc.Path) {
			continue
		}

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

func tickWaypoints(s *stage.Stage, entityID ecs.EntityID, mc *stage.MovementComponent, tr *spatial.Transform, dt float64) {
	remaining := mc.Speed * dt
	for remaining > 0 && mc.NextWaypoint < len(mc.Waypoints) {
		wp := mc.Waypoints[mc.NextWaypoint]
		dx := wp.Pos.X - tr.Position.X
		dz := wp.Pos.Z - tr.Position.Z
		distXZ := math.Hypot(dx, dz)

		step := math.Min(remaining, moveSubstepLen)
		if distXZ <= step {
			nextY := wp.Pos.Y
			if s.Traversal != nil {
				if sy, ok := s.Traversal.SampleSurface(wp.SurfaceID, wp.Pos.X, wp.Pos.Z); ok {
					nextY = sy
				}
			}
			tr.Position = spatial.Vec3{X: wp.Pos.X, Y: nextY, Z: wp.Pos.Z}
			if distXZ > 1e-5 {
				tr.LookAt(tr.Position)
			}
			ecs.Set(s.ECS, entityID, stage.TraversalSurfaceComponent{SurfaceID: wp.SurfaceID})
			remaining -= distXZ
			mc.NextWaypoint++
		} else {
			ratio := step / distXZ
			nx := tr.Position.X + dx*ratio
			nz := tr.Position.Z + dz*ratio
			nextY := tr.Position.Y + (wp.Pos.Y-tr.Position.Y)*ratio
			if s.Traversal != nil {
				if sy, ok := s.Traversal.SampleSurface(wp.SurfaceID, nx, nz); ok {
					nextY = sy
				}
			}
			nextPos := spatial.Vec3{X: nx, Y: nextY, Z: nz}
			tr.LookAt(nextPos)
			tr.Position = nextPos
			remaining -= step
		}
	}

	if mc.NextWaypoint >= len(mc.Waypoints) {
		mc.Waypoints = nil
		mc.NextWaypoint = 0
	}
}

func isFiniteVec3(v spatial.Vec3) bool {
	return !math.IsNaN(v.X) && !math.IsInf(v.X, 0) &&
		!math.IsNaN(v.Y) && !math.IsInf(v.Y, 0) &&
		!math.IsNaN(v.Z) && !math.IsInf(v.Z, 0)
}
