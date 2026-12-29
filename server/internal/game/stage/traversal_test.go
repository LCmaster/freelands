package stage_test

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
)

func TestTraversalWorldCoastalTownSquare(t *testing.T) {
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
	tw := coastal.Traversal
	if tw == nil {
		t.Fatal("expected coastal.Traversal to be loaded")
	}
	if len(tw.Surfaces) != 16 {
		t.Fatalf("expected 16 traversal surfaces, got %d", len(tw.Surfaces))
	}
	if len(tw.Seams) != 21 {
		t.Fatalf("expected 21 exact shared-vertex seams, got %d", len(tw.Seams))
	}

	hasSeam := func(a, b string) bool {
		idA, okA := tw.SurfaceID(a)
		idB, okB := tw.SurfaceID(b)
		if !okA || !okB {
			return false
		}
		for _, sm := range tw.Seams {
			if (sm.SurfaceA == idA && sm.SurfaceB == idB) || (sm.SurfaceA == idB && sm.SurfaceB == idA) {
				return true
			}
		}
		return false
	}

	expectedPairs := [][2]string{
		{"TRV_Central_Stairs", "TRV_Tier1_Ground"},
		{"TRV_Central_Stairs", "TRV_Tier2_Plaza"},
		{"TRV_Grand_Stairs", "TRV_Tier2_Plaza"},
		{"TRV_Grand_Stairs", "TRV_Tier3_HighTerrace"},
		{"TRV_NW_Terrace_Ledge", "TRV_Tier2_Plaza"},
		{"TRV_Tier1_Ground", "TRV_West_Wagon_Ramp"},
		{"TRV_Tier2_Plaza", "TRV_West_Wagon_Ramp"},
		{"TRV_E5_Market_Stairs", "TRV_Tier1_Ground"},
		{"TRV_E5_Market_Stairs", "TRV_Tier2_EastTerrace"},
		{"TRV_E6_East_Ramp", "TRV_Tier1_Ground"},
		{"TRV_E6_East_Ramp", "TRV_Tier2_EastTerrace"},
		{"TRV_E7_Westcliff_Stairs", "TRV_NW_Terrace_Ledge"},
		{"TRV_E7_Westcliff_Stairs", "TRV_Tier3_HighTerrace"},
		{"TRV_E8_East_Ridge_Stairs", "TRV_Tier2_EastTerrace"},
		{"TRV_E8_East_Ridge_Stairs", "TRV_Tier3_HighTerrace"},
		{"TRV_E9_Harbor_Boulevard_Steps", "TRV_Harbor_Quay_And_Pier"},
		{"TRV_E9_Harbor_Boulevard_Steps", "TRV_Tier1_Ground"},
		{"TRV_E10_Harbor_East_Steps", "TRV_Harbor_Quay_And_Pier"},
		{"TRV_E10_Harbor_East_Steps", "TRV_Tier1_Ground"},
		{"TRV_E11_InnerHarbor_Steps", "TRV_Harbor_Quay_And_Pier"},
		{"TRV_E11_InnerHarbor_Steps", "TRV_Tier1_Ground"},
	}
	for _, pair := range expectedPairs {
		if !hasSeam(pair[0], pair[1]) {
			t.Errorf("missing expected exact seam %s <-> %s", pair[0], pair[1])
		}
	}

	// Disconnected proximate surfaces MUST NOT have a seam.
	if hasSeam("TRV_NW_Terrace_Ledge", "TRV_Tier3_HighTerrace") {
		t.Fatal("NW_Terrace_Ledge must not connect directly to Tier3_HighTerrace")
	}

	// All 5 spawn points and 9 stage entities resolve within 1mm vertically.
	for spID, tr := range coastal.SpawnPoints {
		py := tr.Position.Y
		_, gotY, ok := tw.ResolvePoint(tr.Position.X, tr.Position.Z, &py, 0.25)
		if !ok {
			t.Errorf("spawn %q at %+v did not resolve onto any traversal surface", spID, tr.Position)
			continue
		}
		if math.Abs(gotY-tr.Position.Y) > 1e-3 {
			t.Errorf("spawn %q elevation mismatch: got %.4f, want %.4f", spID, gotY, tr.Position.Y)
		}
	}
	entityCount := 0
	for id := range ecs.NewQuery(ecs.Comp[stage.IdentityComponent]()).Iter(coastal.ECS) {
		entityCount++
		tr, ok := coastal.WorldTransform(id)
		if !ok {
			t.Errorf("missing WorldTransform for entity %s", id)
			continue
		}
		py := tr.Position.Y
		_, gotY, ok := tw.ResolvePoint(tr.Position.X, tr.Position.Z, &py, 0.25)
		if !ok {
			t.Errorf("entity %s at %+v did not resolve onto any traversal surface", id, tr.Position)
			continue
		}
		if math.Abs(gotY-tr.Position.Y) > 1e-3 {
			t.Errorf("entity %s elevation mismatch: got %.4f, want %.4f", id, gotY, tr.Position.Y)
		}
	}
	if entityCount != 19 {
		t.Fatalf("expected 19 authored stage entities, got %d", entityCount)
	}

	// Declared seam allowlist rejects invalid/non-meeting pair.
	trvPath := filepath.Join("..", "..", "..", "..", "data", "stages", "coastal_town_square", "traversal.glb")
	if _, err := spatial.LoadTraversalGLB(trvPath, []spatial.TraversalSeamDef{
		{Source: "TRV_NW_Terrace_Ledge", Destination: "TRV_Tier3_HighTerrace"},
	}); err == nil {
		t.Fatal("expected error for declared seam lacking exact 1mm shared edge")
	}

	// Declared seam allowlist can validly restrict seams.
	filtered, err := spatial.LoadTraversalGLB(trvPath, []spatial.TraversalSeamDef{
		{Source: "TRV_Grand_Stairs", Destination: "TRV_Tier2_Plaza"},
		{Source: "TRV_Grand_Stairs", Destination: "TRV_Tier3_HighTerrace"},
	})
	if err != nil {
		t.Fatalf("filtered LoadTraversalGLB failed: %v", err)
	}
	if len(filtered.Seams) != 2 {
		t.Fatalf("expected 2 filtered seams, got %d", len(filtered.Seams))
	}
}
