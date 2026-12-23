package progression

import (
	"errors"
	"testing"
)

func TestDefaultCatalogStructure(t *testing.T) {
	cat := DefaultCatalog()
	if len(cat.Nodes) != 117 {
		t.Fatalf("expected 117 nodes, got %d", len(cat.Nodes))
	}
	pendingCount := 0
	for _, n := range cat.Nodes {
		if n.PendingDesign {
			pendingCount++
		}
		for _, dID := range n.DisciplineIDs {
			if dID == "defense" {
				t.Fatalf("node %q still references removed Defense discipline", n.ID)
			}
		}
	}
	// 9 Unarmed pure nodes + 12 nodes across 3 redesigned seams = 21 pending structural nodes.
	if pendingCount != 21 {
		t.Fatalf("expected 21 pending design nodes, got %d", pendingCount)
	}
}

func TestNodeAndTechniqueDiscoveryRules(t *testing.T) {
	cat := DefaultCatalog()
	var d Disciplines
	discoveredNodes := map[NodeID]bool{}
	discoveredTechs := map[TechniqueID]bool{}

	// Pending design node cannot be discovered.
	if err := CanDiscoverNode(cat, "unarmed_pending_1", d, discoveredNodes); !errors.Is(err, ErrNodePendingDesign) {
		t.Fatalf("expected ErrNodePendingDesign, got %v", err)
	}

	// Discover blades prerequisite chain up to Riposte.
	d.Blades = 263
	for _, id := range []NodeID{"blades_quick_slash", "blades_feint", "blades_edge_alignment", "blades_riposte"} {
		if err := CanDiscoverNode(cat, id, d, discoveredNodes); err != nil {
			t.Fatalf("expected %q discoverable, got %v", id, err)
		}
		discoveredNodes[id] = true
	}

	// Permanent discovery: cannot discover twice.
	if err := CanDiscoverNode(cat, "blades_riposte", d, discoveredNodes); !errors.Is(err, ErrNodeAlreadyDiscovered) {
		t.Fatalf("expected ErrNodeAlreadyDiscovered, got %v", err)
	}

	// Seam node requires BOTH adjacent disciplines independently.
	d.Stealth = 100
	discoveredNodes["stealth_low_profile"] = true
	discoveredNodes["stealth_distract"] = true
	if err := CanDiscoverNode(cat, "seam_blades__stealth_hamstring", d, discoveredNodes); !errors.Is(err, ErrNodeRequirementsNotMet) {
		t.Fatalf("expected ErrNodeRequirementsNotMet when Stealth < 256, got %v", err)
	}
	d.Stealth = 256
	if err := CanDiscoverNode(cat, "seam_blades__stealth_hamstring", d, discoveredNodes); err != nil {
		t.Fatalf("expected seam node discoverable with both >= 256, got %v", err)
	}

	// Technique unlocked by discovered node validates its own proficiency independently.
	if err := CanDiscoverTechnique(cat, "tech_riposte", d, discoveredNodes, discoveredTechs); err != nil {
		t.Fatalf("expected tech_riposte discoverable, got %v", err)
	}
	d.Blades = 200
	if err := CanDiscoverTechnique(cat, "tech_riposte", d, discoveredNodes, discoveredTechs); !errors.Is(err, ErrTechniqueRequirementsMet) {
		t.Fatalf("expected independent technique req check to fail at Blades 200, got %v", err)
	}

	// Multiple nodes unlock the same technique.
	sources := cat.UnlockSources("tech_riposte")
	if len(sources) != 2 {
		t.Fatalf("expected 2 unlock sources for tech_riposte, got %v", sources)
	}
}

