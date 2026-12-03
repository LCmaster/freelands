package systems

import (
	"math"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/game"
)

var movingQuery = ecs.NewQuery().With(
	ecs.Comp[game.MovementComponent](),
	ecs.Comp[game.Transform](),
)

type MovementSystem struct{}

func (s *MovementSystem) Name() string {
	return "movement"
}

func (s *MovementSystem) RegisterCommands(d *command.Dispatcher) {
	command.Handle(d, s.handleMove)
}

func (s *MovementSystem) handleMove(cmd game.MoveCommand) error {
	stage := cmd.Stage
	if stage == nil || math.IsNaN(cmd.X) || math.IsInf(cmd.X, 0) || math.IsNaN(cmd.Z) || math.IsInf(cmd.Z, 0) {
		return game.ErrCannotMove
	}

	tr, hasTr := ecs.Get[game.Transform](stage.ECS, cmd.EntityID)
	m, hasMove := ecs.Get[game.MovementComponent](stage.ECS, cmd.EntityID)
	if !hasTr || !hasMove || m.Speed <= 0 {
		return game.ErrCannotMove
	}

	// ClampPosition enforces rectangular stage bounds only; walkability and
	// obstacle reachability are separate concerns not yet modeled here.
	dest := stage.ClampPosition(game.Vec3{
		X: cmd.X,
		Y: tr.Position.Y,
		Z: cmd.Z,
	})
	if !isFiniteVec3(dest) {
		return game.ErrCannotMove
	}
	m.Path = []game.Vec3{dest}
	m.NextWaypoint = 0

	if stage.Events != nil {
		stage.Events.Emit(game.MovementStartedEvent{
			StageID:     stage.ID,
			EntityID:    cmd.EntityID,
			Destination: dest,
			Path:        []game.Vec3{dest},
		})
	}
	return nil
}

func (s *MovementSystem) Tick(stage *game.Stage, dt float64) {
	if dt <= 0 {
		return
	}

	for id := range movingQuery.Iter(stage.ECS) {
		m, _ := ecs.Get[game.MovementComponent](stage.ECS, id)
		if m.Speed <= 0 || m.NextWaypoint >= len(m.Path) {
			continue
		}
		tr, _ := ecs.Get[game.Transform](stage.ECS, id)

		remaining := m.Speed * dt
		for remaining > 0 && m.NextWaypoint < len(m.Path) {
			target := stage.ClampPosition(m.Path[m.NextWaypoint])
			delta := target.Sub(tr.Position)
			dist := delta.Length()

			if dist <= remaining {
				tr.Position = target
				remaining -= dist
				m.NextWaypoint++
				if dist > 0 {
					tr.LookAt(target)
				}
			} else {
				tr.LookAt(target)
				tr.Position = stage.ClampPosition(
					tr.Position.Add(delta.Normalize().Scale(remaining)),
				)
				remaining = 0
			}
		}

		if m.NextWaypoint >= len(m.Path) {
			m.Path = nil
			m.NextWaypoint = 0
		}
	}
}

func isFiniteVec3(v game.Vec3) bool {
	return !math.IsNaN(v.X) && !math.IsInf(v.X, 0) &&
		!math.IsNaN(v.Y) && !math.IsInf(v.Y, 0) &&
		!math.IsNaN(v.Z) && !math.IsInf(v.Z, 0)
}
