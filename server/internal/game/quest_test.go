package game

import (
	"context"
	"errors"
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
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/LCmaster/freelands/server/internal/storage"
	"github.com/google/uuid"
)

type questRecorder struct {
	states    []gameevents.QuestStateUpdated
	updated   []gameevents.QuestUpdated
	completed []gameevents.QuestCompleted
	abandoned []gameevents.QuestAbandoned
	rejects   []gameevents.ActionRejected
}

func (r *questRecorder) reset() {
	r.states = nil
	r.updated = nil
	r.completed = nil
	r.abandoned = nil
	r.rejects = nil
}

func setupQuestGame(t *testing.T, customCatalog *quest.Catalog, questStoreOverride func(*character.MemoryItemStore) character.QuestStore) (*Game, *events.Bus, *questRecorder, *character.MemoryItemStore, character.QuestStore, uuid.UUID, character.Character, *stage.Stage) {
	t.Helper()
	ctx := context.Background()
	bus := events.NewBus()
	t.Cleanup(bus.Close)

	charRepo := character.NewMemoryCharacterStore()
	memItems := character.NewMemoryItemStore()
	var qStore character.QuestStore
	if questStoreOverride != nil {
		qStore = questStoreOverride(memItems)
	} else {
		qStore = character.NewMemoryQuestStore(memItems)
	}

	mergedCatalog := customCatalog
	if customCatalog != nil {
		itemCat, err := item.LoadCatalog("../../../data")
		if err != nil {
			t.Fatalf("item.LoadCatalog: %v", err)
		}
		baseCatalog, err := quest.LoadCatalog("../../../data", itemCat, func(string) bool { return true })
		if err != nil {
			t.Fatalf("quest.LoadCatalog: %v", err)
		}
		defs := make(map[quest.QuestID]quest.Definition, len(baseCatalog.Definitions)+len(customCatalog.Definitions))
		for id, def := range baseCatalog.Definitions {
			defs[id] = def
		}
		for id, def := range customCatalog.Definitions {
			defs[id] = def
		}
		mergedCatalog = &quest.Catalog{Definitions: defs}
	}

	g := New(Options{
		TickRateHz:       20,
		DataDir:          "../../../data",
		DefaultStage:     "town_square",
		ItemStore:        memItems,
		CharacterRepo:    charRepo,
		ProgressionStore: character.NewMemoryProgressionStore(),
		QuestStore:       qStore,
		QuestCatalog:     mergedCatalog,
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	rec := &questRecorder{}
	events.On(bus, func(evt gameevents.QuestStateUpdated) { rec.states = append(rec.states, evt) })
	events.On(bus, func(evt gameevents.QuestUpdated) { rec.updated = append(rec.updated, evt) })
	events.On(bus, func(evt gameevents.QuestCompleted) { rec.completed = append(rec.completed, evt) })
	events.On(bus, func(evt gameevents.QuestAbandoned) { rec.abandoned = append(rec.abandoned, evt) })
	events.On(bus, func(evt gameevents.ActionRejected) { rec.rejects = append(rec.rejects, evt) })

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Quester",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter: %v", err)
	}
	if err := charRepo.Create(ctx, ch); err != nil {
		t.Fatalf("charRepo.Create: %v", err)
	}

	sessID := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sessID, Character: ch})
	s := g.stages[g.defaultStageID]
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{
		SessionID:     sessID,
		CorrelationID: "load",
		StageID:       uuid.UUID(s.ID),
	})
	return g, bus, rec, memItems, qStore, sessID, ch, s
}

func emitKill(g *Game, s *stage.Stage, killerID ecs.EntityID, victimArch string) {
	victimID := s.SpawnEntity(uuid.New(), "Victim", stage.EntityCreature, victimArch, spatial.NewTransform(spatial.Vec3{}))
	g.handleEntityDied(stage.EntityDiedEvent{
		StageID:        s.ID,
		EntityID:       victimID,
		KillerEntityID: killerID,
		ArchetypeID:    victimArch,
		Kind:           stage.EntityCreature,
	})
}

