package systems

import (
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

func spawnAICreature(s *stage.Stage, pos stage.Vec3, origin *stage.SpawnOriginComponent) stage.EntityID {
	id := s.SpawnEntity(uuid.New(), "Creature", stage.EntityCreature, "", stage.NewTransform(pos))
	stage.Set(s.ECS, id, stage.MovementComponent{Speed: 2.5})
	stage.Set(s.ECS, id, stage.AIBehaviorComponent{Behavior: stage.AIBehaviorPassive})
	stage.Set(s.ECS, id, stage.AIStateComponent{State: stage.AIStateIdle})
	if origin != nil {
		stage.Set(s.ECS, id, *origin)
	}
	return id
}

func distXZ(a, b stage.Vec3) float64 {
	return math.Hypot(a.X-b.X, a.Z-b.Z)
}

func TestAIWanderRespectsSpawnOriginRadius(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	ai := NewAI()
	origin := stage.SpawnOriginComponent{
		Position: stage.Vec3{X: 15, Y: 0, Z: 15},
		Radius:   3,
	}
	id := spawnAICreature(s, origin.Position, &origin)

	mc, _ := stage.Get[stage.MovementComponent](s.ECS, id)
	state, _ := stage.Get[stage.AIStateComponent](s.ECS, id)

	for range 50 {
		state.State = stage.AIStateIdle
		state.StateSince = time.Now().Add(-time.Hour)
		state.StateDuration = 0
		mc.Path = nil

		ai.Tick(s, 0.05)

		if len(mc.Path) != 1 {
			t.Fatalf("expected 1 wander waypoint, got %d", len(mc.Path))
		}
		dest := mc.Path[0]
		if !s.IsInBounds(dest) {
			t.Fatalf("expected wander destination %v inside stage bounds", dest)
		}
		if d := distXZ(dest, origin.Position); d > float64(origin.Radius)+1e-9 {
			t.Fatalf("expected wander destination %v within radius %d of %v (dist=%.4f)", dest, origin.Radius, origin.Position, d)
		}
	}
}

func TestAIWanderEdgeOverlappingRadiusStaysInBounds(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	ai := NewAI()
	origin := stage.SpawnOriginComponent{
		Position: stage.Vec3{X: 5, Y: 0, Z: 10},
		Radius:   10,
	}
	id := spawnAICreature(s, origin.Position, &origin)

	mc, _ := stage.Get[stage.MovementComponent](s.ECS, id)
	state, _ := stage.Get[stage.AIStateComponent](s.ECS, id)

	interiorCount := 0
	for range 100 {
		state.State = stage.AIStateIdle
		state.StateSince = time.Now().Add(-time.Hour)
		state.StateDuration = 0
		mc.Path = nil

		ai.Tick(s, 0.05)

		if len(mc.Path) != 1 {
			t.Fatalf("expected 1 wander waypoint, got %d", len(mc.Path))
		}
		dest := mc.Path[0]
		if !s.IsInBounds(dest) {
			t.Fatalf("expected wander destination %v inside stage bounds", dest)
		}
		if d := distXZ(dest, origin.Position); d > float64(origin.Radius)+1e-9 {
			t.Fatalf("expected wander destination %v within radius %d of %v (dist=%.4f)", dest, origin.Radius, origin.Position, d)
		}
		if dest.X > 0 {
			interiorCount++
		}
	}
	if interiorCount == 0 {
		t.Fatal("expected bounded sampling to produce interior points rather than collapsing onto X=0")
	}
}

func TestAIWanderFallbackWithoutOriginOrZeroRadius(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	ai := NewAI()

	center := stage.Vec3{X: 20, Y: 0, Z: 20}
	noOriginID := spawnAICreature(s, center, nil)
	zeroRadiusID := spawnAICreature(s, center, &stage.SpawnOriginComponent{
		Position: center,
		Radius:   0,
	})

	for _, tc := range []struct {
		name string
		id   stage.EntityID
	}{
		{name: "no_origin", id: noOriginID},
		{name: "zero_radius", id: zeroRadiusID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc, _ := stage.Get[stage.MovementComponent](s.ECS, tc.id)
			state, _ := stage.Get[stage.AIStateComponent](s.ECS, tc.id)

			outsideSmallRadius := false
			for range 50 {
				state.State = stage.AIStateIdle
				state.StateSince = time.Now().Add(-time.Hour)
				state.StateDuration = 0
				mc.Path = nil

				ai.Tick(s, 0.05)

				if len(mc.Path) != 1 {
					t.Fatalf("expected 1 wander waypoint, got %d", len(mc.Path))
				}
				dest := mc.Path[0]
				if !s.IsInBounds(dest) {
					t.Fatalf("expected fallback destination %v inside stage bounds", dest)
				}
				if distXZ(dest, center) > 3 {
					outsideSmallRadius = true
				}
			}
			if !outsideSmallRadius {
				t.Fatalf("expected stage-wide fallback to wander beyond radius 3 of %v", center)
			}
		})
	}
}
