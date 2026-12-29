package stage_test

import (
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/spatial"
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
	if len(coastal.Collision.Colliders) != 262 {
		t.Fatalf("expected 262 colliders, got %d", len(coastal.Collision.Colliders))
	}
	if coastal.Collision.BoxCount != 203 || coastal.Collision.CylCount != 59 {
		t.Fatalf("expected 203 boxes / 59 cylinders, got %d / %d", coastal.Collision.BoxCount, coastal.Collision.CylCount)
	}

	const actorR = 0.35
	const actorH = 1.8

	// Solid structures must block.
	blockedCases := []struct {
		name string
		pos  spatial.Vec3
	}{
		{"The Inn core", spatial.Vec3{X: -19.17, Y: 3.0, Z: -13.23}},
		{"The Outfitter core", spatial.Vec3{X: 14.58, Y: 3.0, Z: -11.07}},
		{"Hall of Contemplation nave", spatial.Vec3{X: 8.8, Y: 6.0, Z: -34.5}},
		{"Plaza Well", spatial.Vec3{X: 0.0, Y: 3.0, Z: -5.4}},
		// West wall south terminus closed by VIS_Exp_Wall_N0_Tower.
		{"Wall_N0_Tower south terminus", spatial.Vec3{X: -47.9, Y: 3.0, Z: -32.8}},
		// Staircase handrails / cheek walls on all 8 staircases.
		{"E1 handrail L", spatial.Vec3{X: -6.05, Y: 1.5, Z: 8.35}},
		{"E1 handrail R", spatial.Vec3{X: 0.65, Y: 1.5, Z: 8.35}},
		{"E2 handrail L", spatial.Vec3{X: -0.635, Y: 4.5, Z: -16.555}},
		{"E2 handrail R", spatial.Vec3{X: 7.385, Y: 4.5, Z: -16.555}},
		{"E5 handrail L", spatial.Vec3{X: 51.625, Y: 1.5, Z: -18.0}},
		{"E5 handrail R", spatial.Vec3{X: 59.375, Y: 1.5, Z: -18.0}},
		{"E7 handrail L", spatial.Vec3{X: -15.375, Y: 4.5, Z: -46.0}},
		{"E7 handrail R", spatial.Vec3{X: -8.625, Y: 4.5, Z: -46.0}},
		{"E8 handrail L", spatial.Vec3{X: 41.625, Y: 4.5, Z: -46.0}},
		{"E8 handrail R", spatial.Vec3{X: 49.375, Y: 4.5, Z: -46.0}},
		{"E9 handrail L", spatial.Vec3{X: 25.625, Y: 0.0, Z: 37.5}},
		{"E9 handrail R", spatial.Vec3{X: 37.375, Y: 0.0, Z: 37.5}},
		{"E10 handrail L", spatial.Vec3{X: 54.625, Y: 0.0, Z: 37.5}},
		{"E10 handrail R", spatial.Vec3{X: 62.375, Y: 0.0, Z: 37.5}},
		{"E11 handrail L", spatial.Vec3{X: -11.875, Y: 0.0, Z: 37.5}},
		{"E11 handrail R", spatial.Vec3{X: -4.125, Y: 0.0, Z: 37.5}},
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
		pos  spatial.Vec3
	}{
		{"spawn default", spatial.Vec3{X: 0.0, Y: 3.0, Z: -0.5}},
		{"spawn north_gate", spatial.Vec3{X: 83.0, Y: 0.0, Z: 18.0}},
		{"spawn inn_entrance", spatial.Vec3{X: -14.6, Y: 3.0, Z: -7.6}},
		{"spawn outfitter_entrance", spatial.Vec3{X: 15.0, Y: 3.0, Z: -5.2}},
		{"spawn contemplation_hall_entrance", spatial.Vec3{X: 8.8, Y: 6.0, Z: -24.5}},
		{"Town Guard", spatial.Vec3{X: -4.8, Y: 0.0, Z: 19.0}},
		{"Town Informant", spatial.Vec3{X: 3.8, Y: 3.0, Z: -3.2}},
		{"Harbor Gate archway", spatial.Vec3{X: -8.1, Y: 0.0, Z: 24.3}},
		{"East Forest Gate archway", spatial.Vec3{X: 89.0, Y: 0.0, Z: 18.0}},
		// Removed structures (Boatbuilder, GearShed, FishMarket) must be clear.
		{"Removed Boatbuilder back", spatial.Vec3{X: -39.0, Y: -0.4, Z: 39.4}},
		{"Removed GearShed posts", spatial.Vec3{X: 46.0, Y: -0.4, Z: 54.5}},
		{"Removed FishMarket post SW", spatial.Vec3{X: 10.9, Y: 0.0, Z: 33.0}},
		{"Removed FishMarket post NE", spatial.Vec3{X: 23.1, Y: 0.0, Z: 26.0}},
		// Centerlines of all 8 staircases must remain clear for ascent/descent.
		{"E1 center", spatial.Vec3{X: -2.7, Y: 1.5, Z: 8.2}},
		{"E2 center", spatial.Vec3{X: 3.375, Y: 4.5, Z: -16.7}},
		{"E5 center", spatial.Vec3{X: 55.5, Y: 1.5, Z: -18.0}},
		{"E7 center", spatial.Vec3{X: -12.0, Y: 4.5, Z: -46.0}},
		{"E8 center", spatial.Vec3{X: 45.5, Y: 4.5, Z: -46.0}},
		{"E9 center", spatial.Vec3{X: 31.5, Y: 0.0, Z: 37.5}},
		{"E10 center", spatial.Vec3{X: 58.5, Y: 0.0, Z: 37.5}},
		{"E11 center", spatial.Vec3{X: -8.0, Y: 0.0, Z: 37.5}},
	}
	for _, tc := range clearCases {
		if blocked, _ := coastal.Collision.CheckCylinder(tc.pos, actorR, actorH); blocked {
			t.Errorf("expected %s at %+v to be clear", tc.name, tc.pos)
		}
	}
}