func addCarriedStack(t *testing.T, s *stage.Stage, p *stage.Player, defID item.ItemDefinitionID, qty int32) {
	t.Helper()
	def, ok := s.ItemCatalog.Get(defID)
	if !ok {
		t.Fatalf("unknown item %q", defID)
	}
	inv, _ := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if _, rem, err := inv.AddStack(def, qty); err != nil || rem != 0 {
		t.Fatalf("AddStack(%s, %d): rem=%d err=%v", defID, qty, rem, err)
	}
	p.Inventory = inv.Clone()
}

func fillRemainingSlotsWithPebbles(t *testing.T, s *stage.Stage, p *stage.Player, defID item.ItemDefinitionID, qtyPerSlot int32) {
	t.Helper()
	inv, _ := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	for i := range inv.Slots {
		if inv.Slots[i].IsEmpty() {
			inv.Slots[i] = stage.ItemEntry{DefinitionID: defID, Quantity: qtyPerSlot}
		}
	}
	p.Inventory = inv.Clone()
}

func TestQuestKillProgressionAndNonMatchingCreatures(t *testing.T) {
	g, _, rec, _, _, sessID, _, s := setupQuestGame(t, nil, nil)
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID,
		CorrelationID: "acc",
		QuestID:       "forest_wolf_cull",
	})
	if len(rec.updated) != 1 || rec.updated[0].Quest.Status != "active" {
		t.Fatalf("expected active quest update, got %+v", rec.updated)
	}

	// Non-matching creatures (rat, rabbit) must NOT advance kill_wolves.
	rec.reset()
	emitKill(g, s, p.EntityID, "/creatures/wildlife/rat")
	emitKill(g, s, p.EntityID, "/creatures/wildlife/rabbit")
	if len(rec.updated) != 0 {
		t.Fatalf("expected non-matching kills not to advance quest, got %+v", rec.updated)
	}

	// Matching wolf kills advance 0 -> 1 -> 2 and cap at 2.
	emitKill(g, s, p.EntityID, "/creatures/wildlife/wolf")
	emitKill(g, s, p.EntityID, "/creatures/wildlife/wolf")
	emitKill(g, s, p.EntityID, "/creatures/wildlife/wolf")
	if len(rec.updated) != 2 {
		t.Fatalf("expected exactly 2 quest updates (capped at required 2), got %d", len(rec.updated))
	}
	last := rec.updated[len(rec.updated)-1].Quest
	if last.Objectives[0].Current != 2 || !last.Objectives[0].Completed {
		t.Fatalf("expected kill_wolves 2/2 completed, got %+v", last.Objectives[0])
	}
}

