package spatial_test

import (
	"math"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/spatial"
)

func TestVec3QuatTransform(t *testing.T) {
	v := spatial.Vec3{X: 3, Y: 4, Z: 0}
	if math.Abs(v.Length()-5) > 1e-9 {
		t.Fatalf("expected length 5, got %v", v.Length())
	}

	tr := spatial.NewTransform(spatial.Vec3{X: 0, Y: 0, Z: 0})
	tr.LookAt(spatial.Vec3{X: 1, Y: 0, Z: 0})
	fwd := tr.Forward()
	if math.Abs(fwd.X-1) > 1e-6 || math.Abs(fwd.Z) > 1e-6 {
		t.Fatalf("expected forward +X, got %+v", fwd)
	}

	parent := spatial.Transform{
		Position: spatial.Vec3{X: 10, Y: 0, Z: 0},
		Rotation: spatial.QuatIdentity(),
		Scale:    spatial.Vec3{X: 2, Y: 2, Z: 2},
	}
	child := spatial.NewTransform(spatial.Vec3{X: 3, Y: 1, Z: 0})
	world := child.Combine(parent)
	if world.Position != (spatial.Vec3{X: 16, Y: 2, Z: 0}) {
		t.Fatalf("unexpected combined world position: %+v", world.Position)
	}
}

func TestBoundsAndFlatNavGrid(t *testing.T) {
	b := spatial.Bounds{MinX: -10, MaxX: 10, MinZ: -5, MaxZ: 5}
	if !b.IsValid() || !b.Contains(spatial.Vec3{X: 0, Z: 0}) || b.Contains(spatial.Vec3{X: 12, Z: 0}) {
		t.Fatalf("unexpected Bounds containment results")
	}
	clamped := b.Clamp(spatial.Vec3{X: -20, Y: 3, Z: 9})
	if clamped != (spatial.Vec3{X: -10, Y: 3, Z: 5}) {
		t.Fatalf("unexpected clamped pos: %+v", clamped)
	}

	trv := spatial.NewFlatTraversalWorld("flat", -10, 10, -10, 10, 0)
	col := &spatial.CollisionWorld{
		Colliders: []spatial.StaticCollider{{
			Name:        "pillar",
			Shape:       spatial.CollisionShapeBox,
			WorldPos:    spatial.Vec3{X: 0, Y: 1, Z: 0},
			Rotation:    spatial.QuatIdentity(),
			InvRotation: spatial.QuatIdentity(),
			HalfExtents: spatial.Vec3{X: 1, Y: 2, Z: 1},
			MinX:        -1, MaxX: 1, MinY: -1, MaxY: 3, MinZ: -1, MaxZ: 1,
		}},
		BoxCount: 1,
	}
	ng := spatial.BuildNavGrid(trv, col)
	if ng == nil || ng.WalkableCellCount(0) == 0 {
		t.Fatalf("expected non-empty NavGrid")
	}
	y := 0.0
	path, err := ng.FindPath(spatial.Vec3{X: -5, Y: 0, Z: 0}, 0, 5, 0, &y)
	if err != nil || len(path) == 0 {
		t.Fatalf("expected detour path around pillar, err=%v len=%d", err, len(path))
	}
}
