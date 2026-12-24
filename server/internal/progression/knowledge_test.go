package progression

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newCatalogWithSyntheticTechniques(t *testing.T) *Catalog {
	t.Helper()
	cat := DefaultCatalog()
	cat.Techniques = map[TechniqueID]TechniqueDef{
		"/blades/quick_slash": {
			ID:            "/blades/quick_slash",
			Name:          "Quick Slash",
			Stratum:       Novice,
			DisciplineIDs: []DisciplineID{DisciplineBlades},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 0}},
			Lifecycle:     LifecycleOneTime,
			Resource:      ResourceStamina,
			ResourceCost:  15,
			GlobalCost:    10,
		},
		"/blades/feint": {
			ID:                       "/blades/feint",
			Name:                     "Feint",
			Stratum:                  Novice,
			DisciplineIDs:            []DisciplineID{DisciplineBlades},
			Requirements:             []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 92}},
			PrerequisiteTechniqueIDs: []TechniqueID{"/blades/quick_slash"},
			Lifecycle:                LifecycleOneTime,
			Resource:                 ResourceStamina,
			ResourceCost:             10,
			GlobalCost:               10,
		},
		"/blades/riposte": {
			ID:                        "/blades/riposte",
			Name:                      "Riposte",
			Description:               "Synthetic blade technique for unit tests.",
			Stratum:                   Apprentice,
			DisciplineIDs:             []DisciplineID{DisciplineBlades},
			Requirements:              []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 263}},
			PrerequisiteTechniqueIDs:  []TechniqueID{"/blades/feint"},
			Lifecycle:                 LifecycleReactive,
			Resource:                  ResourceStamina,
			ResourceCost:              15,
			GlobalCost:                30,
			Allocations:               []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 20}},
			RequiredWeaponDisciplines: []DisciplineID{DisciplineBlades},
		},
		"/stealth/distract": {
			ID:            "/stealth/distract",
			Name:          "Distract",
			Stratum:       Novice,
			DisciplineIDs: []DisciplineID{DisciplineStealth},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineStealth, MinProficiency: 61}},
			Lifecycle:     LifecycleOneTime,
			Resource:      ResourceStamina,
			GlobalCost:    10,
		},
		"/seams/blades__stealth/hamstring": {
			ID:                        "/seams/blades__stealth/hamstring",
			Name:                      "Hamstring",
			Description:               "Synthetic convergent technique for unit tests.",
			Stratum:                   Apprentice,
			DisciplineIDs:             []DisciplineID{DisciplineBlades, DisciplineStealth},
			SeamID:                    "blades__stealth",
			Requirements:              []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 256}, {DisciplineID: DisciplineStealth, MinProficiency: 256}},
			PrerequisiteTechniqueIDs:  []TechniqueID{"/blades/feint", "/stealth/distract"},
			Lifecycle:                 LifecycleOneTime,
			Resource:                  ResourceStamina,
			GlobalCost:                50,
			Allocations:               []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 25}, {DisciplineID: DisciplineStealth, Amount: 25}},
			RequiredWeaponDisciplines: []DisciplineID{DisciplineBlades},
		},
		"/arcana/sustained": {
			ID:            "/arcana/sustained",
			Name:          "Test Arcana Sustained",
			Description:   "Synthetic sustained technique for unit tests.",
			Stratum:       Novice,
			DisciplineIDs: []DisciplineID{DisciplineArcana},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineArcana, MinProficiency: 57}},
			Lifecycle:     LifecycleSustained,
			Resource:      ResourceFocus,
			GlobalCost:    20,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineArcana, Amount: 15}},
		},
		"/restoration/passive": {
			ID:            "/restoration/passive",
			Name:          "Test Restoration Passive",
			Description:   "Synthetic passive technique for unit tests.",
			Stratum:       Elite,
			DisciplineIDs: []DisciplineID{DisciplineRestoration},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineRestoration, MinProficiency: 911}},
			Lifecycle:     LifecyclePassive,
			Resource:      ResourceFocus,
			GlobalCost:    50,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineRestoration, Amount: 35}},
		},
	}
	if err := cat.Validate(); err != nil {
		t.Fatalf("synthetic catalog Validate failed: %v", err)
	}
	return cat
}

func TestDefaultCatalogEmpty(t *testing.T) {
	cat := DefaultCatalog()
	if len(cat.Techniques) != 0 {
		t.Fatalf("expected 0 default techniques, got %d", len(cat.Techniques))
	}
}