func TestQuestCollectDeliverInventorySyncAndEquippedExclusion(t *testing.T) {
	customCat := &quest.Catalog{
		Definitions: map[quest.QuestID]quest.Definition{
			"carry_cap": {
				ID:          "carry_cap",
				Title:       "Carry Leather Cap",
				Description: "Carry a Leather Cap in your pack.",
				Repeatable:  false,
				Objectives: []quest.ObjectiveDef{
					{ID: "have_cap", Type: quest.ObjectiveCollect, ItemDefID: "/armor/leather_cap", RequiredCount: 1},
				},
				Rewards: []quest.ItemReward{
					{ItemDefID: "/currency/gold_coin", Quantity: 10},
				},
			},
		},
	}
	g, _, rec, _, _, sessID, _, s := setupQuestGame(t, customCat, nil)
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	// Pre-owned carried item counts immediately upon accept.
	addCarriedStack(t, s, p, "/armor/leather_cap", 1)
	rec.reset()
	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID,
		CorrelationID: "acc-cap",
		QuestID:       "carry_cap",
	})
	if len(rec.updated) != 1 || rec.updated[0].Quest.Objectives[0].Current != 1 || !rec.updated[0].Quest.CanComplete {
		t.Fatalf("expected pre-owned carried cap to count immediately on accept, got %+v", rec.updated)
	}

	// Equipping removes the cap from carried inventory -> progress rolls back to 0.
	rec.reset()
	g.router.handleInventoryEquip(gameevents.InventoryEquipRequested{
		SessionID:     sessID,
		CorrelationID: "eq-cap",
		Slot:          0,
	})
	if len(rec.updated) != 1 || rec.updated[0].Quest.Objectives[0].Current != 0 || rec.updated[0].Quest.CanComplete {
		t.Fatalf("expected equipping cap to roll progress back to 0, got %+v", rec.updated)
	}

	// Unequipping returns the cap to carried inventory -> progress returns to 1.
	rec.reset()
	g.router.handleInventoryUnequip(gameevents.InventoryUnequipRequested{
		SessionID:     sessID,
		CorrelationID: "uneq-cap",
		Slot:          "head",
	})
	if len(rec.updated) != 1 || rec.updated[0].Quest.Objectives[0].Current != 1 || !rec.updated[0].Quest.CanComplete {
		t.Fatalf("expected unequipping cap to restore progress to 1, got %+v", rec.updated)
	}

	// Dropping removes the cap from carried inventory -> progress rolls back to 0.
	rec.reset()
	g.router.handleInventoryDrop(gameevents.InventoryDropRequested{
		SessionID:     sessID,
		CorrelationID: "drop-cap",
		Slot:          0,
		Quantity:      1,
	})
	if len(rec.updated) != 1 || rec.updated[0].Quest.Objectives[0].Current != 0 {
		t.Fatalf("expected dropping cap to roll progress back to 0, got %+v", rec.updated)
	}

	// Verify selling also rolls back a deliver quest's progress.
	g, _, rec2, _, _, sessID2, _, s2 := setupQuestGame(t, nil, nil)
	sess2, _ := g.sessions.getBySession(sessID2)
	p2 := sess2.player
	outfitter := g.stages[stage.StageID(uuid.MustParse("55555555-5555-4555-8555-555555555555"))]
	s2.RemovePlayer(p2.ID)
	sess2.stageID = outfitter.ID
	outfitter.AddPlayer(p2, stage.DefaultSpawnPoint)
	movePlayerImmediate(outfitter, g, sessID2, spatial.Vec3{X: 10, Z: 6.5})
	addCarriedStack(t, outfitter, p2, "/materials/wolf_pelt", 3)

	rec2.reset()
	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID2,
		CorrelationID: "acc-pelt",
		QuestID:       "pelt_shipment",
	})
	if len(rec2.updated) != 1 || rec2.updated[0].Quest.Objectives[0].Current != 3 || !rec2.updated[0].Quest.CanComplete {
		t.Fatalf("expected 3 pre-owned pelts to complete deliver objective, got %+v", rec2.updated)
	}

	rec2.reset()
	g.router.handleMerchantSell(gameevents.MerchantSellRequested{
		SessionID:     sessID2,
		CorrelationID: "sell-pelt",
		TargetID:      uuid.MustParse("55555555-0000-4000-8000-000000000002"),
		Slot:          0,
		Quantity:      1,
	})
	if len(rec2.updated) != 1 || rec2.updated[0].Quest.Objectives[0].Current != 2 || rec2.updated[0].Quest.CanComplete {
		t.Fatalf("expected selling 1 pelt to roll deliver progress back to 2/3, got %+v", rec2.updated)
	}
}

