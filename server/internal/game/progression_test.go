package game

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/storage"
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
	if len(g.catalogs.progression.Techniques) != 6 {
		t.Fatalf("expected 6 starter techniques, got %d", len(g.catalogs.progression.Techniques))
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
	ecs.Set(s.ECS, sess.player.EntityID, spatial.Transform{Position: spatial.Vec3{X: 20, Z: 24}})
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
	ecs.Set(hall.ECS, sess.player.EntityID, spatial.Transform{Position: spatial.Vec3{X: 12, Z: 14}})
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
	hc, _ := ecs.Get[stage.HealthComponent](hall.ECS, sess.player.EntityID)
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
	inv, _ := ecs.Get[stage.InventoryComponent](hall.ECS, sess.player.EntityID)
	axeDef, _ := g.catalogs.items.Get(item.ItemDefinitionID("/weapons/woodcutters_axe"))
	if _, _, err := inv.AddStack(axeDef, 1); err != nil {
		t.Fatalf("AddStack axe: %v", err)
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

	spawnCreature := func(archID string) ecs.EntityID {
		id := s.ECS.CreateEntity(uuid.New())
		ecs.Set(s.ECS, id, stage.IdentityComponent{
			Kind:        stage.EntityCreature,
			ArchetypeID: archID,
			Name:        archID,
		})
		ecs.Set(s.ECS, id, spatial.Transform{Position: spatial.Vec3{X: 1, Y: 0, Z: 1}})
		ecs.Set(s.ECS, id, stage.HealthComponent{Current: 10, Maximum: 10})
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
		g.sys.damage.Apply(s, stage.DamageEvent{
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
	g.sys.damage.Apply(s, stage.DamageEvent{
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
	g.sys.damage.Apply(s, stage.DamageEvent{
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

func victimIDOrNew(id ecs.EntityID) ecs.EntityID { return id }

func TestAwardDeduplicationLethalAndFullHealth(t *testing.T) {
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
		AwardTable:         progression.AwardTable{WeaponHit: 1, UnarmedHit: 1, HealRestored: 1},
		UnarmedNoviceBase:  8,
		UnarmedEliteBase:   20,
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	var lastProg gameevents.PlayerProgressionUpdated
	events.On(bus, func(evt gameevents.PlayerProgressionUpdated) {
		lastProg = evt
	})

	ch, _ := character.NewCharacter(character.AccountID(uuid.New()), "Deduper", character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15})
	_ = charRepo.Create(ctx, ch)
	_ = progStore.AddDiscoveredTechnique(ctx, ch.ID, "/restoration/mend")
	_ = progStore.SaveLoadout(ctx, ch.ID, []progression.TechniqueID{"/restoration/mend"})

	sessID := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sessID, Character: ch})
	s := g.stages[g.defaultStageID]
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{SessionID: sessID, CorrelationID: "load", StageID: uuid.UUID(s.ID)})
	sess, _ := g.sessions.getBySession(sessID)

	// Configured Unarmed endpoints clear EndpointsPending.
	for _, m := range lastProg.Masteries {
		if m.DisciplineID == "unarmed" && m.Primary.EndpointsPending {
			t.Fatalf("expected Unarmed primary mastery EndpointsPending=false when configured, got %+v", m.Primary)
		}
	}

	// Lethal hit on wolf (ProficiencyReward=3) awards ONLY 3 (never hit+kill = 4).
	wolfID := s.ECS.CreateEntity(uuid.New())
	ecs.Set(s.ECS, wolfID, stage.IdentityComponent{Kind: stage.EntityCreature, ArchetypeID: "/creatures/wildlife/wolf", Name: "Wolf"})
	ecs.Set(s.ECS, wolfID, spatial.Transform{Position: spatial.Vec3{X: 1, Z: 1}})
	ecs.Set(s.ECS, wolfID, stage.HealthComponent{Current: 10, Maximum: 10})
	g.sys.damage.Apply(s, stage.DamageEvent{
		ActionID:         uuid.New(),
		StageID:          s.ID,
		Target:           wolfID,
		Source:           sess.player.EntityID,
		RawAmount:        50,
		WeaponDiscipline: progression.DisciplineBlades,
		FromAttack:       true,
	})
	g.events.Flush()
	if lastProg.Proficiencies["blades"] != 3 {
		t.Fatalf("expected lethal wolf kill to award 3 blades (no hit+kill double award), got %d", lastProg.Proficiencies["blades"])
	}

	// Multiple damage events sharing the same ActionID award at most once for the same discipline.
	sharedAction := uuid.New()
	for range 2 {
		targetID := s.ECS.CreateEntity(uuid.New())
		ecs.Set(s.ECS, targetID, stage.IdentityComponent{Kind: stage.EntityCreature, ArchetypeID: "/creatures/wildlife/rabbit", Name: "Rabbit"})
		ecs.Set(s.ECS, targetID, spatial.Transform{Position: spatial.Vec3{X: 1, Z: 1}})
		ecs.Set(s.ECS, targetID, stage.HealthComponent{Current: 100, Maximum: 100})
		g.sys.damage.Apply(s, stage.DamageEvent{
			ActionID:         sharedAction,
			StageID:          s.ID,
			Target:           targetID,
			Source:           sess.player.EntityID,
			RawAmount:        10,
			WeaponDiscipline: progression.DisciplineBlades,
			FromAttack:       true,
		})
	}
	g.events.Flush()
	if lastProg.Proficiencies["blades"] != 4 {
		t.Fatalf("expected multi-target action sharing ActionID to award +1 once (total 4), got %d", lastProg.Proficiencies["blades"])
	}

	// Full-health Mend awards 0 Restoration proficiency.
	g.router.handleTechniqueUse(gameevents.TechniqueUseRequested{SessionID: sessID, CorrelationID: "full-mend", TechniqueID: "/restoration/mend"})
	if lastProg.Proficiencies["restoration"] != 0 {
		t.Fatalf("expected full-health Mend to award 0 restoration, got %d", lastProg.Proficiencies["restoration"])
	}

	// Player death clears active sustained toggles and queued weapon strikes.
	progCmp, _ := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID)
	progCmp.State.ActiveSustained["/unarmed/steadfast_breath"] = true
	progCmp.State.QueuedTechnique = &progression.QueuedTechnique{TechniqueID: "/blades/quick_slash", ExpiresAt: time.Now().Add(time.Minute)}
	g.sys.damage.Apply(s, stage.DamageEvent{StageID: s.ID, Target: sess.player.EntityID, RawAmount: 9999})
	g.events.Flush()
	if len(progCmp.State.ActiveSustained) != 0 || progCmp.State.QueuedTechnique != nil {
		t.Fatalf("expected player death to clear sustained/queued state, got %+v", progCmp.State)
	}
}

func TestObsoletePersistedTechniquesAreSanitized(t *testing.T) {
	ctx := context.Background()
	bus := events.NewBus()
	defer bus.Close()

	charRepo := character.NewMemoryCharacterStore()
	progStore := character.NewMemoryProgressionStore()
	itemStore := character.NewMemoryItemStore()
	progCat, _ := progression.LoadCatalog("../../../data")

	ch, _ := character.NewCharacter(character.AccountID(uuid.New()), "Legacy", character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15})
	_ = charRepo.Create(ctx, ch)
	_ = progStore.AddDiscoveredTechnique(ctx, ch.ID, "/removed/old_tech")
	_ = progStore.AddDiscoveredTechnique(ctx, ch.ID, "/restoration/mend")
	_ = progStore.SaveLoadout(ctx, ch.ID, []progression.TechniqueID{"/removed/old_tech", "/blades/quick_slash", "/restoration/mend"})

	g := New(Options{
		TickRateHz:         20,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		ItemStore:          itemStore,
		CharacterRepo:      charRepo,
		ProgressionStore:   progStore,
		ProgressionCatalog: progCat,
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	sessID := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sessID, Character: ch})
	sess, _ := g.sessions.getBySession(sessID)
	if len(sess.player.Progression.DiscoveredTechniques) != 1 || !sess.player.Progression.DiscoveredTechniques["/restoration/mend"] {
		t.Fatalf("expected only valid discovered technique /restoration/mend, got %+v", sess.player.Progression.DiscoveredTechniques)
	}
	if len(sess.player.Progression.Loadout) != 1 || sess.player.Progression.Loadout[0] != "/restoration/mend" {
		t.Fatalf("expected sanitized loadout [/restoration/mend], got %+v", sess.player.Progression.Loadout)
	}
}

func TestM4ProgressionEndToEndSQLiteLifecycle(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "m4_e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "m4_e2e_user",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create: %v", err)
	}

	ch, err := character.NewCharacter(character.AccountID(accID), "Adept", character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15})
	if err != nil {
		t.Fatalf("NewCharacter: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create: %v", err)
	}

	progCat, err := progression.LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	bus := events.NewBus()
	defer bus.Close()
	g := New(Options{
		TickRateHz:         20,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		ItemStore:          db.CharacterItems(),
		CharacterRepo:      db.Characters(),
		ProgressionStore:   db.CharacterProgression(),
		ProgressionCatalog: progCat,
		AwardTable:         progression.AwardTable{HealRestored: 1},
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	var lastProg gameevents.PlayerProgressionUpdated
	var lastReject gameevents.ActionRejected
	var hasReject bool
	events.On(bus, func(evt gameevents.PlayerProgressionUpdated) { lastProg = evt })
	events.On(bus, func(evt gameevents.ActionRejected) { lastReject = evt; hasReject = true })

	// 1. Enter world with all 9 disciplines initialized to 0.
	sessID := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sessID, Character: ch})
	s := g.stages[g.defaultStageID]
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{SessionID: sessID, CorrelationID: "load-1", StageID: uuid.UUID(s.ID)})
	if len(lastProg.Proficiencies) != 9 {
		t.Fatalf("expected 9 disciplines initialized, got %d", len(lastProg.Proficiencies))
	}
	for _, dID := range progression.AllDisciplines() {
		if lastProg.Proficiencies[string(dID)] != 0 {
			t.Fatalf("expected discipline %s initialized to 0, got %d", dID, lastProg.Proficiencies[string(dID)])
		}
	}

	// 2-4. Kill wolf with a blade -> Blades gains 3, update reaches client.
	sess, _ := g.sessions.getBySession(sessID)
	wolfID := s.ECS.CreateEntity(uuid.New())
	ecs.Set(s.ECS, wolfID, stage.IdentityComponent{Kind: stage.EntityCreature, ArchetypeID: "/creatures/wildlife/wolf", Name: "Wolf"})
	ecs.Set(s.ECS, wolfID, spatial.Transform{Position: spatial.Vec3{X: 1, Z: 1}})
	ecs.Set(s.ECS, wolfID, stage.HealthComponent{Current: 10, Maximum: 10})
	g.sys.damage.Apply(s, stage.DamageEvent{
		ActionID:         uuid.New(),
		StageID:          s.ID,
		Target:           wolfID,
		Source:           sess.player.EntityID,
		RawAmount:        50,
		WeaponDiscipline: progression.DisciplineBlades,
		FromAttack:       true,
	})
	g.events.Flush()
	if lastProg.Proficiencies["blades"] != 3 {
		t.Fatalf("expected blades=3 after wolf kill, got %d", lastProg.Proficiencies["blades"])
	}

	// 5-6. Discover /blades/quick_slash (req 2) and /restoration/mend (req 0); reject /blades/edge_alignment (req 10).
	hasReject = false
	g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{SessionID: sessID, CorrelationID: "disc-fail", TechniqueID: "/blades/edge_alignment"})
	if !hasReject {
		t.Fatal("expected premature /blades/edge_alignment discovery to be rejected")
	}
	for _, id := range []string{"/blades/quick_slash", "/restoration/mend"} {
		hasReject = false
		g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{SessionID: sessID, CorrelationID: "disc-" + id, TechniqueID: id})
		if hasReject {
			t.Fatalf("discover %s rejected: %s", id, lastReject.Message)
		}
	}

	// 7-8. Reject loadout outside Place of Contemplation, enter Hall of Contemplation, save valid loadout atomically.
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{SessionID: sessID, CorrelationID: "lo-out", TechniqueIDs: []string{"/blades/quick_slash", "/restoration/mend"}})
	if !hasReject {
		t.Fatal("expected loadout change outside Place of Contemplation to be rejected")
	}
	hallID := stage.StageID(uuid.MustParse("66666666-6666-4666-8666-666666666666"))
	hall := g.stages[hallID]
	g.handleStageTransition(stage.StageTransitionEvent{FromStage: s, TargetID: sess.player.EntityID, CharacterID: ch.ID, TargetStageID: hallID, TargetSpawn: "entrance"})
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{SessionID: sessID, CorrelationID: "load-hall", StageID: uuid.UUID(hallID)})
	ecs.Set(hall.ECS, sess.player.EntityID, spatial.Transform{Position: spatial.Vec3{X: 12, Z: 14}})
	g.syncContemplationZones()
	if !lastProg.AtPlaceOfContemplation {
		t.Fatal("expected player to be at Place of Contemplation")
	}
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{SessionID: sessID, CorrelationID: "lo-dup", TechniqueIDs: []string{"/blades/quick_slash", "/blades/quick_slash"}})
	if !hasReject {
		t.Fatal("expected duplicate loadout to be rejected")
	}
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{SessionID: sessID, CorrelationID: "lo-ok", TechniqueIDs: []string{"/blades/quick_slash", "/restoration/mend"}})
	if hasReject {
		t.Fatalf("expected valid loadout update, got %s", lastReject.Message)
	}

	// 9-10. Equip sword, execute Mend (spends Focus, starts cooldown, awards Restoration), enforce cooldown on repeat.
	inv, _ := ecs.Get[stage.InventoryComponent](hall.ECS, sess.player.EntityID)
	swordDef, _ := g.catalogs.items.Get("/weapons/worn_shortsword")
	axeDef, _ := g.catalogs.items.Get("/weapons/woodcutters_axe")
	_, _, _ = inv.AddStack(swordDef, 1)
	_, _, _ = inv.AddStack(axeDef, 1)
	g.router.handleInventoryEquip(gameevents.InventoryEquipRequested{SessionID: sessID, CorrelationID: "eq-sword", Slot: 0})
	if len(lastProg.EquippedStatus) != 2 || !lastProg.EquippedStatus[0].Usable {
		t.Fatalf("expected /blades/quick_slash usable with sword, got %+v", lastProg.EquippedStatus)
	}
	hc, _ := ecs.Get[stage.HealthComponent](hall.ECS, sess.player.EntityID)
	hc.Current = 40
	hasReject = false
	g.router.handleTechniqueUse(gameevents.TechniqueUseRequested{SessionID: sessID, CorrelationID: "mend-1", TechniqueID: "/restoration/mend"})
	if hasReject || lastProg.Proficiencies["restoration"] != 1 || lastProg.CooldownsMs["/restoration/mend"] <= 0 {
		t.Fatalf("expected Mend success with Restoration=1 and cooldown, got reject=%v msg=%q prog=%+v", hasReject, lastReject.Message, lastProg)
	}
	hasReject = false
	g.router.handleTechniqueUse(gameevents.TechniqueUseRequested{SessionID: sessID, CorrelationID: "mend-cd", TechniqueID: "/restoration/mend"})
	if !hasReject {
		t.Fatal("expected immediate repeat Mend to be rejected by cooldown")
	}

	// 11. Swap to axe -> /blades/quick_slash remains slotted but marked unusable.
	g.router.handleInventoryEquip(gameevents.InventoryEquipRequested{SessionID: sessID, CorrelationID: "eq-axe", Slot: 1})
	if len(lastProg.Loadout) != 2 || lastProg.EquippedStatus[0].TechniqueID != "/blades/quick_slash" || lastProg.EquippedStatus[0].Usable {
		t.Fatalf("expected /blades/quick_slash slotted & unusable with axe, got %+v", lastProg.EquippedStatus)
	}

	// 12. Independent ActiveTechniqueEffect survives loadout change and expires via tick system.
	progCmp, _ := ecs.Get[stage.ProgressionComponent](hall.ECS, sess.player.EntityID)
	progCmp.State.ActiveEffects = []progression.ActiveTechniqueEffect{{TechniqueID: "/blades/quick_slash", RemainingMs: 100}}
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{SessionID: sessID, CorrelationID: "lo-swap", TechniqueIDs: []string{"/restoration/mend"}})
	if hasReject {
		t.Fatalf("expected loadout swap to succeed, got %s", lastReject.Message)
	}
	if len(progCmp.State.ActiveEffects) != 1 || progCmp.State.ActiveEffects[0].RemainingMs != 100 {
		t.Fatalf("expected ActiveEffects preserved across loadout change, got %+v", progCmp.State.ActiveEffects)
	}
	g.sys.technique.Tick(hall, 0.15)
	if len(progCmp.State.ActiveEffects) != 0 {
		t.Fatalf("expected ActiveEffects expired after tick, got %+v", progCmp.State.ActiveEffects)
	}

	// 13. Disconnect, close and reopen real SQLite DB, reconnect -> state restored faithfully.
	g.sessions.removeBySession(sessID)
	g.removePlayerFromStage(sess)
	if err := db.Close(); err != nil {
		t.Fatalf("db.Close: %v", err)
	}
	db2, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("reopen SQLite: %v", err)
	}
	defer func() { _ = db2.Close() }()

	stored, ok, err := db2.Characters().GetByIDAndAccount(ctx, ch.ID, character.AccountID(accID))
	if err != nil || !ok {
		t.Fatalf("GetByIDAndAccount after reopen: ok=%v err=%v", ok, err)
	}

	bus2 := events.NewBus()
	defer bus2.Close()
	g2 := New(Options{
		TickRateHz:         20,
		DataDir:            "../../../data",
		DefaultStage:       "town_square",
		ItemStore:          db2.CharacterItems(),
		CharacterRepo:      db2.Characters(),
		ProgressionStore:   db2.CharacterProgression(),
		ProgressionCatalog: progCat,
	}, bus2)
	if err := g2.Start(ctx); err != nil {
		t.Fatalf("g2.Start: %v", err)
	}
	var restoredProg gameevents.PlayerProgressionUpdated
	events.On(bus2, func(evt gameevents.PlayerProgressionUpdated) { restoredProg = evt })
	sess2 := uuid.New()
	g2.handleConnect(netevents.SessionConnected{SessionID: sess2, Character: stored})
	s2 := g2.stages[g2.defaultStageID]
	g2.router.handleStageLoaded(gameevents.StageLoadedRequested{SessionID: sess2, CorrelationID: "load-2", StageID: uuid.UUID(s2.ID)})

	if restoredProg.Proficiencies["blades"] != 3 || restoredProg.Proficiencies["restoration"] != 1 {
		t.Fatalf("expected persisted blades=3 restoration=1, got %+v", restoredProg.Proficiencies)
	}
	if len(restoredProg.DiscoveredTechniques) != 2 {
		t.Fatalf("expected 2 persisted discovered techniques, got %+v", restoredProg.DiscoveredTechniques)
	}
	if len(restoredProg.Loadout) != 1 || restoredProg.Loadout[0] != "/restoration/mend" {
		t.Fatalf("expected persisted loadout [/restoration/mend], got %+v", restoredProg.Loadout)
	}
}
