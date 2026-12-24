package progression

import (
	"errors"
	"testing"
)

func newCatalogWithSyntheticTechniques(t *testing.T) *Catalog {
	t.Helper()
	cat := DefaultCatalog()
	cat.Techniques = map[TechniqueID]TechniqueDef{
		"test_blade_reactive": {
			ID:                        "test_blade_reactive",
			Name:                      "Test Blade Reactive",
			Description:               "Synthetic blade technique for unit tests.",
			DisciplineIDs:             []DisciplineID{DisciplineBlades},
			Requirements:              []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 263}},
			Lifecycle:                 LifecycleReactive,
			Resource:                  ResourceStamina,
			GlobalCost:                30,
			Allocations:               []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 20}},
			RequiredWeaponDisciplines: []DisciplineID{DisciplineBlades},
		},
		"test_arcana_sustained": {
			ID:            "test_arcana_sustained",
			Name:          "Test Arcana Sustained",
			Description:   "Synthetic sustained technique for unit tests.",
			DisciplineIDs: []DisciplineID{DisciplineArcana},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineArcana, MinProficiency: 57}},
			Lifecycle:     LifecycleSustained,
			Resource:      ResourceFocus,
			GlobalCost:    20,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineArcana, Amount: 15}},
		},
		"test_stealth_reactive": {
			ID:            "test_stealth_reactive",
			Name:          "Test Stealth Reactive",
			Description:   "Synthetic stealth technique for unit tests.",
			DisciplineIDs: []DisciplineID{DisciplineStealth},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineStealth, MinProficiency: 414}},
			Lifecycle:     LifecycleReactive,
			Resource:      ResourceStamina,
			GlobalCost:    35,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineStealth, Amount: 25}},
		},
		"test_hybrid_strike": {
			ID:                        "test_hybrid_strike",
			Name:                      "Test Hybrid Strike",
			Description:               "Synthetic convergent technique for unit tests.",
			DisciplineIDs:             []DisciplineID{DisciplineBlades, DisciplineStealth},
			Requirements:              []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 458}, {DisciplineID: DisciplineStealth, MinProficiency: 458}},
			Lifecycle:                 LifecycleOneTime,
			Resource:                  ResourceStamina,
			GlobalCost:                50,
			Allocations:               []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 25}, {DisciplineID: DisciplineStealth, Amount: 25}},
			RequiredWeaponDisciplines: []DisciplineID{DisciplineBlades},
		},
		"test_restoration_passive": {
			ID:            "test_restoration_passive",
			Name:          "Test Restoration Passive",
			Description:   "Synthetic passive technique for unit tests.",
			DisciplineIDs: []DisciplineID{DisciplineRestoration},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineRestoration, MinProficiency: 911}},
			Lifecycle:     LifecyclePassive,
			Resource:      ResourceFocus,
			GlobalCost:    50,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineRestoration, Amount: 35}},
		},
	}
	for i := range cat.Nodes {
		switch cat.Nodes[i].ID {
		case "blades_riposte", "blades_flowing_cut":
			cat.Nodes[i].TechniqueIDs = []TechniqueID{"test_blade_reactive"}
		case "arcana_light_orb":
			cat.Nodes[i].TechniqueIDs = []TechniqueID{"test_arcana_sustained"}
		case "stealth_shadow_step":
			cat.Nodes[i].TechniqueIDs = []TechniqueID{"test_stealth_reactive"}
		case "seam_blades__stealth_vital_strike":
			cat.Nodes[i].TechniqueIDs = []TechniqueID{"test_hybrid_strike"}
		case "restoration_miracle_of_breath":
			cat.Nodes[i].TechniqueIDs = []TechniqueID{"test_restoration_passive"}
		}
	}
	if err := cat.Validate(); err != nil {
		t.Fatalf("synthetic catalog Validate failed: %v", err)
	}
	return cat
}

