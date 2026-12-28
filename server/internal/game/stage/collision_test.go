package stage_test

import (
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
)

func TestCollisionWorldCoastalTownSquare(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	if coastal.Collision == nil {
		t.Fatal("expected coastal.Collision to be loaded")
	}
	if len(coastal.Collision.Colliders) != 390 {
		t.Fatalf("expected 390 colliders, got %d", len(coastal.Collision.Colliders))
	}
	if coastal.Collision.BoxCount != 201 || coastal.Collision.CylCount != 189 {
		t.Fatalf("expected 201 boxes / 189 cylinders, got %d / %d", coastal.Collision.BoxCount, coastal.Collision.CylCount)
	}

	const actorR = 0.35
	const actorH = 1.8

	// Solid structures must block.
	blockedCases := []struct {
		name string
		pos  stage.Vec3
	}{
		{"The Inn core", stage.Vec3{X: -19.17, Y: 3.0, Z: -13.23}},
		{"The Outfitter core", stage.Vec3{X: 14.58, Y: 3.0, Z: -11.07}},
		{"Hall of Contemplation nave", stage.Vec3{X: 8.8, Y: 6.0, Z: -34.5}},
		{"Plaza Well", stage.Vec3{X: 0.0, Y: 3.0, Z: -5.4}},
	}
	for _, tc := range blockedCases {
		if blocked, normal := coastal.Collision.CheckCylinder(tc.pos, actorR, actorH); !blocked {
			t.Errorf("expected %s at %+v to be blocked", tc.name, tc.pos)
		} else if normal.LengthSq() < 0.5 {
			t.Errorf("expected valid push normal for %s, got %+v", tc.name, normal)
		}
	}

	// Spawns, NPCs, doors, and gate archways must remain open.
	clearCases := []struct {
		name string
		pos  stage.Vec3
	}{
		{"spawn default", stage.Vec3{X: 0.0, Y: 3.0, Z: -0.5}},
		{"spawn north_gate", stage.Vec3{X: 40.5, Y: 0.0, Z: 4.1}},
		{"spawn inn_entrance", stage.Vec3{X: -14.6, Y: 3.0, Z: -7.6}},
		{"spawn outfitter_entrance", stage.Vec3{X: 15.0, Y: 3.0, Z: -5.2}},
		{"spawn contemplation_hall_entrance", stage.Vec3{X: 8.8, Y: 6.0, Z: -24.5}},
		{"Town Guard", stage.Vec3{X: -4.8, Y: 0.0, Z: 19.0}},
		{"Town Informant", stage.Vec3{X: 3.8, Y: 3.0, Z: -3.2}},
		{"Harbor Gate archway", stage.Vec3{X: -8.1, Y: 0.0, Z: 24.3}},
		{"East Forest Gate archway", stage.Vec3{X: 44.145, Y: 0.0, Z: 3.375}},
	}
	for _, tc := range clearCases {
		if blocked, _ := coastal.Collision.CheckCylinder(tc.pos, actorR, actorH); blocked {
			t.Errorf("expected %s at %+v to be clear", tc.name, tc.pos)
		}
	}
}
