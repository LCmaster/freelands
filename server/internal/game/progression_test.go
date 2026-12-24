package game

import (
	"context"
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestGameM4ProgressionFlow(t *testing.T) {
	ctx := context.Background()
	bus := events.NewBus()
	defer bus.Close()

	charRepo := character.NewMemoryCharacterStore()
	progStore := character.NewMemoryProgressionStore()
	itemStore := character.NewMemoryItemStore()

	g := New(Options{
		TickRateHz:       20,
		DataDir:          "../../../data",
		DefaultStage:     "town_square",
		ItemStore:        itemStore,
		CharacterRepo:    charRepo,
		ProgressionStore: progStore,
		AwardTable:       progression.AwardTable{WeaponHit: 10, UnarmedHit: 8},
	}, bus)

	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	var lastProg gameevents.PlayerProgressionUpdated
	var hasProg bool
	var lastReject gameevents.ActionRejected
	var hasReject bool
	events.On(bus, func(evt gameevents.PlayerProgressionUpdated) {
		lastProg = evt
		hasProg = true
	})
	events.On(bus, func(evt gameevents.ActionRejected) {
		lastReject = evt
		hasReject = true
	})

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Vanguard",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter: %v", err)
	}
	ch.Disciplines = progression.Disciplines{
		Blades:  263,
		Arcana:  100,
		Stealth: 100,
	}
	if err := charRepo.Create(ctx, ch); err != nil {
		t.Fatalf("charRepo.Create: %v", err)
	}

	sessID := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sessID, Character: ch})
	s := g.stages[g.defaultStageID]
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{
		SessionID:     sessID,
		CorrelationID: "load-1",
		StageID:       uuid.UUID(s.ID),
	})

	if !hasProg {
		t.Fatal("expected initial PlayerProgressionUpdated on stage load")
	}
	if len(g.progressionCatalog.Nodes) != 117 {
		t.Fatalf("expected 117 catalog nodes, got %d", len(g.progressionCatalog.Nodes))
	}
	if len(g.progressionCatalog.Techniques) != 0 {
		t.Fatalf("expected empty default technique registry, got %d", len(g.progressionCatalog.Techniques))
	}
	if lastProg.Catalog != nil {
		t.Fatal("expected dynamic WS player.progression event not to embed the static catalog")
	}
	if lastProg.AtPlaceOfContemplation {
		t.Fatal("expected default spawn (20,0,20) to be outside Town Fountain contemplation radius")
	}

	// Unregistered technique discovery is rejected against the empty default registry.
	hasReject = false
	g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{
		SessionID:     sessID,
		CorrelationID: "disc-missing-tech",
		TechniqueID:   "nonexistent_technique",
	})
	if !hasReject {
		t.Fatal("expected discovering an unregistered technique to be rejected")
	}

	// Attach synthetic test-only techniques to exercise discovery, loadout, and equipment compatibility flows.
	g.progressionCatalog.Techniques["test_blade_tech"] = progression.TechniqueDef{
		ID:                        "test_blade_tech",
		Name:                      "Test Blade Tech",
		Description:               "Synthetic blade technique for integration tests.",
		DisciplineIDs:             []progression.DisciplineID{progression.DisciplineBlades},
		Requirements:              []progression.DisciplineRequirement{{DisciplineID: progression.DisciplineBlades, MinProficiency: 263}},
		Lifecycle:                 progression.LifecycleReactive,
		Resource:                  progression.ResourceStamina,
		GlobalCost:                30,
		Allocations:               []progression.DisciplineAllocation{{DisciplineID: progression.DisciplineBlades, Amount: 20}},
		RequiredWeaponDisciplines: []progression.DisciplineID{progression.DisciplineBlades},
	}
	g.progressionCatalog.Techniques["test_sustained_tech"] = progression.TechniqueDef{
		ID:            "test_sustained_tech",
		Name:          "Test Sustained Tech",
		Description:   "Synthetic sustained technique for integration tests.",
		DisciplineIDs: []progression.DisciplineID{progression.DisciplineArcana},
		Requirements:  []progression.DisciplineRequirement{{DisciplineID: progression.DisciplineArcana, MinProficiency: 57}},
		Lifecycle:     progression.LifecycleSustained,
		Resource:      progression.ResourceFocus,
		GlobalCost:    20,
		Allocations:   []progression.DisciplineAllocation{{DisciplineID: progression.DisciplineArcana, Amount: 15}},
	}
	for i := range g.progressionCatalog.Nodes {
		switch g.progressionCatalog.Nodes[i].ID {
		case "blades_riposte":
			g.progressionCatalog.Nodes[i].TechniqueIDs = []progression.TechniqueID{"test_blade_tech"}
		case "arcana_light_orb":
			g.progressionCatalog.Nodes[i].TechniqueIDs = []progression.TechniqueID{"test_sustained_tech"}
		}
	}
	if err := g.progressionCatalog.Validate(); err != nil {
		t.Fatalf("synthetic catalog Validate: %v", err)
	}

	// Discover blades chain up to Riposte and test_blade_tech.
	for _, nID := range []string{"blades_quick_slash", "blades_feint", "blades_edge_alignment", "blades_riposte"} {
		hasReject = false
		g.router.handleKnowledgeDiscover(gameevents.KnowledgeDiscoverRequested{
			SessionID:     sessID,
			CorrelationID: "disc-" + nID,
			NodeID:        nID,
		})
		if hasReject {
			t.Fatalf("discover %s unexpectedly rejected: %s", nID, lastReject.Message)
		}
	}
	hasReject = false
	g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{
		SessionID:     sessID,
		CorrelationID: "disc-test-blade",
		TechniqueID:   "test_blade_tech",
	})
	if hasReject {
		t.Fatalf("discover test_blade_tech unexpectedly rejected: %s", lastReject.Message)
	}

	// Discover Arcana chain and test_sustained_tech.
	for _, nID := range []string{"arcana_spark", "arcana_light_orb"} {
		g.router.handleKnowledgeDiscover(gameevents.KnowledgeDiscoverRequested{
			SessionID:     sessID,
			CorrelationID: "disc-" + nID,
			NodeID:        nID,
		})
	}
	g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{
		SessionID:     sessID,
		CorrelationID: "disc-test-sustained",
		TechniqueID:   "test_sustained_tech",
	})

	// Loadout update fails outside a Place of Contemplation.
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{
		SessionID:     sessID,
		CorrelationID: "lo-fail",
		TechniqueIDs:  []string{"test_blade_tech", "test_sustained_tech"},
	})
	if !hasReject {
		t.Fatal("expected loadout update outside Place of Contemplation to be rejected")
	}

	// Move player next to Town Fountain (20, 0, 26) -> enters Place of Contemplation.
	sess, _ := g.sessions.getBySession(sessID)
	stage.Set(s.ECS, sess.player.EntityID, stage.Transform{Position: stage.Vec3{X: 20, Z: 24}})
	g.syncContemplationZones()
	if !lastProg.AtPlaceOfContemplation {
		t.Fatal("expected player near Town Fountain to be at a Place of Contemplation")
	}

	// Valid atomic loadout update succeeds (global 30 + 20 = 50 <= 55 Apprentice capacity).
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{
		SessionID:     sessID,
		CorrelationID: "lo-ok",
		TechniqueIDs:  []string{"test_blade_tech", "test_sustained_tech"},
	})
	if hasReject {
		t.Fatalf("expected valid loadout update at fountain, got rejection: %s", lastReject.Message)
	}

	// Equipping an axe (heavy_arms) leaves test_blade_tech equipped but marks it unusable.
	inv, _ := stage.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	eq, _ := stage.Get[stage.EquipmentComponent](s.ECS, sess.player.EntityID)
	axeDef, _ := g.items.Get(item.ItemDefinitionID("/weapons/woodcutters_axe"))
	axeItem, err := item.NewItemInstance(axeDef)
	if err != nil {
		t.Fatalf("NewItemInstance axe: %v", err)
	}
	if _, err := inv.AddInstance(axeItem, axeDef); err != nil {
		t.Fatalf("AddInstance axe: %v", err)
	}
	g.router.handleInventoryEquip(gameevents.InventoryEquipRequested{
		SessionID:     sessID,
		CorrelationID: "eq-axe",
		Slot:          0,
	})
	if len(lastProg.EquippedStatus) != 2 || lastProg.EquippedStatus[0].TechniqueID != "test_blade_tech" || lastProg.EquippedStatus[0].Usable {
		t.Fatalf("expected test_blade_tech equipped and unusable with axe, got %+v", lastProg.EquippedStatus)
	}
	_ = eq

	// Failed attack (0 damage) awards nothing; effective attack awards once and persists.
	g.awardPlayerAttackProficiency(s, sess.player.EntityID, progression.DisciplineHeavyArms, 0)
	stored, _, _ := charRepo.GetByIDAndAccount(ctx, ch.ID, ch.OwnerID)
	if stored.Disciplines.HeavyArms != 0 {
		t.Fatalf("expected 0 HeavyArms on zero-damage attack, got %d", stored.Disciplines.HeavyArms)
	}
	g.awardPlayerAttackProficiency(s, sess.player.EntityID, progression.DisciplineHeavyArms, 12)
	stored, _, _ = charRepo.GetByIDAndAccount(ctx, ch.ID, ch.OwnerID)
	if stored.Disciplines.HeavyArms != 10 {
		t.Fatalf("expected HeavyArms = 10 after hit, got %d", stored.Disciplines.HeavyArms)
	}

	// Simulate disconnect + full reconnect reload from persistent stores.
	g.sessions.removeBySession(sessID)
	g.removePlayerFromStage(sess)
	sess2 := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sess2, Character: stored})
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{
		SessionID:     sess2,
		CorrelationID: "load-2",
		StageID:       uuid.UUID(s.ID),
	})
	if len(lastProg.DiscoveredNodes) != 6 || len(lastProg.DiscoveredTechniques) != 2 || len(lastProg.Loadout) != 2 {
		t.Fatalf("expected progression persisted across reconnect, got nodes=%d techs=%d loadout=%d",
			len(lastProg.DiscoveredNodes), len(lastProg.DiscoveredTechniques), len(lastProg.Loadout))
	}
	if lastProg.Proficiencies["heavy_arms"] != 10 {
		t.Fatalf("expected HeavyArms 10 after reconnect, got %d", lastProg.Proficiencies["heavy_arms"])
	}
}

