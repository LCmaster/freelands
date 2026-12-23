package progression

import (
	"fmt"
	"strings"
)

type pureNodeSpec struct {
	name         string
	req          uint16
	isPassive    bool
	techniqueIDs []TechniqueID
}

type seamNodeSpec struct {
	name         string
	req          uint16
	isPassive    bool
	techniqueIDs []TechniqueID
}

func slugify(name string) string {
	var b strings.Builder
	lastUnderscore := true
	for _, r := range strings.ToLower(name) {
		if r == '\'' {
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.TrimRight(b.String(), "_")
}

var defaultPureSpecs = map[DisciplineID][]pureNodeSpec{
	DisciplineHeavyArms: {
		{name: "Cleave", req: 0},
		{name: "Overhead Smash", req: 87},
		{name: "Iron Grip", req: 146, isPassive: true},
		{name: "Sundering Blow", req: 214},
		{name: "Sweeping Arc", req: 312},
		{name: "Earthshaker", req: 418},
		{name: "Momentum Carry", req: 513, isPassive: true},
		{name: "Crushing Verdict", req: 664},
		{name: "Titan's Fall", req: 857},
	},
	DisciplineBlades: {
		{name: "Quick Slash", req: 0},
		{name: "Feint", req: 92},
		{name: "Edge Alignment", req: 154, isPassive: true},
		{name: "Riposte", req: 263, techniqueIDs: []TechniqueID{"tech_riposte"}},
		{name: "Lunge", req: 348},
		{name: "Flowing Cut", req: 456, techniqueIDs: []TechniqueID{"tech_riposte"}},
		{name: "Disrupting Strike", req: 558},
		{name: "Thousand Cuts", req: 672},
		{name: "Master Stroke", req: 861},
	},
	DisciplineStealth: {
		{name: "Low Profile", req: 0},
		{name: "Distract", req: 61},
		{name: "Soft Step", req: 118, isPassive: true},
		{name: "Smoke Veil", req: 209},
		{name: "Backstab", req: 307},
		{name: "Shadow Step", req: 414, techniqueIDs: []TechniqueID{"tech_shadow_step"}},
		{name: "Blindspot", req: 546, isPassive: true},
		{name: "Vanish", req: 694},
		{name: "Phantom Presence", req: 893},
	},
	DisciplineMarksmanship: {
		{name: "Steady Aim", req: 0},
		{name: "Snap Shot", req: 84},
		{name: "Breath Control", req: 141, isPassive: true},
		{name: "Piercing Arrow", req: 246},
		{name: "Pinning Shot", req: 354},
		{name: "Volley", req: 443},
		{name: "Ricochet", req: 516},
		{name: "Deadeye", req: 658},
		{name: "Heartseeker", req: 847},
	},
	DisciplineWildcraft: {
		{name: "Track Spoor", req: 0},
		{name: "Forage", req: 54},
		{name: "Trail Sense", req: 149, isPassive: true},
		{name: "Snare", req: 207},
		{name: "Herbal Poultice", req: 296},
		{name: "Camouflage", req: 409},
		{name: "Beast Call", req: 508},
		{name: "Briar Surge", req: 706},
		{name: "Apex Instinct", req: 914},
	},
	DisciplineArtifice: {
		{name: "Caltrops", req: 0},
		{name: "Oil Flask", req: 96},
		{name: "Field Repair", req: 157, isPassive: true},
		{name: "Flash Powder", req: 242},
		{name: "Tripwire", req: 316},
		{name: "Alchemical Bomb", req: 462},
		{name: "Clockwork Decoy", req: 544},
		{name: "Volatile Coating", req: 667},
		{name: "Masterwork Detonation", req: 853},
	},
	DisciplineArcana: {
		{name: "Spark", req: 0},
		{name: "Light Orb", req: 57, techniqueIDs: []TechniqueID{"tech_light_orb"}},
		{name: "Mana Sense", req: 114, isPassive: true},
		{name: "Arcane Bolt", req: 211},
		{name: "Force Push", req: 344},
		{name: "Blink", req: 417},
		{name: "Spell Ward", req: 552},
		{name: "Rift Tear", req: 689},
		{name: "Astral Convergence", req: 904},
	},
	DisciplineRestoration: {
		{name: "Mend", req: 0},
		{name: "Soothe", req: 93},
		{name: "Second Wind", req: 152, isPassive: true},
		{name: "Purify", req: 248},
		{name: "Revitalize", req: 357},
		{name: "Sanctuary", req: 451},
		{name: "Lifebond", req: 563},
		{name: "Mass Renewal", req: 714},
		{name: "Miracle of Breath", req: 911, techniqueIDs: []TechniqueID{"tech_miracle_of_breath"}},
	},
}

var defaultSeamSpecs = map[SeamID][]seamNodeSpec{
	"blades__stealth": {
		{name: "Hamstring", req: 256},
		{name: "Throat Cut", req: 349},
		{name: "Vital Strike", req: 458, techniqueIDs: []TechniqueID{"tech_vital_strike"}},
		{name: "Dance of Shadows", req: 848},
	},
	"stealth__marksmanship": {
		{name: "Silent Draw", req: 208},
		{name: "Ambush Shot", req: 311},
		{name: "Ghost Arrow", req: 406},
		{name: "Unseen Execution", req: 812},
	},
	"marksmanship__wildcraft": {
		{name: "Barbed Arrow", req: 247},
		{name: "Hunter's Mark", req: 346},
		{name: "Thorn Volley", req: 454},
		{name: "Windrunner's Eye", req: 856},
	},
	"wildcraft__artifice": {
		{name: "Venomous Snare", req: 216},
		{name: "Spore Flask", req: 309},
		{name: "Acidic Briar", req: 512},
		{name: "Plague Alchemist", req: 896},
	},
	"artifice__arcana": {
		{name: "Runed Caltrops", req: 253},
		{name: "Mana Vial", req: 351},
		{name: "Arcane Mine", req: 448},
		{name: "Aether Construct", req: 844},
	},
	"arcana__restoration": {
		{name: "Mana Mend", req: 204},
		{name: "Ward of Light", req: 297},
		{name: "Leyline Sanctuary", req: 496},
		{name: "Conduit of Grace", req: 903},
	},
}

func defaultTechniques() map[TechniqueID]TechniqueDef {
	return map[TechniqueID]TechniqueDef{
		"tech_riposte": {
			ID:                        "tech_riposte",
			Name:                      "Riposte",
			Description:               "Blade counter-technique requiring a blade weapon equipped to remain usable.",
			DisciplineIDs:             []DisciplineID{DisciplineBlades},
			Requirements:              []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 263}},
			Lifecycle:                 LifecycleReactive,
			Resource:                  ResourceStamina,
			GlobalCost:                30,
			Allocations:               []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 20}},
			RequiredWeaponDisciplines: []DisciplineID{DisciplineBlades},
			EffectDefined:             false,
		},
		"tech_light_orb": {
			ID:            "tech_light_orb",
			Name:          "Light Orb",
			Description:   "Sustained arcane illumination technique that can be toggled on and off.",
			DisciplineIDs: []DisciplineID{DisciplineArcana},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineArcana, MinProficiency: 57}},
			Lifecycle:     LifecycleSustained,
			Resource:      ResourceFocus,
			GlobalCost:    20,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineArcana, Amount: 15}},
			EffectDefined: false,
		},
		"tech_shadow_step": {
			ID:            "tech_shadow_step",
			Name:          "Shadow Step",
			Description:   "Reactive stealth technique; runtime combat effect pending finalization.",
			DisciplineIDs: []DisciplineID{DisciplineStealth},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineStealth, MinProficiency: 414}},
			Lifecycle:     LifecycleReactive,
			Resource:      ResourceStamina,
			GlobalCost:    35,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineStealth, Amount: 25}},
			EffectDefined: false,
		},
		"tech_vital_strike": {
			ID:                        "tech_vital_strike",
			Name:                      "Vital Strike",
			Description:               "Convergent Blades — Stealth strike. Global specialization cost is counted once while allocating across both disciplines.",
			DisciplineIDs:             []DisciplineID{DisciplineBlades, DisciplineStealth},
			Requirements:              []DisciplineRequirement{{DisciplineID: DisciplineBlades, MinProficiency: 458}, {DisciplineID: DisciplineStealth, MinProficiency: 458}},
			Lifecycle:                 LifecycleOneTime,
			Resource:                  ResourceStamina,
			GlobalCost:                50,
			Allocations:               []DisciplineAllocation{{DisciplineID: DisciplineBlades, Amount: 25}, {DisciplineID: DisciplineStealth, Amount: 25}},
			RequiredWeaponDisciplines: []DisciplineID{DisciplineBlades},
			EffectDefined:             false,
		},
		"tech_miracle_of_breath": {
			ID:            "tech_miracle_of_breath",
			Name:          "Miracle of Breath",
			Description:   "Elite Restoration passive technique; runtime effect pending finalization.",
			DisciplineIDs: []DisciplineID{DisciplineRestoration},
			Requirements:  []DisciplineRequirement{{DisciplineID: DisciplineRestoration, MinProficiency: 911}},
			Lifecycle:     LifecyclePassive,
			Resource:      ResourceFocus,
			GlobalCost:    50,
			Allocations:   []DisciplineAllocation{{DisciplineID: DisciplineRestoration, Amount: 35}},
			EffectDefined: false,
		},
	}
}