func TestDefaultCatalogStructure(t *testing.T) {
	cat := DefaultCatalog()
	if len(cat.Nodes) != 117 {
		t.Fatalf("expected 117 nodes, got %d", len(cat.Nodes))
	}
	if len(cat.Techniques) != 0 {
		t.Fatalf("expected empty default technique registry, got %d", len(cat.Techniques))
	}
	pendingCount := 0
	for _, n := range cat.Nodes {
		if n.PendingDesign {
			pendingCount++
		}
		if len(n.TechniqueIDs) != 0 {
			t.Fatalf("node %q unexpectedly links placeholder techniques %v", n.ID, n.TechniqueIDs)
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
	cat := newCatalogWithSyntheticTechniques(t)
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
	if err := CanDiscoverTechnique(cat, "test_blade_reactive", d, discoveredNodes, discoveredTechs); err != nil {
		t.Fatalf("expected test_blade_reactive discoverable, got %v", err)
	}
	d.Blades = 200
	if err := CanDiscoverTechnique(cat, "test_blade_reactive", d, discoveredNodes, discoveredTechs); !errors.Is(err, ErrTechniqueRequirementsMet) {
		t.Fatalf("expected independent technique req check to fail at Blades 200, got %v", err)
	}

	// Multiple nodes unlock the same technique.
	sources := cat.UnlockSources("test_blade_reactive")
	if len(sources) != 2 {
		t.Fatalf("expected 2 unlock sources for test_blade_reactive, got %v", sources)
	}
}

func TestLoadoutValidationHybridCostAndEquipmentCompatibility(t *testing.T) {
	cat := newCatalogWithSyntheticTechniques(t)
	d := Disciplines{
		Blades:      460, // Adept -> global capacity 75
		Stealth:     460,
		Arcana:      100,
		Restoration: 920, // Elite -> global capacity 100
	}
	discovered := map[TechniqueID]bool{
		"test_blade_reactive":      true, // global 30, blades 20
		"test_arcana_sustained":    true, // global 20, arcana 15
		"test_stealth_reactive":    true, // global 35, stealth 25
		"test_hybrid_strike":       true, // hybrid: global 50 ONCE, blades 25 + stealth 25
		"test_restoration_passive": true, // global 50, restoration 35
	}

	// Must be at a Place of Contemplation.
	if err := ValidateLoadout(cat, []TechniqueID{"test_arcana_sustained"}, d, discovered, false); !errors.Is(err, ErrNotAtPlaceOfContemplation) {
		t.Fatalf("expected ErrNotAtPlaceOfContemplation, got %v", err)
	}

	// Hybrid technique counts GlobalCost ONCE (50 + 30 + 20 = 100 == capacity 100).
	validHybrid := []TechniqueID{"test_hybrid_strike", "test_blade_reactive", "test_arcana_sustained"}
	if err := ValidateLoadout(cat, validHybrid, d, discovered, true); err != nil {
		t.Fatalf("expected valid hybrid loadout using 100/100 capacity, got %v", err)
	}

	// Duplicate technique rejected.
	if err := ValidateLoadout(cat, []TechniqueID{"test_arcana_sustained", "test_arcana_sustained"}, d, discovered, true); !errors.Is(err, ErrDuplicateTechnique) {
		t.Fatalf("expected ErrDuplicateTechnique, got %v", err)
	}

	// Global capacity exceeded (50 + 50 + 20 = 120 > 100).
	if err := ValidateLoadout(cat, []TechniqueID{"test_hybrid_strike", "test_restoration_passive", "test_arcana_sustained"}, d, discovered, true); !errors.Is(err, ErrGlobalCapacityExceeded) {
		t.Fatalf("expected ErrGlobalCapacityExceeded, got %v", err)
	}

	// Per-discipline allocation exceeded.
	lowBlades := d
	lowBlades.Blades = 458
	lowBlades.Arcana = 100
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
	six := []TechniqueID{"test_blade_reactive", "test_arcana_sustained", "test_stealth_reactive", "test_hybrid_strike", "test_restoration_passive", "tech_test_heavy_alloc"}
	if err := ValidateLoadout(cat, six, d, discovered, true); !errors.Is(err, ErrTooManyTechniques) {
		t.Fatalf("expected ErrTooManyTechniques, got %v", err)
	}

	// Equipment compatibility: blade technique requires blades; equipping heavy_arms makes it unusable but leaves it equipped.
	bladeTech, _ := cat.Technique("test_blade_reactive")
	if ok, _ := CheckTechniqueEquipmentCompatibility(bladeTech, DisciplineBlades); !ok {
		t.Fatal("expected test_blade_reactive usable with blades")
	}
	if ok, _ := CheckTechniqueEquipmentCompatibility(bladeTech, DisciplineHeavyArms); ok {
		t.Fatal("expected test_blade_reactive unusable with heavy_arms")
	}

	// Sustained technique toggling & independent active effects.
	state := NewCharacterState()
	state.ActiveEffects = []ActiveTechniqueEffect{{TechniqueID: "test_restoration_passive", RemainingMs: 25000}}
	state.ApplyLoadout([]TechniqueID{"test_arcana_sustained"})
	if err := state.ToggleSustained(cat, "test_arcana_sustained", true, DisciplineBlades); err != nil {
		t.Fatalf("expected ToggleSustained on succeeded, got %v", err)
	}
	if !state.ActiveSustained["test_arcana_sustained"] {
		t.Fatal("expected test_arcana_sustained active")
	}
	// Swapping loadout does NOT cancel existing ActiveEffects.
	state.ApplyLoadout([]TechniqueID{"test_blade_reactive"})
	if len(state.ActiveEffects) != 1 || state.ActiveEffects[0].RemainingMs != 25000 {
		t.Fatalf("expected ActiveEffects to persist across loadout change, got %+v", state.ActiveEffects)
	}
	if state.ActiveSustained["test_arcana_sustained"] {
		t.Fatal("expected unequipped sustained technique to be deactivated")
	}
}