func TestQuestFullInventoryAtomicTurnIn(t *testing.T) {
	// Reward needs 1 slot (travelers_tonic); gold merges into existing gold stack (0 extra slots).
	// Delivering 3 wolf_pelt from a full 20/20 inventory frees 1 slot -> net capacity succeeds!
	g, _, rec, _, _, sessID, _, s := setupQuestGame(t, nil, nil)
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	addCarriedStack(t, s, p, "/materials/wolf_pelt", 3)
	addCarriedStack(t, s, p, "/currency/gold_coin", 10)
	fillRemainingSlotsWithPebbles(t, s, p, "/materials/rat_tail", 20)

	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID,
		CorrelationID: "acc-full-ok",
		QuestID:       "pelt_shipment",
	})
	rec.reset()
	g.router.handleQuestComplete(gameevents.QuestCompleteRequested{
		SessionID:     sessID,
		CorrelationID: "comp-full-ok",
		QuestID:       "pelt_shipment",
	})
	if len(rec.rejects) != 0 || len(rec.completed) != 1 {
		t.Fatalf("expected full-inventory turn-in to succeed when delivery frees needed slot, rejects=%+v completed=%+v", rec.rejects, rec.completed)
	}
	invAfter, _ := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if invAfter.TotalQuantity("/materials/wolf_pelt") != 0 ||
		invAfter.TotalQuantity("/consumables/travelers_tonic") != 1 ||
		invAfter.TotalQuantity("/currency/gold_coin") != 40 {
		t.Fatalf("unexpected inventory after full-inv turn-in: pelts=%d tonic=%d gold=%d",
			invAfter.TotalQuantity("/materials/wolf_pelt"),
			invAfter.TotalQuantity("/consumables/travelers_tonic"),
			invAfter.TotalQuantity("/currency/gold_coin"))
	}

	// Duplicate completion attempt must be rejected with zero extra rewards.
	rec.reset()
	g.router.handleQuestComplete(gameevents.QuestCompleteRequested{
		SessionID:     sessID,
		CorrelationID: "comp-dup",
		QuestID:       "pelt_shipment",
	})
	if len(rec.rejects) != 1 || len(rec.completed) != 0 {
		t.Fatalf("expected duplicate completion rejected, got rejects=%+v completed=%+v", rec.rejects, rec.completed)
	}
	invDup, _ := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if invDup.TotalQuantity("/currency/gold_coin") != 40 {
		t.Fatalf("expected no duplicate gold granted, got %d", invDup.TotalQuantity("/currency/gold_coin"))
	}

	// Now test insufficient net capacity: 20/20 full inventory with NO existing gold stack AND 4 pelts
	// (delivering 3 leaves 1 pelt in slot -> slotsFreed=0, rewards need 2 slots -> FAILS cleanly!).
	g2, _, rec2, _, _, sessID2, _, s2 := setupQuestGame(t, nil, nil)
	sess2, _ := g2.sessions.getBySession(sessID2)
	p2 := sess2.player

	addCarriedStack(t, s2, p2, "/materials/wolf_pelt", 4)
	fillRemainingSlotsWithPebbles(t, s2, p2, "/materials/rat_tail", 20)

	g2.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID2,
		CorrelationID: "acc-full-fail",
		QuestID:       "pelt_shipment",
	})
	rec2.reset()
	g2.router.handleQuestComplete(gameevents.QuestCompleteRequested{
		SessionID:     sessID2,
		CorrelationID: "comp-full-fail",
		QuestID:       "pelt_shipment",
	})
	if len(rec2.rejects) != 1 || len(rec2.completed) != 0 {
		t.Fatalf("expected turn-in rejected for insufficient net inventory space, got rejects=%+v completed=%+v", rec2.rejects, rec2.completed)
	}
	invFail, _ := ecs.Get[stage.InventoryComponent](s2.ECS, p2.EntityID)
	if invFail.TotalQuantity("/materials/wolf_pelt") != 4 || invFail.TotalQuantity("/consumables/travelers_tonic") != 0 {
		t.Fatalf("expected zero mutation after failed net-capacity check, pelts=%d tonic=%d",
			invFail.TotalQuantity("/materials/wolf_pelt"),
			invFail.TotalQuantity("/consumables/travelers_tonic"))
	}
}

type failingTurnInQuestStore struct {
	character.QuestStore
	failErr error
}

func (f *failingTurnInQuestStore) CompleteQuestTurnIn(_ context.Context, _ character.CharacterID, _ character.QuestRecord, _ []character.ItemRecord) error {
	return f.failErr
}

