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

	progCat, err := progression.LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	g := New(Options{
		TickRateHz:         20,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		ItemStore:          itemStore,
		CharacterRepo:      charRepo,
		ProgressionStore:   progStore,
		ProgressionCatalog: progCat,
		AwardTable:         progression.AwardTable{HealRestored: 1},
	}, bus)

	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	var lastProg gameevents.PlayerProgressionUpdated
	var hasProg bool
	var lastRes gameevents.PlayerResourcesUpdated
	var lastReject gameevents.ActionRejected
	var hasReject bool
	events.On(bus, func(evt gameevents.PlayerProgressionUpdated) {
		lastProg = evt
		hasProg = true
	})
	events.On(bus, func(evt gameevents.PlayerResourcesUpdated) {
		lastRes = evt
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
		Blades:      20,
		Unarmed:     10,
		Restoration: 10,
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
	if len(g.progressionCatalog.Techniques) != 6 {
		t.Fatalf("expected 6 starter techniques, got %d", len(g.progressionCatalog.Techniques))
	}
	if lastRes.Focus == nil || lastRes.Stamina == nil {
		t.Fatalf("expected initial player.resources to include both Stamina and Focus, got %+v", lastRes)
	}
	if lastProg.AtPlaceOfContemplation {
		t.Fatal("expected default spawn (20,0,20) to be outside Town Fountain contemplation radius")
	}

	// Unregistered technique discovery is rejected cleanly.
	hasReject = false
	g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{
		SessionID:     sessID,
		CorrelationID: "disc-missing-tech",
		TechniqueID:   "/nonexistent/technique",
	})
	if !hasReject {
		t.Fatal("expected discovering an unregistered technique to be rejected")
	}

	// Discover Quick Slash, Mend, Palm Strike, and Steadfast Breath in a single step each.
	// Attempting Steadfast Breath before Palm Strike must fail prerequisites.
	hasReject = false
	g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{
		SessionID:     sessID,
		CorrelationID: "prereq-fail",
		TechniqueID:   "/unarmed/steadfast_breath",
	})
	if !hasReject {
		t.Fatal("expected discovering /unarmed/steadfast_breath before /unarmed/palm_strike to fail")
	}

	for _, id := range []string{"/blades/quick_slash", "/restoration/mend", "/unarmed/palm_strike", "/unarmed/steadfast_breath"} {
		hasReject = false
		g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{
			SessionID:     sessID,
			CorrelationID: "tech-" + id,
			TechniqueID:   id,
		})
		if hasReject {
			t.Fatalf("discover technique %s rejected: %s", id, lastReject.Message)
		}
	}

	// Loadout update fails outside a Place of Contemplation.
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{
		SessionID:     sessID,
		CorrelationID: "lo-fail",
		TechniqueIDs:  []string{"/blades/quick_slash", "/restoration/mend", "/unarmed/steadfast_breath"},
	})
	if !hasReject {
		t.Fatal("expected loadout update outside Place of Contemplation to be rejected")
	}

	// Move player next to Town Fountain (20, 0, 24) -> Town Fountain is no longer a Place of Contemplation.
	sess, _ := g.sessions.getBySession(sessID)
	stage.Set(s.ECS, sess.player.EntityID, stage.Transform{Position: stage.Vec3{X: 20, Z: 24}})
	g.syncContemplationZones()
	if lastProg.AtPlaceOfContemplation {
		t.Fatal("expected Town Fountain to no longer be a Place of Contemplation")
	}

	// Transition player into Hall of Contemplation.
	hallID := stage.StageID(uuid.MustParse("66666666-6666-4666-8666-666666666666"))
	hall, ok := g.stages[hallID]
	if !ok {
		t.Fatal("expected contemplation_hall stage to be loaded")
	}
	g.handleStageTransition(stage.StageTransitionEvent{
		FromStage:     s,
		TargetID:      sess.player.EntityID,
		CharacterID:   ch.ID,
		TargetStageID: hallID,
		TargetSpawn:   "entrance",
	})
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{
		SessionID:     sessID,
		CorrelationID: "load-hall",
		StageID:       uuid.UUID(hallID),
	})
	g.syncContemplationZones()
	if lastProg.AtPlaceOfContemplation {
		t.Fatal("expected Hall entrance (12,0,20) to be outside Knowledge Astrolabe radius")
	}

	astrolabeID := uuid.MustParse("66666666-0000-4000-8000-000000000002")
	var lastInteract gameevents.InteractionResolved
	var hasInteract bool
	events.On(bus, func(evt gameevents.InteractionResolved) {
		lastInteract = evt
		hasInteract = true
	})

	// Out-of-range contemplation.open is rejected.
	hasReject = false
	g.router.handleContemplationOpen(gameevents.ContemplationOpenRequested{
		SessionID:     sessID,
		CorrelationID: "contemp-far",
		TargetID:      astrolabeID,
	})
	if !hasReject {
		t.Fatal("expected contemplation.open out of range to be rejected")
	}

	// Move beside Knowledge Astrolabe (12, 0, 14) -> enters contemplation zone & opens cleanly.
	stage.Set(hall.ECS, sess.player.EntityID, stage.Transform{Position: stage.Vec3{X: 12, Z: 14}})
	g.syncContemplationZones()
	if !lastProg.AtPlaceOfContemplation {
		t.Fatal("expected player beside Knowledge Astrolabe to be at a Place of Contemplation")
	}
	hasReject = false
	hasInteract = false
	g.router.handleContemplationOpen(gameevents.ContemplationOpenRequested{
		SessionID:     sessID,
		CorrelationID: "contemp-ok",
		TargetID:      astrolabeID,
	})
	if hasReject || !hasInteract || !lastInteract.Success || lastInteract.Action != gameevents.InteractionContemplationOpen {
		t.Fatalf("expected contemplation.open success, got reject=%v interact=%+v", hasReject, lastInteract)
	}

	// Equip valid loadout (10 + 10 + 10 = 30 == Novice global capacity).
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{
		SessionID:     sessID,
		CorrelationID: "lo-ok",
		TechniqueIDs:  []string{"/blades/quick_slash", "/restoration/mend", "/unarmed/steadfast_breath"},
	})
	if hasReject {
		t.Fatalf("expected valid loadout update at Knowledge Astrolabe, got rejection: %s", lastReject.Message)
	}

	// Injure player and cast Mend -> restores HP, spends Focus, awards 1 Restoration prof, persists!
	hc, _ := stage.Get[stage.HealthComponent](hall.ECS, sess.player.EntityID)
	hc.Current = 50
	hasReject = false
	g.router.handleTechniqueUse(gameevents.TechniqueUseRequested{
		SessionID:     sessID,
		CorrelationID: "use-mend",
		TechniqueID:   "/restoration/mend",
	})
	if hasReject {
		t.Fatalf("Mend rejected: %s", lastReject.Message)
	}
	if lastProg.Proficiencies["restoration"] != 11 {
		t.Fatalf("expected Restoration 11 after effective Mend, got %d", lastProg.Proficiencies["restoration"])
	}
	if lastProg.CooldownsMs["/restoration/mend"] <= 0 {
		t.Fatalf("expected Mend cooldown reported, got %+v", lastProg.CooldownsMs)
	}

	// Toggle Steadfast Breath ON via technique.use.
	hasReject = false
	g.router.handleTechniqueUse(gameevents.TechniqueUseRequested{
		SessionID:     sessID,
		CorrelationID: "use-breath",
		TechniqueID:   "/unarmed/steadfast_breath",
	})
	if hasReject {
		t.Fatalf("Steadfast Breath toggle rejected: %s", lastReject.Message)
	}
	if len(lastProg.EquippedStatus) != 3 || !lastProg.EquippedStatus[2].SustainedActive {
		t.Fatalf("expected Steadfast Breath sustained_active=true, got %+v", lastProg.EquippedStatus)
	}

	// Equipping an axe (heavy_arms) leaves /blades/quick_slash equipped but marks it unusable.
	inv, _ := stage.Get[stage.InventoryComponent](hall.ECS, sess.player.EntityID)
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
	if len(lastProg.EquippedStatus) != 3 || lastProg.EquippedStatus[0].TechniqueID != "/blades/quick_slash" || lastProg.EquippedStatus[0].Usable {
		t.Fatalf("expected /blades/quick_slash equipped and unusable with axe, got %+v", lastProg.EquippedStatus)
	}

	// Simulate disconnect + full reconnect reload from persistent stores.
	stored, _, _ := charRepo.GetByIDAndAccount(ctx, ch.ID, ch.OwnerID)
	g.sessions.removeBySession(sessID)
	g.removePlayerFromStage(sess)
	sess2 := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sess2, Character: stored})
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{
		SessionID:     sess2,
		CorrelationID: "load-2",
		StageID:       uuid.UUID(s.ID),
	})
	if len(lastProg.DiscoveredTechniques) != 4 || len(lastProg.Loadout) != 3 {
		t.Fatalf("expected progression persisted across reconnect, got techs=%d loadout=%d",
			len(lastProg.DiscoveredTechniques), len(lastProg.Loadout))
	}
	if lastProg.Proficiencies["restoration"] != 11 {
		t.Fatalf("expected Restoration 11 after reconnect, got %d", lastProg.Proficiencies["restoration"])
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

	rabbitID := spawnCreature("/creatures/wildlife/rabbit")
	g.damageSys.Apply(s, stage.DamageEvent{
		StageID:          s.ID,
		Target:           victimIDOrNew(rabbitID),
		Source:           sess.player.EntityID,
		RawAmount:        100,
		WeaponDiscipline: progression.DisciplineBlades,
		FromAttack:       true,
	})
	g.events.Flush()
	if lastProg.Proficiencies["blades"] != 1 || lastProg.Proficiencies["unarmed"] != 6 {
		t.Fatalf("expected blades=1 unarmed=6, got blades=%d unarmed=%d", lastProg.Proficiencies["blades"], lastProg.Proficiencies["unarmed"])
	}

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

func victimIDOrNew(id stage.EntityID) stage.EntityID { return id }