func formatTenths(v uint16) string {
	return fmt.Sprintf("%d.%d", v/10, v%10)
}

func pureNodeStrata() [9]Stratum {
	return [9]Stratum{Novice, Novice, Novice, Apprentice, Apprentice, Adept, Adept, Veteran, Elite}
}

func seamNodeStrata() [4]Stratum {
	return [4]Stratum{Apprentice, Apprentice, Adept, Elite}
}

// DefaultCatalog constructs and validates the canonical 117-node M4 knowledge graph.
// Unarmed pure nodes (9) and the three redesigned seams (12) are preserved structurally
// with PendingDesign = true and no invented content or requirements.
func DefaultCatalog() *Catalog {
	meta := AllDisciplineMeta()
	metaByID := make(map[DisciplineID]DisciplineMeta, 9)
	for _, m := range meta {
		metaByID[m.ID] = m
	}

	nodes := make([]KnowledgeNode, 0, 117)
	pureIDsByDisc := make(map[DisciplineID][]NodeID, 9)
	pendingPureStrata := pureNodeStrata()

	for _, dID := range AllDisciplines() {
		dm := metaByID[dID]
		specs, defined := defaultPureSpecs[dID]
		if !defined {
			ids := make([]NodeID, 9)
			for i := 0; i < 9; i++ {
				id := NodeID(fmt.Sprintf("%s_pending_%d", dID, i+1))
				ids[i] = id
				st := pendingPureStrata[i]
				nodes = append(nodes, KnowledgeNode{
					ID:                  id,
					Name:                fmt.Sprintf("%s Node %d (Pending)", dm.Name, i+1),
					ShortSummary:        "Pending design — final node definition and requirements are not yet finalized.",
					Description:         fmt.Sprintf("Structural %s %s slot preserved in the 117-node knowledge graph. Final name, requirements, and linked techniques await design approval.", dm.Name, st.String()),
					Stratum:             st,
					PendingDesign:       true,
					DisciplineIDs:       []DisciplineID{dID},
					Requirements:        nil,
					PrerequisiteNodeIDs: nil,
					TechniqueIDs:        nil,
				})
			}
			pureIDsByDisc[dID] = ids
			continue
		}

		ids := make([]NodeID, len(specs))
		for i, spec := range specs {
			ids[i] = NodeID(fmt.Sprintf("%s_%s", dID, slugify(spec.name)))
		}
		pureIDsByDisc[dID] = ids

		for i, spec := range specs {
			st, _ := StratumFor(spec.req)
			var prereqs []NodeID
			var related []NodeID
			if i == 1 || i == 2 {
				prereqs = []NodeID{ids[0]}
			} else if i == 3 {
				prereqs = []NodeID{ids[1], ids[2]}
			} else if i == 4 {
				prereqs = []NodeID{ids[3]}
			} else if i == 5 || i == 6 {
				prereqs = []NodeID{ids[4]}
			} else if i == 7 {
				prereqs = []NodeID{ids[5], ids[6]}
			} else if i == 8 {
				prereqs = []NodeID{ids[7]}
			}
			if i == 2 {
				related = []NodeID{ids[1]}
			}
			displayReq := formatTenths(spec.req)
			passiveText := ""
			if spec.isPassive {
				passiveText = " Classified as a passive (P) node."
			}
			nodes = append(nodes, KnowledgeNode{
				ID:                  ids[i],
				Name:                spec.name,
				ShortSummary:        fmt.Sprintf("%s discovery node (req. %s).", dm.Name, displayReq),
				Description:         fmt.Sprintf("%s knowledge node requiring %s proficiency %s.%s", dm.Name, dm.Name, displayReq, passiveText),
				Stratum:             st,
				IsPassive:           spec.isPassive,
				DisciplineIDs:       []DisciplineID{dID},
				Requirements:        []DisciplineRequirement{{DisciplineID: dID, MinProficiency: spec.req}},
				PrerequisiteNodeIDs: prereqs,
				RelatedNodeIDs:      related,
				TechniqueIDs:        spec.techniqueIDs,
			})
		}
	}

	pendingSeamStrata := seamNodeStrata()
	for _, seam := range AllSeams() {
		leftMeta := metaByID[seam.LeftID]
		rightMeta := metaByID[seam.RightID]
		specs, defined := defaultSeamSpecs[seam.ID]
		if !defined {
			for i := 0; i < 4; i++ {
				st := pendingSeamStrata[i]
				nodes = append(nodes, KnowledgeNode{
					ID:            NodeID(fmt.Sprintf("seam_%s_pending_%d", seam.ID, i+1)),
					Name:          fmt.Sprintf("%s %d (Pending)", seam.ArchetypeName, i+1),
					ShortSummary:  "Pending redesign — Defense replacement seam node awaits finalization.",
					Description:   fmt.Sprintf("Structural %s — %s (%s) %s slot preserved in the 117-node knowledge graph. Final content and requirements await design approval.", leftMeta.Name, rightMeta.Name, seam.ArchetypeName, st.String()),
					Stratum:       st,
					PendingDesign: true,
					DisciplineIDs: []DisciplineID{seam.LeftID, seam.RightID},
					SeamID:        seam.ID,
				})
			}
			continue
		}

		leftIDs := pureIDsByDisc[seam.LeftID]
		rightIDs := pureIDsByDisc[seam.RightID]
		seamIDs := make([]NodeID, len(specs))
		for i, spec := range specs {
			seamIDs[i] = NodeID(fmt.Sprintf("seam_%s_%s", seam.ID, slugify(spec.name)))
		}
		for i, spec := range specs {
			st, _ := StratumFor(spec.req)
			var prereqs []NodeID
			var related []NodeID
			switch i {
			case 0:
				prereqs = []NodeID{leftIDs[1], rightIDs[1]}
			case 1:
				prereqs = []NodeID{seamIDs[0]}
			case 2:
				prereqs = []NodeID{seamIDs[1]}
			case 3:
				prereqs = []NodeID{seamIDs[2], leftIDs[7], rightIDs[7]}
				related = []NodeID{leftIDs[8], rightIDs[8]}
			}
			displayReq := formatTenths(spec.req)
			nodes = append(nodes, KnowledgeNode{
				ID:            seamIDs[i],
				Name:          spec.name,
				ShortSummary:  fmt.Sprintf("%s seam node (req. %s in both).", seam.ArchetypeName, displayReq),
				Description:   fmt.Sprintf("Adjacent-seam node on %s — %s (%s: %s). Independently requires %s %s and %s %s.", leftMeta.Name, rightMeta.Name, seam.ArchetypeName, seam.Theme, leftMeta.Name, displayReq, rightMeta.Name, displayReq),
				Stratum:       st,
				IsPassive:     spec.isPassive,
				DisciplineIDs: []DisciplineID{seam.LeftID, seam.RightID},
				SeamID:        seam.ID,
				Requirements: []DisciplineRequirement{
					{DisciplineID: seam.LeftID, MinProficiency: spec.req},
					{DisciplineID: seam.RightID, MinProficiency: spec.req},
				},
				PrerequisiteNodeIDs: prereqs,
				RelatedNodeIDs:      related,
				TechniqueIDs:        spec.techniqueIDs,
			})
		}
	}

	cat := &Catalog{
		Disciplines: AllDisciplineMeta(),
		Seams:       AllSeams(),
		Nodes:       nodes,
		Techniques:  defaultTechniques(),
	}
	if err := cat.Validate(); err != nil {
		panic(fmt.Sprintf("invalid default progression catalog: %v", err))
	}
	return cat
}