func TestQuestFailedTurnInAtomicity(t *testing.T) {
	failErr := errors.New("simulated db failure")
	g, _, rec, _, _, sessID, _, s := setupQuestGame(t, nil, func(mem *character.MemoryItemStore) character.QuestStore {
		return &failingTurnInQuestStore{
			QuestStore: character.NewMemoryQuestStore(mem),
			failErr:    failErr,
		}
	})
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player
	addCarriedStack(t, s, p, "/materials/wolf_pelt", 3)

	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID,
		CorrelationID: "acc-fail",
		QuestID:       "pelt_shipment",
	})
	rec.reset()
	g.router.handleQuestComplete(gameevents.QuestCompleteRequested{
		SessionID:     sessID,
		CorrelationID: "comp-fail",
		QuestID:       "pelt_shipment",
	})
	if len(rec.rejects) != 1 || len(rec.completed) != 0 {
		t.Fatalf("expected turn-in failure rejection, got rejects=%+v completed=%+v", rec.rejects, rec.completed)
	}
	inv, _ := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if inv.TotalQuantity("/materials/wolf_pelt") != 3 || inv.TotalQuantity("/currency/gold_coin") != 0 {
		t.Fatalf("expected items unconsumed and rewards ungranted after storage error, pelts=%d gold=%d",
			inv.TotalQuantity("/materials/wolf_pelt"),
			inv.TotalQuantity("/currency/gold_coin"))
	}
	qc, _ := ecs.Get[stage.QuestComponent](s.ECS, p.EntityID)
	if qc.State.Quests["pelt_shipment"].Status != quest.StatusActive || qc.State.Quests["pelt_shipment"].RewardGranted {
		t.Fatalf("expected quest to remain active after failed turn-in, got %+v", qc.State.Quests["pelt_shipment"])
	}
}

func TestQuestAbandonAndInteractObjective(t *testing.T) {
	guardArchID := "/characters/humanoids/guards/town_guard"
	informantArchID := "/characters/humanoids/informant/town_informant"
	customCat := &quest.Catalog{
		Definitions: map[quest.QuestID]quest.Definition{
			"check_guard": {
				ID:          "check_guard",
				Title:       "Check on the Guard",
				Description: "Speak with the Town Guard.",
				Repeatable:  false,
				Objectives: []quest.ObjectiveDef{
					{ID: "talk_guard", Type: quest.ObjectiveInteract, TargetID: guardArchID, RequiredCount: 1},
				},
				Rewards: []quest.ItemReward{
					{ItemDefID: "/currency/gold_coin", Quantity: 5},
				},
			},
		},
	}
	g, _, rec, _, _, sessID, _, s := setupQuestGame(t, customCat, nil)
	sess, _ := g.sessions.getBySession(sessID)

	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID,
		CorrelationID: "acc-guard",
		QuestID:       "check_guard",
	})

	// Non-matching interaction does not advance.
	rec.reset()
	g.router.notifyInteractionResolved(s, sess, informantArchID)
	if len(rec.updated) != 0 {
		t.Fatalf("expected non-matching interaction not to advance quest, got %+v", rec.updated)
	}

	// Matching authored archetype ID completes objective.
	g.router.notifyInteractionResolved(s, sess, guardArchID)
	if len(rec.updated) != 1 || rec.updated[0].Quest.Objectives[0].Current != 1 || !rec.updated[0].Quest.CanComplete {
		t.Fatalf("expected matching interaction to complete objective, got %+v", rec.updated)
	}

	// Abandoning stops further progress updates.
	rec.reset()
	g.router.handleQuestAbandon(gameevents.QuestAbandonRequested{
		SessionID:     sessID,
		CorrelationID: "abn-guard",
		QuestID:       "check_guard",
	})
	if len(rec.abandoned) != 1 || rec.abandoned[0].Quest.Status != "abandoned" {
		t.Fatalf("expected QuestAbandoned event, got %+v", rec.abandoned)
	}
	rec.reset()
	g.router.notifyInteractionResolved(s, sess, guardArchID)
	if len(rec.updated) != 0 {
		t.Fatalf("expected abandoned quest not to advance further, got %+v", rec.updated)
	}
}