func TestLoadoutValidationHybridCostAndEquipmentCompatibility(t *testing.T) {
	cat := DefaultCatalog()
	d := Disciplines{
		Blades:      460, // Adept -> global capacity 75
		Stealth:     460,
		Arcana:      100,
		Restoration: 920, // Elite -> global capacity 100
	}
	discovered := map[TechniqueID]bool{
		"tech_riposte":           true, // global 30, blades 20
		"tech_light_orb":         true, // global 20, arcana 15
		"tech_shadow_step":       true, // global 35, stealth 25
		"tech_vital_strike":      true, // hybrid: global 50 ONCE, blades 25 + stealth 25
		"tech_miracle_of_breath": true, // global 50, restoration 35
	}

	// Must be at a Place of Contemplation.
	if err := ValidateLoadout(cat, []TechniqueID{"tech_light_orb"}, d, discovered, false); !errors.Is(err, ErrNotAtPlaceOfContemplation) {
		t.Fatalf("expected ErrNotAtPlaceOfContemplation, got %v", err)
	}

	// Hybrid technique counts GlobalCost ONCE (50 + 30 + 20 = 100 == capacity 100).
	validHybrid := []TechniqueID{"tech_vital_strike", "tech_riposte", "tech_light_orb"}
	if err := ValidateLoadout(cat, validHybrid, d, discovered, true); err != nil {
		t.Fatalf("expected valid hybrid loadout using 100/100 capacity, got %v", err)
	}

	// Duplicate technique rejected.
	if err := ValidateLoadout(cat, []TechniqueID{"tech_light_orb", "tech_light_orb"}, d, discovered, true); !errors.Is(err, ErrDuplicateTechnique) {
		t.Fatalf("expected ErrDuplicateTechnique, got %v", err)
	}

	// Global capacity exceeded (50 + 50 + 20 = 120 > 100).
	if err := ValidateLoadout(cat, []TechniqueID{"tech_vital_strike", "tech_miracle_of_breath", "tech_light_orb"}, d, discovered, true); !errors.Is(err, ErrGlobalCapacityExceeded) {
		t.Fatalf("expected ErrGlobalCapacityExceeded, got %v", err)
	}

	// Per-discipline allocation exceeded.
	lowBlades := d
	lowBlades.Blades = 458
	lowBlades.Arcana = 100
	// Force allocation check failure by adding a synthetic technique requiring more Blades alloc than current proficiency.
	cat.Techniques["tech_test_heavy_alloc"] = TechniqueDef{
		ID:            "tech_test_heavy_alloc",
		Name:          "Test Heavy Alloc",
		DisciplineIDs: []DisciplineID{DisciplineBlades},
		Lifecycle:     LifecycleOneTime,
		Resource:      ResourceStamina,
		GlobalCost:    10,
		Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 500}},
	}
	discovered["tech_test_heavy_alloc"] = true
	if err := ValidateLoadout(cat, []TechniqueID{"tech_test_heavy_alloc"}, lowBlades, discovered, true); !errors.Is(err, ErrDisciplineAllocExceeded) {
		t.Fatalf("expected ErrDisciplineAllocExceeded, got %v", err)
	}

	// 5-technique limit enforced.
	six := []TechniqueID{"tech_riposte", "tech_light_orb", "tech_shadow_step", "tech_vital_strike", "tech_miracle_of_breath", "tech_test_heavy_alloc"}
	if err := ValidateLoadout(cat, six, d, discovered, true); !errors.Is(err, ErrTooManyTechniques) {
		t.Fatalf("expected ErrTooManyTechniques, got %v", err)
	}

	// Equipment compatibility: Riposte requires blades; equipping heavy_arms makes it unusable but leaves it equipped.
	riposte, _ := cat.Technique("tech_riposte")
	if ok, _ := CheckTechniqueEquipmentCompatibility(riposte, DisciplineBlades); !ok {
		t.Fatal("expected Riposte usable with blades")
	}
	if ok, _ := CheckTechniqueEquipmentCompatibility(riposte, DisciplineHeavyArms); ok {
		t.Fatal("expected Riposte unusable with heavy_arms")
	}

	// Sustained technique toggling & independent active effects.
	state := NewCharacterState()
	state.ActiveEffects = []ActiveTechniqueEffect{{TechniqueID: "tech_miracle_of_breath", RemainingMs: 25000}}
	state.ApplyLoadout([]TechniqueID{"tech_light_orb"})
	if err := state.ToggleSustained(cat, "tech_light_orb", true, DisciplineBlades); err != nil {
		t.Fatalf("expected ToggleSustained on succeeded, got %v", err)
	}
	if !state.ActiveSustained["tech_light_orb"] {
		t.Fatal("expected tech_light_orb active")
	}
	// Swapping loadout does NOT cancel existing ActiveEffects.
	state.ApplyLoadout([]TechniqueID{"tech_riposte"})
	if len(state.ActiveEffects) != 1 || state.ActiveEffects[0].RemainingMs != 25000 {
		t.Fatalf("expected ActiveEffects to persist across loadout change, got %+v", state.ActiveEffects)
	}
	if state.ActiveSustained["tech_light_orb"] {
		t.Fatal("expected unequipped sustained technique to be deactivated")
	}
}
