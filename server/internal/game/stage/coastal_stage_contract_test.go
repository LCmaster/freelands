package stage_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
)

type coastalMarkersDoc struct {
	CoordinateConversion string `json:"coordinate_conversion"`
	Markers              []struct {
		Name               string         `json:"name"`
		Parent             *string        `json:"parent"`
		FreelandsWorldPos  [3]float64     `json:"freelands_world_pos_yup"`
		FreelandsWorldQuat [4]float64     `json:"freelands_world_quat_xyzw"`
		CustomProperties   map[string]any `json:"custom_properties"`
	} `json:"markers"`
}

func loadCoastalMarkers(t *testing.T) coastalMarkersDoc {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "coastal-town-square-gameplay", "gameplay-markers.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read gameplay-markers.json at %s: %v", path, err)
	}
	var doc coastalMarkersDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal gameplay-markers.json: %v", err)
	}
	return doc
}

func TestCoastalTownSquareMarkersAgainstArchetypeCatalog(t *testing.T) {
	doc := loadCoastalMarkers(t)
	if len(doc.Markers) != 16 {
		t.Fatalf("expected 16 authored markers, got %d", len(doc.Markers))
	}

	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}

	expectedSpawns := map[string]bool{
		"default":                     false,
		"north_gate":                  false,
		"inn_entrance":                false,
		"outfitter_entrance":          false,
		"contemplation_hall_entrance": false,
	}
	mappedArchetypes := 0

	for _, mk := range doc.Markers {
		if sp, ok := mk.CustomProperties["freelands_spawn_id"].(string); ok && sp != "" {
			if _, expected := expectedSpawns[sp]; !expected {
				t.Errorf("unexpected spawn_id %q on marker %s", sp, mk.Name)
			}
			expectedSpawns[sp] = true
		}

		archRaw, hasArch := mk.CustomProperties["freelands_archetype_id"]
		if mk.Name == "MKR_Landmark_PlazaWell" || mk.Name == "MKR_Landmark_HarborGate" {
			if hasArch && archRaw != "" {
				t.Errorf("unresolved landmark %s must not invent an archetype_id, got %v", mk.Name, archRaw)
			}
			continue
		}
		if archID, ok := archRaw.(string); ok && archID != "" {
			mappedArchetypes++
			if _, exists := stageCatalog.Archetypes[archID]; !exists {
				t.Errorf("marker %s references unknown archetype %q", mk.Name, archID)
			}
		}
	}

	for sp, found := range expectedSpawns {
		if !found {
			t.Errorf("missing expected spawn marker %q", sp)
		}
	}
	if mappedArchetypes != 9 {
		t.Fatalf("expected 9 archetype-mapped markers, got %d", mappedArchetypes)
	}
}

// TestCurrentStageBoundsClampExposesNegativeCoordinateGap documents and pins the current
// Stage.ClampPosition / Stage.IsInBounds behavior until server-side change S1 lands.
func TestCurrentStageBoundsClampExposesNegativeCoordinateGap(t *testing.T) {
	s := stage.New(
		stage.NewStageID(),
		"coastal_town_square_probe",
		"Coastal Town Square Probe",
		137.7,
		123.46,
		nil,
		nil,
	)

	// MKR_Spawn_InnEntrance: (-14.6, 3.0, -7.6) in Freelands Y-up space.
	innSpawn := stage.Vec3{X: -14.6, Y: 3.0, Z: -7.6}
	if s.IsInBounds(innSpawn) {
		t.Fatalf("expected current [0, Width] x [0, Height] bounds to reject negative Inn spawn %+v", innSpawn)
	}
	clampedInn := s.ClampPosition(innSpawn)
	if clampedInn.X != 0 || clampedInn.Z != 0 || clampedInn.Y != 3.0 {
		t.Fatalf("expected current ClampPosition to clamp Inn spawn to (0, 3, 0), got %+v", clampedInn)
	}

	// MKR_Spawn_ContemplationHallEntrance: (8.8, 6.0, -24.5) in Freelands Y-up space.
	hallSpawn := stage.Vec3{X: 8.8, Y: 6.0, Z: -24.5}
	if s.IsInBounds(hallSpawn) {
		t.Fatalf("expected current [0, Width] x [0, Height] bounds to reject negative Hall spawn %+v", hallSpawn)
	}
	clampedHall := s.ClampPosition(hallSpawn)
	if clampedHall.X != 8.8 || clampedHall.Z != 0 || clampedHall.Y != 6.0 {
		t.Fatalf("expected current ClampPosition to clamp Hall spawn Z to 0, got %+v", clampedHall)
	}
}

func TestCoastalStage_S1_ExplicitMinMaxBounds(t *testing.T) {
	t.Skip("Blocked on server-side implementation S1: Stage needs explicit MinX/MaxX/MinZ/MaxZ bounds")
}

func TestCoastalStage_S2_CollisionBlocksWallsAndWater(t *testing.T) {
	t.Skip("Blocked on server-side implementation S2: server does not yet load collision.glb OBB/cylinder blockers")
}

func TestCoastalStage_S3_TraversalMultiElevationAndSeams(t *testing.T) {
	t.Skip("Blocked on server-side implementation S3: server does not yet load traversal.glb surfaces or explicit seam edges")
}

func TestCoastalStage_S4_ElevationAwareInteractionAndLoot(t *testing.T) {
	t.Skip("Blocked on server-side implementation S4: ResolveInteractable/attack/loot/AI are XZ-only or reset Y=0")
}

func TestCoastalStage_S5_StageLoadMetadata(t *testing.T) {
	t.Skip("Blocked on server-side implementation S5: coastal_town_square.json and LoadStagePayload extensions not yet added")
}