func TestQuestTurnInTargetContextEnforcement(t *testing.T) {
	innkeeperArchID := "/characters/humanoids/inn/innkeeper"
	customCat := &quest.Catalog{
		Definitions: map[quest.QuestID]quest.Definition{
			"inn_delivery": {
				ID:             "inn_delivery",
				Title:          "Inn Delivery",
				Description:    "Deliver a Wolf Pelt to the Innkeeper.",
				Repeatable:     false,
				TurnInTargetID: innkeeperArchID,
				Objectives: []quest.ObjectiveDef{
					{ID: "deliver_pelt", Type: quest.ObjectiveDeliver, ItemDefID: "/materials/wolf_pelt", RequiredCount: 1},
				},
				Rewards: []quest.ItemReward{
					{ItemDefID: "/currency/gold_coin", Quantity: 10},
				},
			},
		},
	}
	g, _, rec, _, _, sessID, _, s := setupQuestGame(t, customCat, nil)
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player
	addCarriedStack(t, s, p, "/materials/wolf_pelt", 1)

	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID,
		CorrelationID: "acc-inn",
		QuestID:       "inn_delivery",
	})
	if len(rec.updated) != 1 || rec.updated[0].Quest.Objectives[0].Current != 1 || rec.updated[0].Quest.CanComplete {
		t.Fatalf("expected NPC-bound quest to have CanComplete=false in Quest Log view, got %+v", rec.updated)
	}

	// Unrestricted quest.complete without matching TurnInContext must be rejected.
	rec.reset()
	g.router.handleQuestComplete(gameevents.QuestCompleteRequested{
		SessionID:     sessID,
		CorrelationID: "comp-unrestricted",
		QuestID:       "inn_delivery",
	})
	if len(rec.rejects) != 1 || len(rec.completed) != 0 {
		t.Fatalf("expected unrestricted turn-in rejected, got rejects=%+v completed=%+v", rec.rejects, rec.completed)
	}
	if _, err := g.questSys.PrepareTurnIn(s, p, "inn_delivery", systems.TurnInContext{TargetArchetypeID: "/characters/humanoids/guards/town_guard"}, time.Now().UTC()); !errors.Is(err, quest.ErrTurnInTargetRequired) {
		t.Fatalf("expected ErrTurnInTargetRequired for wrong turn-in target, got %v", err)
	}
	if _, err := g.questSys.PrepareTurnIn(s, p, "inn_delivery", systems.TurnInContext{TargetArchetypeID: innkeeperArchID}, time.Now().UTC()); err != nil {
		t.Fatalf("expected PrepareTurnIn to succeed with matching TurnInContext, got %v", err)
	}
}

type failingProgressSaveQuestStore struct {
	character.QuestStore
	failSaves bool
	failErr   error
}

func (f *failingProgressSaveQuestStore) SaveCharacterQuest(ctx context.Context, characterID character.CharacterID, record character.QuestRecord) error {
	if f.failSaves {
		return f.failErr
	}
	return f.QuestStore.SaveCharacterQuest(ctx, characterID, record)
}

