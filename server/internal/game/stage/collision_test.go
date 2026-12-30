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
	if len(coastal.Collision.Colliders) != 46 {
		t.Fatalf("expected 46 colliders, got %d", len(coastal.Collision.Colliders))
	}
	if coastal.Collision.BoxCount != 44 || coastal.Collision.CylCount != 2 {
		t.Fatalf("expected 44 boxes / 2 cylinders, got %d / %d", coastal.Collision.BoxCount, coastal.Collision.CylCount)
	}

	const actorR = 0.35
	const actorH = 1.8

	// Solid structures, perimeter walls, closed gates, stair cheek rails & plaza props must block.
	// Note Blender->Y-up: (X_three, Y_three, Z_three) = (X_bl, Z_bl, -Y_bl).
	blockedCases := []struct {
		name string
		pos  spatial.Vec3
	}{
		{"Hall of Contemplation", spatial.Vec3{X: 0.0, Y: 6.0, Z: -35.0}},
		{"The Inn", spatial.Vec3{X: -16.5, Y: 3.0, Z: -11.0}},
		{"The Outfitter", spatial.Vec3{X: 14.0, Y: 3.0, Z: -4.0}},
		{"Apothecary", spatial.Vec3{X: 14.0, Y: 3.0, Z: -17.0}},
		{"West Cottage N", spatial.Vec3{X: -20.0, Y: 3.0, Z: -24.0}},
		{"East Cottage N", spatial.Vec3{X: 26.5, Y: 3.0, Z: -22.0}},
		{"Harbor Cottage W1", spatial.Vec3{X: -19.0, Y: 0.0, Z: 18.5}},
		{"Harbor Warehouse E", spatial.Vec3{X: 13.0, Y: 0.0, Z: 18.5}},
		{"Blacksmith", spatial.Vec3{X: 21.5, Y: 0.0, Z: 18.5}},
		{"Market Stalls", spatial.Vec3{X: 14.0, Y: 0.0, Z: 6.8}},
		{"Stables", spatial.Vec3{X: 35.0, Y: 0.0, Z: 13.5}},
		// Perimeter walls & closed gate portals
		{"South Perimeter Wall W", spatial.Vec3{X: -14.8, Y: 0.0, Z: 22.0}},
		{"South Perimeter Wall E", spatial.Vec3{X: 21.8, Y: 0.0, Z: 22.0}},
		{"Closed Harbor Gate", spatial.Vec3{X: 0.0, Y: 0.0, Z: 22.0}},
		{"East Perimeter Wall S", spatial.Vec3{X: 40.0, Y: 0.0, Z: 11.8}},
		{"Closed East Forest Gate", spatial.Vec3{X: 40.0, Y: 0.0, Z: -2.0}},
		{"North Tier3 Wall", spatial.Vec3{X: 0.0, Y: 6.0, Z: -42.0}},
		{"West Tier2 Wall", spatial.Vec3{X: -26.0, Y: 3.0, Z: -11.8}},
		// Stair cheek rails on all 4 staircases
		{"Central stair rail L", spatial.Vec3{X: -3.36, Y: 1.5, Z: 7.5}},
		{"Central stair rail R", spatial.Vec3{X: 3.36, Y: 1.5, Z: 7.5}},
		{"West stair rail L", spatial.Vec3{X: -22.36, Y: 1.5, Z: 7.5}},
		{"West stair rail R", spatial.Vec3{X: -17.64, Y: 1.5, Z: 7.5}},
		{"East stair rail L", spatial.Vec3{X: 20.64, Y: 1.5, Z: -7.0}},
		{"East stair rail R", spatial.Vec3{X: 25.36, Y: 1.5, Z: -7.0}},
		{"Sanctuary stair rail L", spatial.Vec3{X: -3.36, Y: 4.5, Z: -18.5}},
		{"Sanctuary stair rail R", spatial.Vec3{X: 3.36, Y: 4.5, Z: -18.5}},
		// Plaza centerpiece props
		{"Plaza Well", spatial.Vec3{X: 0.0, Y: 3.0, Z: -6.0}},
		{"Plaza Great Oak", spatial.Vec3{X: -6.5, Y: 3.0, Z: -10.5}},
		{"Plaza Waystone", spatial.Vec3{X: 5.5, Y: 3.0, Z: -12.0}},
		{"Notice Board", spatial.Vec3{X: 5.5, Y: 3.0, Z: -1.0}},
	}
	for _, tc := range blockedCases {
		if blocked, normal := coastal.Collision.CheckCylinder(tc.pos, actorR, actorH); !blocked {
			t.Errorf("expected %s at %+v to be blocked", tc.name, tc.pos)
		} else if normal.LengthSq() < 0.5 {
			t.Errorf("expected valid push normal for %s, got %+v", tc.name, normal)
		}
	}

	// Spawns, NPCs, gate insides, and centerlines of all 4 staircases must remain clear.
	clearCases := []struct {
		name string
		pos  spatial.Vec3
	}{
		{"spawn default", spatial.Vec3{X: 0.0, Y: 3.0, Z: -0.5}},
		{"spawn north_gate", spatial.Vec3{X: 36.5, Y: 0.0, Z: -2.0}},
		{"spawn inn_entrance", spatial.Vec3{X: -16.5, Y: 3.0, Z: -4.8}},
		{"spawn outfitter_entrance", spatial.Vec3{X: 7.8, Y: 3.0, Z: -4.0}},
		{"spawn contemplation_hall_entrance", spatial.Vec3{X: 0.0, Y: 6.0, Z: -28.0}},
		{"Town Guard", spatial.Vec3{X: 3.2, Y: 0.0, Z: 16.8}},
		{"Town Informant", spatial.Vec3{X: 4.5, Y: 3.0, Z: -2.4}},
		{"Harbor Gate inside", spatial.Vec3{X: 0.0, Y: 0.0, Z: 18.5}},
		{"East Forest Gate inside", spatial.Vec3{X: 36.5, Y: 0.0, Z: -2.0}},
		{"Central stair center", spatial.Vec3{X: 0.0, Y: 1.5, Z: 7.5}},
		{"West stair center", spatial.Vec3{X: -20.0, Y: 1.5, Z: 7.5}},
		{"East stair center", spatial.Vec3{X: 23.0, Y: 1.5, Z: -7.0}},
		{"Sanctuary stair center", spatial.Vec3{X: 0.0, Y: 4.5, Z: -18.5}},
	}
	for _, tc := range clearCases {
		if blocked, _ := coastal.Collision.CheckCylinder(tc.pos, actorR, actorH); blocked {
			t.Errorf("expected %s at %+v to be clear", tc.name, tc.pos)
		}
	}
}