func TestCreatureKillProficiencyAwards(t *testing.T) {
	ctx := context.Background()
	bus := events.NewBus()
	defer bus.Close()

	charRepo := character.NewMemoryCharacterStore()
	progStore := character.NewMemoryProgressionStore()
	itemStore := character.NewMemoryItemStore()

	// Default zero AwardTable matches cmd/server/main.go.
	g := New(Options{
		TickRateHz:       20,
		DataDir:          "../../../data",
		DefaultStage:     "town_square",
		ItemStore:        itemStore,
		CharacterRepo:    charRepo,
		ProgressionStore: progStore,
	}, bus)

	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	var lastProg gameevents.PlayerProgressionUpdated
	var progUpdates int
	events.On(bus, func(evt gameevents.PlayerProgressionUpdated) {
		lastProg = evt
		progUpdates++
	})

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Hunter",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter: %v", err)
	}
	if err := charRepo.Create(ctx, ch); err != nil {
		t.Fatalf("Create character: %v", err)
	}

	sessID := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sessID, Character: ch})
	s := g.stages[g.defaultStageID]
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{
		SessionID:     sessID,
		CorrelationID: "load-1",
		StageID:       uuid.UUID(s.ID),
	})
	sess, ok := g.sessions.getBySession(sessID)
	if !ok {
		t.Fatal("expected player session")
	}

	// Verify wildlife archetypes loaded expected proficiency rewards.
	for archID, want := range map[string]uint16{
		"/creatures/wildlife/rabbit": 1,
		"/creatures/wildlife/rat":    2,
		"/creatures/wildlife/wolf":   3,
	} {
		arch, ok := s.Archetypes[archID]
		if !ok {
			t.Fatalf("missing archetype %q", archID)
		}
		if arch.ProficiencyReward != want {
			t.Fatalf("archetype %q ProficiencyReward = %d, want %d", archID, arch.ProficiencyReward, want)
		}
	}

	spawnCreature := func(archID string) stage.EntityID {
		id := s.ECS.CreateEntity(uuid.New())
		stage.Set(s.ECS, id, stage.IdentityComponent{
			Kind:        stage.EntityCreature,
			ArchetypeID: archID,
			Name:        archID,
		})
		stage.Set(s.ECS, id, stage.Transform{Position: stage.Vec3{X: 1, Y: 0, Z: 1}})
		stage.Set(s.ECS, id, stage.HealthComponent{Current: 10, Maximum: 10})
		return id
	}

	// Kill rabbit (1), rat (2), and wolf (3) unarmed -> total 6.
	initialUpdates := progUpdates
	for _, tc := range []struct {
		archID string
		want   uint16
	}{
		{archID: "/creatures/wildlife/rabbit", want: 1},
		{archID: "/creatures/wildlife/rat", want: 3},
		{archID: "/creatures/wildlife/wolf", want: 6},
	} {
		victimID := spawnCreature(tc.archID)
		g.damageSys.Apply(s, stage.DamageEvent{
			StageID:          s.ID,
			Target:           victimID,
			Source:           sess.player.EntityID,
			RawAmount:        100,
			WeaponDiscipline: progression.DisciplineUnarmed,
			FromAttack:       true,
		})
		g.events.Flush()

		if lastProg.Proficiencies["unarmed"] != tc.want {
			t.Fatalf("after killing %s, published unarmed = %d, want %d", tc.archID, lastProg.Proficiencies["unarmed"], tc.want)
		}
		stored, _, err := charRepo.GetByIDAndAccount(ctx, ch.ID, ch.OwnerID)
		if err != nil {
			t.Fatalf("GetByIDAndAccount: %v", err)
		}
		if stored.Disciplines.Unarmed != tc.want {
			t.Fatalf("after killing %s, persisted unarmed = %d, want %d", tc.archID, stored.Disciplines.Unarmed, tc.want)
		}
	}
	if progUpdates-initialUpdates != 3 {
		t.Fatalf("expected 3 progression updates for 3 kills, got %d", progUpdates-initialUpdates)
	}

	// Killing with a specific weapon discipline (blades) credits blades instead of unarmed.
	rabbitID := spawnCreature("/creatures/wildlife/rabbit")
	g.damageSys.Apply(s, stage.DamageEvent{
		StageID:          s.ID,
		Target:           rabbitID,
		Source:           sess.player.EntityID,
		RawAmount:        100,
		WeaponDiscipline: progression.DisciplineBlades,
		FromAttack:       true,
	})
	g.events.Flush()
	if lastProg.Proficiencies["blades"] != 1 || lastProg.Proficiencies["unarmed"] != 6 {
		t.Fatalf("expected blades=1 unarmed=6, got blades=%d unarmed=%d", lastProg.Proficiencies["blades"], lastProg.Proficiencies["unarmed"])
	}

	// Non-player killer awards nothing.
	otherCreature := spawnCreature("/creatures/wildlife/wolf")
	victimWolf := spawnCreature("/creatures/wildlife/wolf")
	g.damageSys.Apply(s, stage.DamageEvent{
		StageID:          s.ID,
		Target:           victimWolf,
		Source:           otherCreature,
		RawAmount:        100,
		WeaponDiscipline: progression.DisciplineBlades,
		FromAttack:       true,
	})
	g.events.Flush()
	if lastProg.Proficiencies["blades"] != 1 || lastProg.Proficiencies["unarmed"] != 6 {
		t.Fatalf("expected non-player kill to award nothing, got blades=%d unarmed=%d", lastProg.Proficiencies["blades"], lastProg.Proficiencies["unarmed"])
	}
}