func TestQuestProgressSaveFailurePreservesInMemoryState(t *testing.T) {
	guardArchID := "/characters/humanoids/guards/town_guard"
	customCat := &quest.Catalog{
		Definitions: map[quest.QuestID]quest.Definition{
			"mixed_quest": {
				ID:          "mixed_quest",
				Title:       "Mixed Quest",
				Description: "Slay a wolf, carry a pelt, speak to the guard.",
				Repeatable:  false,
				Objectives: []quest.ObjectiveDef{
					{ID: "kill_wolf", Type: quest.ObjectiveKill, TargetArchetypeID: "/creatures/wildlife/wolf", RequiredCount: 1},
					{ID: "collect_pelt", Type: quest.ObjectiveCollect, ItemDefID: "/materials/wolf_pelt", RequiredCount: 1},
					{ID: "talk_guard", Type: quest.ObjectiveInteract, TargetID: guardArchID, RequiredCount: 1},
				},
				Rewards: []quest.ItemReward{
					{ItemDefID: "/currency/gold_coin", Quantity: 10},
				},
			},
		},
	}

	var storeWrap *failingProgressSaveQuestStore
	g, _, rec, _, _, sessID, _, s := setupQuestGame(t, customCat, func(mem *character.MemoryItemStore) character.QuestStore {
		storeWrap = &failingProgressSaveQuestStore{
			QuestStore: character.NewMemoryQuestStore(mem),
			failErr:    errors.New("simulated save failure"),
		}
		return storeWrap
	})
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	// Allow initial accept to succeed, then fail all subsequent progress saves.
	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{
		SessionID:     sessID,
		CorrelationID: "acc-mixed",
		QuestID:       "mixed_quest",
	})
	storeWrap.failSaves = true
	rec.reset()

	// 1. Kill progression save failure leaves in-memory progress at 0 and emits no update.
	emitKill(g, s, p.EntityID, "/creatures/wildlife/wolf")
	// 2. Inventory sync save failure leaves in-memory progress at 0 and emits no update.
	addCarriedStack(t, s, p, "/materials/wolf_pelt", 1)
	g.router.notifyInventoryChanged(s, sess)
	// 3. Interaction progression save failure leaves in-memory progress at 0 and emits no update.
	g.router.notifyInteractionResolved(s, sess, guardArchID)

	if len(rec.updated) != 0 {
		t.Fatalf("expected zero QuestUpdated events when persistence fails, got %+v", rec.updated)
	}
	qc, _ := ecs.Get[stage.QuestComponent](s.ECS, p.EntityID)
	prog := qc.State.Quests["mixed_quest"]
	if prog.ObjectiveCount("kill_wolf") != 0 || prog.ObjectiveCount("collect_pelt") != 0 || prog.ObjectiveCount("talk_guard") != 0 {
		t.Fatalf("expected all in-memory objective counts to remain 0 after failed saves, got %+v", prog.Objectives)
	}
	if p.Quests.Quests["mixed_quest"].ObjectiveCount("kill_wolf") != 0 ||
		p.Quests.Quests["mixed_quest"].ObjectiveCount("collect_pelt") != 0 ||
		p.Quests.Quests["mixed_quest"].ObjectiveCount("talk_guard") != 0 {
		t.Fatalf("expected Player.Quests counts to remain 0 after failed saves, got %+v", p.Quests.Quests["mixed_quest"].Objectives)
	}
}