func TestLoadCatalogFromDataDir(t *testing.T) {
	cat, err := LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	if len(cat.Techniques) != 6 {
		t.Fatalf("expected 6 starter techniques, got %d", len(cat.Techniques))
	}
	for _, tech := range cat.Techniques {
		if !tech.EffectDefined || tech.Effect == nil {
			t.Fatalf("expected technique %q to have an effect defined", tech.ID)
		}
	}

	qs, ok := cat.Technique("/blades/quick_slash")
	if !ok || qs.ResourceCost != 15 || qs.CooldownMs != 4000 {
		t.Fatalf("unexpected /blades/quick_slash: %+v (ok=%v)", qs, ok)
	}
	ea, ok := cat.Technique("/blades/edge_alignment")
	if !ok || len(ea.PrerequisiteTechniqueIDs) != 1 || ea.PrerequisiteTechniqueIDs[0] != "/blades/quick_slash" {
		t.Fatalf("unexpected /blades/edge_alignment: %+v (ok=%v)", ea, ok)
	}
	sb, ok := cat.Technique("/unarmed/steadfast_breath")
	if !ok || sb.Lifecycle != LifecycleSustained || sb.Effect.FocusUpkeepPerSec != 4.5 {
		t.Fatalf("unexpected /unarmed/steadfast_breath: %+v (ok=%v)", sb, ok)
	}
	// Verify mastery discounts apply cleanly: Blades reduces Stamina, Restoration reduces Focus,
	// while Unarmed reduces Stamina only (not Focus upkeep).
	if got := EffectiveResourceCost(qs, Disciplines{Blades: 999}); got != 11 {
		t.Fatalf("expected Blades 999 Quick Slash cost 11 (25%% off 15), got %d", got)
	}
	mend, ok := cat.Technique("/restoration/mend")
	if !ok {
		t.Fatal("missing /restoration/mend")
	}
	if got := EffectiveResourceCost(mend, Disciplines{Restoration: 999}); got != 15 {
		t.Fatalf("expected Restoration 999 Mend cost 15 (25%% off 20), got %d", got)
	}
	if got := EffectiveFocusUpkeepPerSec(sb, Disciplines{Unarmed: 999}); got != 4.5 {
		t.Fatalf("expected Unarmed 999 Steadfast Breath Focus upkeep unchanged at 4.5, got %v", got)
	}
}

