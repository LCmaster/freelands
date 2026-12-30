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

	// Every one of the 7 surfaces must have walkable cells.
	for _, s := range coastal.Traversal.Surfaces {
		count := ng.WalkableCellCount(s.ID)
		if count == 0 {
			t.Errorf("surface %q has 0 walkable navgrid cells", s.Name)
		}
		t.Logf("  surface %-24s walkable_cells=%d", s.Name, count)
	}
	if ng.LinkCount < 8 {
		t.Fatalf("expected >= 8 directed seam links across 8 seams, got %d", ng.LinkCount)
	}

	t1ID, _ := coastal.Traversal.SurfaceID("TRV_Tier1_Ground")
	t2ID, _ := coastal.Traversal.SurfaceID("TRV_Tier2_Plaza")
	t3ID, _ := coastal.Traversal.SurfaceID("TRV_Tier3_Sanctuary")
	sanctStairsID, _ := coastal.Traversal.SurfaceID("TRV_Stairs_Sanctuary")
	westStairsID, _ := coastal.Traversal.SurfaceID("TRV_Stairs_West")
	eastStairsID, _ := coastal.Traversal.SurfaceID("TRV_Stairs_East")

	// Route T1 (Harbor Gate inside) -> T2 (default spawn)
	y1 := 0.0
	y2 := 3.0
	y3 := 6.0
	path12, err := ng.FindPath(spatial.Vec3{X: 0.0, Y: 0, Z: 18.5}, t1ID, 0.0, -0.5, &y2)
	if err != nil || len(path12) == 0 {
		t.Fatalf("expected path T1->T2, err=%v len=%d", err, len(path12))
	}
	if got := path12[len(path12)-1]; got.SurfaceID != t2ID || math.Abs(got.Pos.Y-3.0) > 0.05 {
		t.Fatalf("expected T1->T2 to end on Tier 2 at Y=3, got %+v", got)
	}

	// Route T2 -> T3 via Sanctuary Stairs
	path23, err := ng.FindPath(spatial.Vec3{X: 0.0, Y: 3.0, Z: -0.5}, t2ID, 0.0, -28.0, &y3)
	if err != nil || len(path23) == 0 {
		t.Fatalf("expected path T2->T3, err=%v len=%d", err, len(path23))
	}
	if got := path23[len(path23)-1]; got.SurfaceID != t3ID || math.Abs(got.Pos.Y-6.0) > 0.05 {
		t.Fatalf("expected T2->T3 to end on Tier 3 at Y=6, got %+v", got)
	}
	sawSanctStairs := false
	for _, wp := range path23 {
		if wp.SurfaceID == sanctStairsID {
			sawSanctStairs = true
			break
		}
	}
	if !sawSanctStairs {
		t.Fatalf("expected T2->T3 route to traverse TRV_Stairs_Sanctuary, got %+v", path23)
	}

	// West Stairs remain traversable T1 <-> T2 without collider clips.
	westPath, err := ng.FindPath(spatial.Vec3{X: -20.0, Y: 0.0, Z: 12.5}, t1ID, -20.0, -1.5, &y2)
	if err != nil || len(westPath) == 0 {
		t.Fatalf("expected walkable path up West Stairs, err=%v len=%d", err, len(westPath))
	}
	sawWest := false
	for _, wp := range westPath {
		if wp.SurfaceID == westStairsID {
			sawWest = true
		}
		if blocked, _ := coastal.Collision.CheckCylinder(wp.Pos, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Errorf("West Stairs waypoint %+v clips static collider", wp)
		}
	}
	if !sawWest {
		t.Fatalf("expected west path to traverse TRV_Stairs_West")
	}

	// East Stairs remain traversable T1 <-> T2 without collider clips.
	eastPath, err := ng.FindPath(spatial.Vec3{X: 23.0, Y: 0.0, Z: -2.0}, t1ID, 23.0, -13.0, &y2)
	if err != nil || len(eastPath) == 0 {
		t.Fatalf("expected walkable path up East Stairs, err=%v len=%d", err, len(eastPath))
	}
	sawEast := false
	for _, wp := range eastPath {
		if wp.SurfaceID == eastStairsID {
			sawEast = true
		}
		if blocked, _ := coastal.Collision.CheckCylinder(wp.Pos, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Errorf("East Stairs waypoint %+v clips static collider", wp)
		}
	}
	if !sawEast {
		t.Fatalf("expected east path to traverse TRV_Stairs_East")
	}

	// Self-contained perimeter walls: clicking outside the town (south pier/quay, west shore,
	// east forest road, ocean) MUST return ErrCannotMove.
	outsideTargets := []struct {
		name string
		x, z float64
	}{
		{"south harbor quay", 0.0, 26.0},
		{"south timber pier", 0.0, 34.0},
		{"west shore", -35.0, 5.0},
		{"east forest road", 52.0, -6.0},
		{"deep ocean", -55.0, 55.0},
	}
	for _, tgt := range outsideTargets {
		if path, err := ng.FindPath(spatial.Vec3{X: 0.0, Y: 0.0, Z: 18.5}, t1ID, tgt.x, tgt.z, nil); err == nil {
			t.Errorf("expected T1 -> %s (%v,%v) outside perimeter to fail, got path len=%d end=%+v", tgt.name, tgt.x, tgt.z, len(path), path[len(path)-1])
		}
		if path, err := ng.FindPath(spatial.Vec3{X: 0.0, Y: 3.0, Z: -0.5}, t2ID, tgt.x, tgt.z, nil); err == nil {
			t.Errorf("expected T2 -> %s (%v,%v) outside perimeter to fail, got path len=%d end=%+v", tgt.name, tgt.x, tgt.z, len(path), path[len(path)-1])
		}
	}

	// Key interior destinations across all 3 tiers must be reachable with zero collider clips.
	destinations := []struct {
		name string
		x, z float64
		y    *float64
	}{
		{"Market Square", 12.5, 11.5, &y1},
		{"Blacksmith Yard", 21.5, 13.2, &y1},
		{"East Forest Gate inside", 36.5, -2.0, &y1},
		{"Harbor Gate inside", -3.5, 18.5, &y1},
		{"Inn Porch", -16.5, -4.8, &y2},
		{"Outfitter Front", 7.8, -4.0, &y2},
		{"Apothecary Front", 14.0, -11.5, &y2},
		{"West Cottage Lane", -18.0, -18.0, &y2},
		{"East Residential Terrace", 26.0, -15.8, &y2},
		{"Sanctuary West Garden", -9.5, -26.0, &y3},
		{"Sanctuary East Garden", 9.5, -26.0, &y3},
	}
	for _, dst := range destinations {
		p, err := ng.FindPath(spatial.Vec3{X: 0.0, Y: 3.0, Z: -0.5}, t2ID, dst.x, dst.z, dst.y)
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