func TestQuestPersistenceAcrossSQLiteReconnect(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "quest_e2e.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "quest_e2e_user",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(accID),
		"Persister",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create: %v", err)
	}

	startGame := func(openDB *storage.DB) (*Game, *events.Bus, *questRecorder, uuid.UUID, *stage.Stage) {
		bus := events.NewBus()
		g := New(Options{
			TickRateHz:       20,
			DataDir:          "../../../data",
			DefaultStage:     "town_square",
			ItemStore:        openDB.CharacterItems(),
			CharacterRepo:    openDB.Characters(),
			ProgressionStore: openDB.CharacterProgression(),
			QuestStore:       openDB.CharacterQuests(),
		}, bus)
		if err := g.Start(ctx); err != nil {
			t.Fatalf("Game.Start: %v", err)
		}
		rec := &questRecorder{}
		events.On(bus, func(evt gameevents.QuestStateUpdated) { rec.states = append(rec.states, evt) })
		events.On(bus, func(evt gameevents.QuestUpdated) { rec.updated = append(rec.updated, evt) })
		events.On(bus, func(evt gameevents.QuestCompleted) { rec.completed = append(rec.completed, evt) })
		events.On(bus, func(evt gameevents.ActionRejected) { rec.rejects = append(rec.rejects, evt) })

		sid := uuid.New()
		g.handleConnect(netevents.SessionConnected{SessionID: sid, Character: ch})
		s := g.stages[g.defaultStageID]
		g.router.handleStageLoaded(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load", StageID: uuid.UUID(s.ID)})
		return g, bus, rec, sid, s
	}

	// Session 1: accept forest_wolf_cull, kill 1 wolf, pick up 1 wolf pelt, disconnect & close DB.
	g1, bus1, _, sid1, s1 := startGame(db)
	sess1, _ := g1.sessions.getBySession(sid1)
	g1.router.handleQuestAccept(gameevents.QuestAcceptRequested{SessionID: sid1, CorrelationID: "acc", QuestID: "forest_wolf_cull"})
	emitKill(g1, s1, sess1.player.EntityID, "/creatures/wildlife/wolf")
	addCarriedStack(t, s1, sess1.player, "/materials/wolf_pelt", 1)
	g1.router.notifyInventoryChanged(s1, sess1)
	g1.handleDisconnect(sid1)
	_ = db.Close()
	bus1.Close()

	// Session 2: reopen DB, reconnect, verify partial progress survives, finish & complete quest.
	db2, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("re-open storage: %v", err)
	}
	g2, bus2, rec2, sid2, s2 := startGame(db2)
	if len(rec2.states) != 1 || len(rec2.states[0].Quests) != 1 {
		t.Fatalf("expected 1 persisted quest on reconnect, got %+v", rec2.states)
	}
	q2 := rec2.states[0].Quests[0]
	if q2.Status != "active" || q2.Objectives[0].Current != 1 || q2.Objectives[1].Current != 1 {
		t.Fatalf("expected partial progress (1/2 kill, 1/2 collect) to survive reconnect, got %+v", q2)
	}

	sess2, _ := g2.sessions.getBySession(sid2)
	emitKill(g2, s2, sess2.player.EntityID, "/creatures/wildlife/wolf")
	addCarriedStack(t, s2, sess2.player, "/materials/wolf_pelt", 1)
	g2.router.notifyInventoryChanged(s2, sess2)
	g2.router.handleQuestComplete(gameevents.QuestCompleteRequested{SessionID: sid2, CorrelationID: "comp", QuestID: "forest_wolf_cull"})
	if len(rec2.completed) != 1 || rec2.completed[0].Quest.Status != "completed" {
		t.Fatalf("expected quest completion to succeed, got rejects=%+v completed=%+v", rec2.rejects, rec2.completed)
	}
	g2.handleDisconnect(sid2)
	_ = db2.Close()
	bus2.Close()

	// Session 3: reopen DB, reconnect, verify completion & reward items persist.
	db3, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("re-open storage 3: %v", err)
	}
	defer db3.Close()
	_, bus3, rec3, sid3, s3 := startGame(db3)
	defer bus3.Close()

	if len(rec3.states) != 1 || len(rec3.states[0].Quests) != 1 || rec3.states[0].Quests[0].Status != "completed" || !rec3.states[0].Quests[0].RewardGranted {
		t.Fatalf("expected completed quest with reward_granted=true after reconnect, got %+v", rec3.states)
	}
	items3, err := db3.CharacterItems().LoadCharacterItems(ctx, ch.ID)
	if err != nil {
		t.Fatalf("LoadCharacterItems: %v", err)
	}
	hasPotions, hasGold := false, false
	for _, it := range items3 {
		if it.DefinitionID == "/consumables/minor_healing_potion" && it.Quantity == 2 {
			hasPotions = true
		}
		if it.DefinitionID == "/currency/gold_coin" && it.Quantity == 25 {
			hasGold = true
		}
	}
	if !hasPotions || !hasGold {
		t.Fatalf("expected persisted quest reward items (2 potions, 25 gold), got %+v (stage=%s sid=%s)", items3, s3.Slug, sid3)
	}
}
