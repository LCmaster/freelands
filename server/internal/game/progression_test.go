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
	if lastProg.Catalog != nil {
		t.Fatal("expected dynamic WS player.progression event not to embed the static catalog")
	}
	if lastProg.AtPlaceOfContemplation {
		t.Fatal("expected default spawn (20,0,20) to be outside Town Fountain contemplation radius")
	}

	// Discover blades chain up to Riposte and tech_riposte.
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
		CorrelationID: "disc-tech-riposte",
		TechniqueID:   "tech_riposte",
	})
	if hasReject {
		t.Fatalf("discover tech_riposte unexpectedly rejected: %s", lastReject.Message)
	}

	// Discover Arcana Light Orb (sustained).
	for _, nID := range []string{"arcana_spark", "arcana_light_orb"} {
		g.router.handleKnowledgeDiscover(gameevents.KnowledgeDiscoverRequested{
			SessionID:     sessID,
			CorrelationID: "disc-" + nID,
			NodeID:        nID,
		})
	}
	g.router.handleTechniqueDiscover(gameevents.TechniqueDiscoverRequested{
		SessionID:     sessID,
		CorrelationID: "disc-tech-light",
		TechniqueID:   "tech_light_orb",
	})

	// Loadout update fails outside a Place of Contemplation.
	hasReject = false
	g.router.handleLoadoutUpdate(gameevents.LoadoutUpdateRequested{
		SessionID:     sessID,
		CorrelationID: "lo-fail",
		TechniqueIDs:  []string{"tech_riposte", "tech_light_orb"},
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
		TechniqueIDs:  []string{"tech_riposte", "tech_light_orb"},
	})
	if hasReject {
		t.Fatalf("expected valid loadout update at fountain, got rejection: %s", lastReject.Message)
	}

	// Equipping an axe (heavy_arms) leaves tech_riposte equipped but marks it unusable.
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
	if len(lastProg.EquippedStatus) != 2 || lastProg.EquippedStatus[0].TechniqueID != "tech_riposte" || lastProg.EquippedStatus[0].Usable {
		t.Fatalf("expected tech_riposte equipped and unusable with axe, got %+v", lastProg.EquippedStatus)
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