func TestLoadCatalogResolvesParentDataDir(t *testing.T) {
	root := t.TempDir()
	techDir := filepath.Join(root, "data", "techniques")
	subDir := filepath.Join(root, "server")
	if err := os.MkdirAll(techDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(techDir, "blades.json"), []byte(`{
		"version": 1,
		"discipline": "blades",
		"techniques": [{
			"id": "quick_slash",
			"name": "Quick Slash",
			"description": "Fast cut.",
			"discipline_requirements": [{"discipline_id": "blades", "min_proficiency": 0}],
			"lifecycle": "one_time",
			"resource": "stamina",
			"global_cost": 10,
			"discipline_allocations": []
		}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(subDir)
	cat, err := LoadCatalog("data")
	if err != nil {
		t.Fatalf("LoadCatalog(\"data\") from server subdir failed: %v", err)
	}
	if _, ok := cat.Technique("/blades/quick_slash"); !ok {
		t.Fatalf("expected /blades/quick_slash loaded from ../data/techniques")
	}
}

func TestLoadCatalogSeamAndValidationErrors(t *testing.T) {
	dir := t.TempDir()
	techDir := filepath.Join(dir, "techniques")
	seamsDir := filepath.Join(techDir, "seams")
	if err := os.MkdirAll(seamsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Valid pure + seam files with path-derived IDs.
	if err := os.WriteFile(filepath.Join(techDir, "blades.json"), []byte(`{
		"version": 1,
		"discipline": "blades",
		"techniques": [{
			"id": "quick_slash",
			"name": "Quick Slash",
			"description": "Fast cut.",
			"discipline_requirements": [{"discipline_id": "blades", "min_proficiency": 0}],
			"lifecycle": "one_time",
			"resource": "stamina",
			"global_cost": 10,
			"discipline_allocations": []
		}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seamsDir, "blades__stealth.json"), []byte(`{
		"version": 1,
		"discipline": "blades__stealth",
		"techniques": [{
			"id": "hamstring",
			"name": "Hamstring",
			"description": "Slow the target.",
			"discipline_requirements": [
				{"discipline_id": "blades", "min_proficiency": 200},
				{"discipline_id": "stealth", "min_proficiency": 200}
			],
			"prerequisite_technique_ids": ["/blades/quick_slash"],
			"lifecycle": "one_time",
			"resource": "stamina",
			"global_cost": 20,
			"discipline_allocations": []
		}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cat, err := LoadCatalog(dir)
	if err != nil {
		t.Fatalf("expected valid seam catalog, got %v", err)
	}
	hs, ok := cat.Technique("/seams/blades__stealth/hamstring")
	if !ok || hs.SeamID != "blades__stealth" || len(hs.DisciplineIDs) != 2 {
		t.Fatalf("unexpected seam technique: %+v (ok=%v)", hs, ok)
	}

	// Header/path mismatch must fail.
	badPath := filepath.Join(techDir, "stealth.json")
	if err := os.WriteFile(badPath, []byte(`{"version":1,"discipline":"blades","techniques":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(dir); !errors.Is(err, ErrInvalidCatalog) {
		t.Fatalf("expected ErrInvalidCatalog for header/path mismatch, got %v", err)
	}
	_ = os.Remove(badPath)

	// Local ID containing '/' must fail.
	if err := os.WriteFile(filepath.Join(techDir, "blades.json"), []byte(`{"version":1,"discipline":"blades","techniques":[{"id":"sub/slash","name":"Bad","description":"","discipline_requirements":[],"lifecycle":"one_time","resource":"stamina","global_cost":1,"discipline_allocations":[]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(dir); !errors.Is(err, ErrInvalidCatalog) {
		t.Fatalf("expected ErrInvalidCatalog for slash in local id, got %v", err)
	}

	// Unknown prerequisite must fail.
	if err := os.WriteFile(filepath.Join(techDir, "blades.json"), []byte(`{"version":1,"discipline":"blades","techniques":[{"id":"bad","name":"Bad","description":"","discipline_requirements":[{"discipline_id":"blades","min_proficiency":0}],"prerequisite_technique_ids":["/blades/missing"],"lifecycle":"one_time","resource":"stamina","global_cost":1,"discipline_allocations":[]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(dir); !errors.Is(err, ErrInvalidCatalog) {
		t.Fatalf("expected ErrInvalidCatalog for missing prerequisite, got %v", err)
	}

	// Unknown JSON field must fail.
	if err := os.WriteFile(filepath.Join(techDir, "blades.json"), []byte(`{"version":1,"discipline":"blades","techniques":[],"unknown_field":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(dir); err == nil {
		t.Fatal("expected strict JSON decode error for unknown field")
	}
}

func TestTechniqueDiscoveryRules(t *testing.T) {
	cat := newCatalogWithSyntheticTechniques(t)
	var d Disciplines
	discovered := map[TechniqueID]bool{}

	d.Blades = 263
	// Missing prerequisite check.
	if err := CanDiscoverTechnique(cat, "/blades/feint", d, discovered); !errors.Is(err, ErrTechniquePrerequisitesNotMet) {
		t.Fatalf("expected ErrTechniquePrerequisitesNotMet before quick_slash, got %v", err)
	}

	for _, id := range []TechniqueID{"/blades/quick_slash", "/blades/feint", "/blades/riposte"} {
		if err := CanDiscoverTechnique(cat, id, d, discovered); err != nil {
			t.Fatalf("expected %q discoverable, got %v", id, err)
		}
		discovered[id] = true
	}

	if err := CanDiscoverTechnique(cat, "/blades/riposte", d, discovered); !errors.Is(err, ErrTechniqueAlreadyDiscovered) {
		t.Fatalf("expected ErrTechniqueAlreadyDiscovered, got %v", err)
	}

	d.Stealth = 100
	discovered["/stealth/distract"] = true
	if err := CanDiscoverTechnique(cat, "/seams/blades__stealth/hamstring", d, discovered); !errors.Is(err, ErrTechniqueRequirementsMet) {
		t.Fatalf("expected ErrTechniqueRequirementsMet when Stealth < 256, got %v", err)
	}
	d.Stealth = 256
	if err := CanDiscoverTechnique(cat, "/seams/blades__stealth/hamstring", d, discovered); err != nil {
		t.Fatalf("expected seam technique discoverable with both >= 256, got %v", err)
	}
}

func TestLoadoutValidationHybridCostAndEquipmentCompatibility(t *testing.T) {
	cat := newCatalogWithSyntheticTechniques(t)
	d := Disciplines{
		Blades:      460,
		Stealth:     460,
		Arcana:      100,
		Restoration: 920,
	}
	discovered := map[TechniqueID]bool{
		"/blades/riposte":                   true,
		"/arcana/sustained":                 true,
		"/seams/blades__stealth/hamstring":  true,
		"/restoration/passive":              true,
	}

	if err := ValidateLoadout(cat, []TechniqueID{"/arcana/sustained"}, d, discovered, false); !errors.Is(err, ErrNotAtPlaceOfContemplation) {
		t.Fatalf("expected ErrNotAtPlaceOfContemplation, got %v", err)
	}

	validHybrid := []TechniqueID{"/seams/blades__stealth/hamstring", "/blades/riposte", "/arcana/sustained"}
	if err := ValidateLoadout(cat, validHybrid, d, discovered, true); err != nil {
		t.Fatalf("expected valid hybrid loadout using 100/100 capacity, got %v", err)
	}

	if err := ValidateLoadout(cat, []TechniqueID{"/arcana/sustained", "/arcana/sustained"}, d, discovered, true); !errors.Is(err, ErrDuplicateTechnique) {
		t.Fatalf("expected ErrDuplicateTechnique, got %v", err)
	}

	if err := ValidateLoadout(cat, []TechniqueID{"/seams/blades__stealth/hamstring", "/restoration/passive", "/arcana/sustained"}, d, discovered, true); !errors.Is(err, ErrGlobalCapacityExceeded) {
		t.Fatalf("expected ErrGlobalCapacityExceeded, got %v", err)
	}

	lowBlades := d
	lowBlades.Blades = 458
	lowBlades.Arcana = 100
	cat.Techniques["/blades/heavy_alloc"] = TechniqueDef{
		ID:            "/blades/heavy_alloc",
		Name:          "Test Heavy Alloc",
		DisciplineIDs: []DisciplineID{DisciplineBlades},
		Lifecycle:     LifecycleOneTime,
		Resource:      ResourceStamina,
		GlobalCost:    10,
		Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 500}},
	}
	discovered["/blades/heavy_alloc"] = true
	if err := ValidateLoadout(cat, []TechniqueID{"/blades/heavy_alloc"}, lowBlades, discovered, true); !errors.Is(err, ErrDisciplineAllocExceeded) {
		t.Fatalf("expected ErrDisciplineAllocExceeded, got %v", err)
	}

	cat.Techniques["/arcana/sixth"] = TechniqueDef{
		ID:            "/arcana/sixth",
		Name:          "Test Sixth",
		DisciplineIDs: []DisciplineID{DisciplineArcana},
		Lifecycle:     LifecycleOneTime,
		Resource:      ResourceFocus,
		GlobalCost:    1,
	}
	discovered["/arcana/sixth"] = true
	six := []TechniqueID{"/blades/riposte", "/arcana/sustained", "/seams/blades__stealth/hamstring", "/restoration/passive", "/blades/heavy_alloc", "/arcana/sixth"}
	if err := ValidateLoadout(cat, six, d, discovered, true); !errors.Is(err, ErrTooManyTechniques) {
		t.Fatalf("expected ErrTooManyTechniques, got %v", err)
	}

	bladeTech, _ := cat.Technique("/blades/riposte")
	if ok, _ := CheckTechniqueEquipmentCompatibility(bladeTech, DisciplineBlades); !ok {
		t.Fatal("expected /blades/riposte usable with blades")
	}
	if ok, _ := CheckTechniqueEquipmentCompatibility(bladeTech, DisciplineHeavyArms); ok {
		t.Fatal("expected /blades/riposte unusable with heavy_arms")
	}

	state := NewCharacterState()
	state.ActiveEffects = []ActiveTechniqueEffect{{TechniqueID: "/restoration/passive", RemainingMs: 25000}}
	state.ApplyLoadout([]TechniqueID{"/arcana/sustained"})
	if err := state.ToggleSustained(cat, "/arcana/sustained", true, DisciplineBlades); err != nil {
		t.Fatalf("expected ToggleSustained on succeeded, got %v", err)
	}
	if !state.ActiveSustained["/arcana/sustained"] {
		t.Fatal("expected /arcana/sustained active")
	}
	state.ApplyLoadout([]TechniqueID{"/blades/riposte"})
	if len(state.ActiveEffects) != 1 || state.ActiveEffects[0].RemainingMs != 25000 {
		t.Fatalf("expected ActiveEffects to persist across loadout change, got %+v", state.ActiveEffects)
	}
	if state.ActiveSustained["/arcana/sustained"] {
		t.Fatal("expected unequipped sustained technique to be deactivated")
	}
}

func TestSeamTechniqueCostMultiplierNoDoubleDip(t *testing.T) {
	// Heavy Arms + Blades seam: Blades reduces Stamina cost even though Heavy Arms is listed first.
	haBlades := TechniqueDef{
		ID:            "/seams/heavy_arms__blades/test",
		DisciplineIDs: []DisciplineID{DisciplineHeavyArms, DisciplineBlades},
		Resource:      ResourceStamina,
		ResourceCost:  20,
	}
	if got := EffectiveResourceCost(haBlades, Disciplines{HeavyArms: 999, Blades: 999}); got != 15 {
		t.Fatalf("expected heavy_arms__blades stamina cost 15 (-25%%), got %d", got)
	}

	// Artifice + Arcana seam: Arcana reduces Focus cost even though Artifice is listed first.
	artArc := TechniqueDef{
		ID:            "/seams/artifice__arcana/test",
		DisciplineIDs: []DisciplineID{DisciplineArtifice, DisciplineArcana},
		Resource:      ResourceFocus,
		ResourceCost:  20,
	}
	if got := EffectiveResourceCost(artArc, Disciplines{Artifice: 999, Arcana: 999}); got != 15 {
		t.Fatalf("expected artifice__arcana focus cost 15 (-25%%), got %d", got)
	}

	// Arcana + Restoration seam: both reduce Focus, must cap at the single best -25% discount (no double-dip).
	arcRes := TechniqueDef{
		ID:            "/seams/arcana__restoration/test",
		DisciplineIDs: []DisciplineID{DisciplineArcana, DisciplineRestoration},
		Resource:      ResourceFocus,
		ResourceCost:  20,
		Effect:        &TechniqueEffectDef{Kind: EffectSustainedStaminaRegen, StaminaRegenMultiplier: 0.2, FocusUpkeepPerSec: 4.0},
	}
	if got := EffectiveResourceCost(arcRes, Disciplines{Arcana: 999, Restoration: 999}); got != 15 {
		t.Fatalf("expected arcana__restoration focus cost 15 (no double-dip), got %d", got)
	}
	if got := EffectiveFocusUpkeepPerSec(arcRes, Disciplines{Arcana: 999, Restoration: 999}); got != 3.0 {
		t.Fatalf("expected arcana__restoration focus upkeep 3.0 (no double-dip), got %v", got)
	}

	// Unarmed never reduces Focus upkeep.
	unarmedFocus := TechniqueDef{
		ID:            "/unarmed/test",
		DisciplineIDs: []DisciplineID{DisciplineUnarmed},
		Resource:      ResourceFocus,
		Effect:        &TechniqueEffectDef{Kind: EffectSustainedStaminaRegen, StaminaRegenMultiplier: 0.2, FocusUpkeepPerSec: 4.0},
	}
	if got := EffectiveFocusUpkeepPerSec(unarmedFocus, Disciplines{Unarmed: 999}); got != 4.0 {
		t.Fatalf("expected Unarmed focus upkeep unchanged at 4.0, got %v", got)
	}
}

func TestCharacterStateTickActiveEffects(t *testing.T) {
	state := NewCharacterState()
	state.ActiveEffects = []ActiveTechniqueEffect{
		{TechniqueID: "/blades/a", RemainingMs: 100},
		{TechniqueID: "/blades/b", RemainingMs: 250},
	}
	// Changing loadout leaves active effects intact.
	state.ApplyLoadout([]TechniqueID{"/restoration/mend"})
	if len(state.ActiveEffects) != 2 {
		t.Fatalf("expected 2 active effects after loadout change, got %d", len(state.ActiveEffects))
	}

	if expired := state.TickActiveEffects(50); expired {
		t.Fatal("did not expect expiry after 50ms")
	}
	if state.ActiveEffects[0].RemainingMs != 50 || state.ActiveEffects[1].RemainingMs != 200 {
		t.Fatalf("unexpected remaining ms: %+v", state.ActiveEffects)
	}

	if expired := state.TickActiveEffects(50); !expired {
		t.Fatal("expected first effect to expire at 100ms")
	}
	if len(state.ActiveEffects) != 1 || state.ActiveEffects[0].TechniqueID != "/blades/b" || state.ActiveEffects[0].RemainingMs != 150 {
		t.Fatalf("unexpected remaining effects: %+v", state.ActiveEffects)
	}

	if expired := state.TickActiveEffects(0); expired {
		t.Fatal("expected dtMs=0 to be a no-op")
	}
	if expired := state.TickActiveEffects(200); !expired || len(state.ActiveEffects) != 0 {
		t.Fatalf("expected all effects expired, got expired=%v len=%d", expired, len(state.ActiveEffects))
	}
}
