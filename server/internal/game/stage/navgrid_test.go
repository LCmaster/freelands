package stage_test

import (
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
)

func TestNavGridCoastalTownSquare(t *testing.T) {
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	start := time.Now()
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	elapsed := time.Since(start)
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	ng := coastal.NavGrid
	if ng == nil {
		t.Fatal("expected coastal.NavGrid to be built")
	}
	t.Logf("loaded catalog + navgrid in %s (seam links=%d)", elapsed, ng.LinkCount)

	// Every one of the 8 surfaces must have walkable cells.
	for _, s := range coastal.Traversal.Surfaces {
		count := ng.WalkableCellCount(s.ID)
		if count == 0 {
			t.Errorf("surface %q has 0 walkable navgrid cells", s.Name)
		}
		t.Logf("  surface %-26s walkable_cells=%d", s.Name, count)
	}
	if ng.LinkCount < 16 {
		t.Fatalf("expected >= 16 directed seam links across 8 seams, got %d", ng.LinkCount)
	}

	t1ID, _ := coastal.Traversal.SurfaceID("TRV_Tier1_Ground")
	t2ID, _ := coastal.Traversal.SurfaceID("TRV_Tier2_Plaza")
	t3ID, _ := coastal.Traversal.SurfaceID("TRV_Tier3_HighTerrace")
	nwID, _ := coastal.Traversal.SurfaceID("TRV_NW_Terrace_Ledge")

	// Route T1 (Town Guard) -> T2 (default spawn)
	y2 := 3.0
	path12, err := ng.FindPath(spatial.Vec3{X: -4.8, Y: 0, Z: 19}, t1ID, 0, -0.5, &y2)
	if err != nil || len(path12) == 0 {
		t.Fatalf("expected path T1->T2, err=%v len=%d", err, len(path12))
	}
	if got := path12[len(path12)-1]; got.SurfaceID != t2ID || math.Abs(got.Pos.Y-3.0) > 0.05 {
		t.Fatalf("expected T1->T2 to end on Tier 2 at Y=3, got %+v", got)
	}

	// Route T2 -> T3 (Grand Stairs)
	y3 := 6.0
	path23, err := ng.FindPath(spatial.Vec3{X: 0, Y: 3, Z: -0.5}, t2ID, 8.8, -24.5, &y3)
	if err != nil || len(path23) == 0 {
		t.Fatalf("expected path T2->T3, err=%v len=%d", err, len(path23))
	}
	if got := path23[len(path23)-1]; got.SurfaceID != t3ID || math.Abs(got.Pos.Y-6.0) > 0.05 {
		t.Fatalf("expected T2->T3 to end on Tier 3 at Y=6, got %+v", got)
	}

	// Route T1 -> Harbor Pier through open Harbor Gate archway
	pierY := -0.4
	pathPier, err := ng.FindPath(spatial.Vec3{X: -4.8, Y: 0, Z: 19}, t1ID, -8.1, 36.0, &pierY)
	if err != nil || len(pathPier) == 0 {
		t.Fatalf("expected path T1->Harbor Pier, err=%v len=%d", err, len(pathPier))
	}
	if got := pathPier[len(pathPier)-1]; got.Pos.Y > -0.2 {
		t.Fatalf("expected T1->Harbor Pier to end on pier (Y <= -0.2), got %+v", got)
	}

	// Route from NW Terrace Ledge (3m) to Tier 3 (6m) MUST route via Tier 2 + Grand Stairs (never direct).
	pathNW, err := ng.FindPath(spatial.Vec3{X: -18, Y: 3, Z: -22}, nwID, 8.8, -24.5, &y3)
	if err != nil || len(pathNW) == 0 {
		t.Fatalf("expected path NW_Terrace_Ledge->Tier3 via Grand Stairs, err=%v", err)
	}
	grandStairsID, _ := coastal.Traversal.SurfaceID("TRV_Grand_Stairs")
	sawGrandStairs := false
	for _, wp := range pathNW {
		if wp.SurfaceID == grandStairsID {
			sawGrandStairs = true
			break
		}
	}
	if !sawGrandStairs {
		t.Fatalf("expected NW_Terrace_Ledge->Tier3 route to traverse TRV_Grand_Stairs, got %+v", pathNW)
	}

	// Clicking deep in the ocean must return ErrCannotMove.
	if _, err := ng.FindPath(spatial.Vec3{X: 0, Y: 3, Z: -0.5}, t2ID, -60, 85, nil); err == nil {
		t.Fatal("expected ocean click to return ErrCannotMove")
	}

	// Regression: West Wagon Ramp underbody and west retaining walls must prevent escaping to the west shore.
	rampID, _ := coastal.Traversal.SurfaceID("TRV_West_Wagon_Ramp")
	westShoreTargets := []struct {
		name string
		x, z float64
	}{
		{"west shore mid", -36.0, 5.0},
		{"west shore ramp top gap", -35.0, -2.25},
		{"west shore south", -36.0, 15.0},
		{"west shore north", -35.0, -12.0},
	}
	for _, tgt := range westShoreTargets {
		if path, err := ng.FindPath(spatial.Vec3{X: -10, Y: 0, Z: 18}, t1ID, tgt.x, tgt.z, nil); err == nil {
			t.Errorf("expected T1 -> %s (%v,%v) to be blocked, got path len=%d end=%+v", tgt.name, tgt.x, tgt.z, len(path), path[len(path)-1])
		}
		if path, err := ng.FindPath(spatial.Vec3{X: -4.8, Y: 0, Z: 19}, t1ID, tgt.x, tgt.z, nil); err == nil {
			t.Errorf("expected Town Guard -> %s (%v,%v) to be blocked, got path len=%d end=%+v", tgt.name, tgt.x, tgt.z, len(path), path[len(path)-1])
		}
		if path, err := ng.FindPath(spatial.Vec3{X: 0, Y: 3, Z: -0.5}, t2ID, tgt.x, tgt.z, nil); err == nil {
			t.Errorf("expected T2 -> %s (%v,%v) to be blocked, got path len=%d end=%+v", tgt.name, tgt.x, tgt.z, len(path), path[len(path)-1])
		}
	}

	// Regression: West Wagon Ramp itself must remain fully traversable from bottom to Tier 2 with zero collider clips.
	rampPath, err := ng.FindPath(spatial.Vec3{X: -22.5, Y: 0, Z: 17.5}, t1ID, -18.0, -2.0, &y2)
	if err != nil || len(rampPath) == 0 {
		t.Fatalf("expected walkable path up West Wagon Ramp T1->T2, err=%v len=%d", err, len(rampPath))
	}
	sawRamp := false
	for _, wp := range rampPath {
		if wp.SurfaceID == rampID {
			sawRamp = true
		}
		if blocked, _ := coastal.Collision.CheckCylinder(wp.Pos, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Errorf("ramp waypoint %+v clips static collider", wp)
		}
	}
	if !sawRamp {
		t.Fatalf("expected ramp foot -> T2 path to traverse TRV_West_Wagon_Ramp, got %+v", rampPath)
	}

	// Pass 2 Expanded Town: verify ALL 5 districts, 5 public spaces, piers & exterior forest road are reachable!
	t0Y := -0.4
	t1Y := 0.0
	t2Y := 3.0
	t3Y := 6.0
	destinations := []struct {
		name string
		x, z float64
		y    *float64
	}{
		{"Market Square", 58.0, -1.0, &t1Y},
		{"East Forest Gate", 89.0, 18.0, &t1Y},
		{"Exterior East Forest Road", 115.0, 18.0, &t1Y},
		{"Harbor Square", 8.0, 51.0, &t0Y},
		{"Central Merchant Wharf tip", 10.5, 92.0, &t0Y},
		{"East Fishing Pier tip", 47.5, 92.0, &t0Y},
		{"Westcliff Well Courtyard", -30.0, -44.0, &t2Y},
		{"East Residential Terrace", 55.0, -31.0, &t2Y},
		{"Hillside Orchard Green", 46.0, -67.0, &t3Y},
		{"Removed Boatbuilder footprint", -39.0, 42.5, &t0Y},
		{"Removed GearShed footprint", 46.0, 54.5, &t0Y},
		{"Removed FishMarket footprint", 17.0, 29.5, &t1Y},
	}
	for _, dst := range destinations {
		p, err := ng.FindPath(spatial.Vec3{X: 0, Y: 3, Z: -0.5}, t2ID, dst.x, dst.z, dst.y)
		if err != nil || len(p) == 0 {
			t.Errorf("expected Civic Plaza -> %s (%v,%v) path, err=%v len=%d", dst.name, dst.x, dst.z, err, len(p))
			continue
		}
		for _, wp := range p {
			if blocked, _ := coastal.Collision.CheckCylinder(wp.Pos, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
				t.Errorf("path to %s clips static collider at %+v", dst.name, wp)
				break
			}
		}
	}
}
