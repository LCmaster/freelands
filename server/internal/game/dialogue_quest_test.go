package game

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/LCmaster/freelands/server/internal/storage"
	"github.com/google/uuid"
)

type dialogueQuestRecorder struct {
	dlgStates []gameevents.DialogueStateUpdated
	dlgEnded  []gameevents.DialogueEnded
	qStates   []gameevents.QuestStateUpdated
	qUpdated  []gameevents.QuestUpdated
	qDone     []gameevents.QuestCompleted
	invViews  []gameevents.PlayerInventoryUpdated
	rejects   []gameevents.ActionRejected
}

func (r *dialogueQuestRecorder) reset() {
	r.dlgStates = nil
	r.dlgEnded = nil
	r.qStates = nil
	r.qUpdated = nil
	r.qDone = nil
	r.invViews = nil
	r.rejects = nil
}

func attachDQRecorder(bus *events.Bus) *dialogueQuestRecorder {
	rec := &dialogueQuestRecorder{}
	events.On(bus, func(evt gameevents.DialogueStateUpdated) { rec.dlgStates = append(rec.dlgStates, evt) })
	events.On(bus, func(evt gameevents.DialogueEnded) { rec.dlgEnded = append(rec.dlgEnded, evt) })
	events.On(bus, func(evt gameevents.QuestStateUpdated) { rec.qStates = append(rec.qStates, evt) })
	events.On(bus, func(evt gameevents.QuestUpdated) { rec.qUpdated = append(rec.qUpdated, evt) })
	events.On(bus, func(evt gameevents.QuestCompleted) { rec.qDone = append(rec.qDone, evt) })
	events.On(bus, func(evt gameevents.PlayerInventoryUpdated) { rec.invViews = append(rec.invViews, evt) })
	events.On(bus, func(evt gameevents.ActionRejected) { rec.rejects = append(rec.rejects, evt) })
	return rec
}

func setupDialogueQuestGame(
	t *testing.T,
	questStoreOverride func(*character.MemoryItemStore) character.QuestStore,
) (*Game, *events.Bus, *dialogueQuestRecorder, *character.MemoryItemStore, character.QuestStore, uuid.UUID, character.Character, *stage.Stage) {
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

	g := New(Options{
		TickRateHz:       20,
		DataDir:          "../../../data",
		DefaultStage:     "inn",
		ItemStore:        memItems,
		CharacterRepo:    charRepo,
		ProgressionStore: character.NewMemoryProgressionStore(),
		QuestStore:       qStore,
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	rec := attachDQRecorder(bus)
	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Patron",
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
	inn := g.stages[g.defaultStageID]
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{
		SessionID:     sessID,
		CorrelationID: "load-inn",
		StageID:       uuid.UUID(inn.ID),
	})
	movePlayerImmediate(inn, g, sessID, spatial.Vec3{X: 0.9, Z: -4.8})
	rec.reset()
	return g, bus, rec, memItems, qStore, sessID, ch, inn
}

func hasDialogueResponse(responses []gameevents.DialogueResponseOptionView, id string) bool {
	for _, r := range responses {
		if r.ID == id {
			return true
		}
	}
	return false
}

func TestDialogueQuestStartupCrossValidation(t *testing.T) {
	ctx := context.Background()
	bus := events.NewBus()
	t.Cleanup(bus.Close)

	badCatalog := &quest.Catalog{
		Definitions: map[quest.QuestID]quest.Definition{
			"other_quest": {
				ID:          "other_quest",
				Title:       "Other",
				Description: "Placeholder",
				Objectives: []quest.ObjectiveDef{
					{ID: "o1", Type: quest.ObjectiveKill, TargetArchetypeID: "/creatures/wildlife/rat", RequiredCount: 1},
				},
			},
		},
	}

	g := New(Options{
		TickRateHz:       20,
		DataDir:          "../../../data",
		DefaultStage:     "inn",
		ItemStore:        character.NewMemoryItemStore(),
		CharacterRepo:    character.NewMemoryCharacterStore(),
		ProgressionStore: character.NewMemoryProgressionStore(),
		QuestCatalog:     badCatalog,
	}, bus)
	err := g.Start(ctx)
	if !errors.Is(err, dialogue.ErrInvalidDialogue) {
		t.Fatalf("expected ErrInvalidDialogue from startup quest cross-validation, got %v", err)
	}
}

func TestDialogueQuestFullInnkeeperLifecycleAndRepeatablePolicy(t *testing.T) {
	g, _, rec, _, qStore, sessID, ch, inn := setupDialogueQuestGame(t, nil)
	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	// 1. Quest available: decline path leaves quest unaccepted.
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t1", TargetID: innkeeperID})
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "greeting" || !hasDialogueResponse(rec.dlgStates[0].Responses, "ask_cellar") {
		t.Fatalf("expected greeting with ask_cellar, got %+v", rec.dlgStates)
	}
	dlg1 := rec.dlgStates[0].DialogueSessionID
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "ask1", DialogueSessionID: dlg1,
		NPCID: innkeeperID, NodeID: "greeting", ResponseID: "ask_cellar",
	})
	if len(rec.dlgStates) != 2 || rec.dlgStates[1].NodeID != "cellar_rats" || !hasDialogueResponse(rec.dlgStates[1].Responses, "accept_cellar_rats") {
		t.Fatalf("expected cellar_rats offer with accept_cellar_rats, got %+v", rec.dlgStates)
	}
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "dec1", DialogueSessionID: dlg1,
		NPCID: innkeeperID, NodeID: "cellar_rats", ResponseID: "decline_cellar_rats",
	})
	if len(rec.dlgStates) != 3 || rec.dlgStates[2].NodeID != "cellar_quest_declined" || !rec.dlgStates[2].IsTerminal {
		t.Fatalf("expected terminal cellar_quest_declined, got %+v", rec.dlgStates)
	}
	if len(rec.qUpdated) != 0 {
		t.Fatalf("expected no quest accepted on decline, got %+v", rec.qUpdated)
	}

	// 2. Accept through dialogue: persisted & QuestUpdated published.
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t2", TargetID: innkeeperID})
	dlg2 := rec.dlgStates[0].DialogueSessionID
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "ask2", DialogueSessionID: dlg2,
		NPCID: innkeeperID, NodeID: "greeting", ResponseID: "ask_cellar",
	})
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "acc2", DialogueSessionID: dlg2,
		NPCID: innkeeperID, NodeID: "cellar_rats", ResponseID: "accept_cellar_rats",
	})
	if len(rec.rejects) != 0 {
		t.Fatalf("unexpected rejection on accept: %+v", rec.rejects)
	}
	if len(rec.qUpdated) != 1 || rec.qUpdated[0].Quest.QuestID != "inn_cellar_rats" || rec.qUpdated[0].Quest.Status != "active" {
		t.Fatalf("expected active inn_cellar_rats QuestUpdated, got %+v", rec.qUpdated)
	}
	if len(rec.dlgStates) != 3 || rec.dlgStates[2].NodeID != "cellar_quest_accepted" || !rec.dlgStates[2].IsTerminal {
		t.Fatalf("expected terminal cellar_quest_accepted, got %+v", rec.dlgStates)
	}
	recs, err := qStore.LoadCharacterQuests(context.Background(), ch.ID)
	if err != nil || len(recs) != 1 || recs[0].QuestID != "inn_cellar_rats" || recs[0].Status != quest.StatusActive {
		t.Fatalf("expected active quest persisted in store, recs=%+v err=%v", recs, err)
	}

	// 3 & 4. Quest active & objectives incomplete: enters cellar_in_progress, turn-in unavailable.
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t3", TargetID: innkeeperID})
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "cellar_in_progress" {
		t.Fatalf("expected cellar_in_progress while active & incomplete, got %+v", rec.dlgStates)
	}
	if hasDialogueResponse(rec.dlgStates[0].Responses, "turn_in_cellar_rats") {
		t.Fatalf("turn_in_cellar_rats must not appear while incomplete")
	}
	dlg3 := rec.dlgStates[0].DialogueSessionID
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "forge-turnin", DialogueSessionID: dlg3,
		NPCID: innkeeperID, NodeID: "cellar_in_progress", ResponseID: "turn_in_cellar_rats",
	})
	if len(rec.rejects) != 1 || len(rec.qDone) != 0 {
		t.Fatalf("expected forged turn-in rejected, rejects=%+v done=%+v", rec.rejects, rec.qDone)
	}

	// Kill 5 rats but carry only 9 tails -> still incomplete.
	for range 5 {
		emitKill(g, inn, p.EntityID, "/creatures/wildlife/rat")
	}
	addCarriedStack(t, inn, p, "/materials/rat_tail", 9)
	g.router.notifyInventoryChanged(inn, sess)
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t4", TargetID: innkeeperID})
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "cellar_in_progress" {
		t.Fatalf("expected cellar_in_progress with only 9/10 tails, got %+v", rec.dlgStates)
	}

	// 5. Objectives complete: 10th rat tail switches entry rule to cellar_turn_in.
	addCarriedStack(t, inn, p, "/materials/rat_tail", 1)
	g.router.notifyInventoryChanged(inn, sess)
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t5", TargetID: innkeeperID})
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "cellar_turn_in" || !hasDialogueResponse(rec.dlgStates[0].Responses, "turn_in_cellar_rats") {
		t.Fatalf("expected cellar_turn_in with turn_in_cellar_rats, got %+v", rec.dlgStates)
	}

	// 6. Turn in to correct NPC (Innkeeper): items consumed, gold granted, completed, terminal ack.
	dlg5 := rec.dlgStates[0].DialogueSessionID
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "ti-ok", DialogueSessionID: dlg5,
		NPCID: innkeeperID, NodeID: "cellar_turn_in", ResponseID: "turn_in_cellar_rats",
	})
	if len(rec.rejects) != 0 {
		t.Fatalf("unexpected rejection on turn-in: %+v", rec.rejects)
	}
	if len(rec.qDone) != 1 || rec.qDone[0].Quest.Status != "completed" || !rec.qDone[0].Quest.RewardGranted {
		t.Fatalf("expected QuestCompleted event, got %+v", rec.qDone)
	}
	if len(rec.invViews) == 0 {
		t.Fatal("expected PlayerInventoryUpdated published on turn-in")
	}
	inv, _ := ecs.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	if inv.TotalQuantity("/materials/rat_tail") != 0 || inv.TotalQuantity("/currency/gold_coin") != 50 {
		t.Fatalf("expected 0 rat tails and 50 gold coins after turn-in, tails=%d gold=%d",
			inv.TotalQuantity("/materials/rat_tail"), inv.TotalQuantity("/currency/gold_coin"))
	}
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "cellar_quest_completed" || !rec.dlgStates[0].IsTerminal {
		t.Fatalf("expected terminal cellar_quest_completed, got %+v", rec.dlgStates)
	}
	if len(rec.dlgEnded) != 1 || rec.dlgEnded[0].Reason != npc.DialogueEndCompleted {
		t.Fatalf("expected DialogueEnded(completed), got %+v", rec.dlgEnded)
	}

	// 12. Repeatable policy (repeatable: false): enters greeting_after_rats, cannot re-accept.
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t6", TargetID: innkeeperID})
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "greeting_after_rats" {
		t.Fatalf("expected greeting_after_rats after completion, got %+v", rec.dlgStates)
	}
	if hasDialogueResponse(rec.dlgStates[0].Responses, "ask_cellar") {
		t.Fatalf("completed non-repeatable quest must not offer ask_cellar again")
	}
	if g.sys.quest.IsAvailable(inn, p, "inn_cellar_rats") {
		t.Fatal("expected IsAvailable=false for completed repeatable:false quest")
	}

	// Verify repeatable:true reports available=true after completion.
	repCat := &quest.Catalog{
		Definitions: map[quest.QuestID]quest.Definition{
			"rep_q": {
				ID:          "rep_q",
				Title:       "Repeatable",
				Description: "Test repeatable.",
				Repeatable:  true,
				Objectives:  []quest.ObjectiveDef{{ID: "k", Type: quest.ObjectiveKill, TargetArchetypeID: "/creatures/wildlife/rat", RequiredCount: 1}},
			},
		},
	}
	repSys := npc.NewQuest(repCat)
	p.Quests.Quests["rep_q"] = &quest.Progress{QuestID: "rep_q", Status: quest.StatusCompleted, RewardGranted: true}
	ecs.Set(inn.ECS, p.EntityID, stage.QuestComponent{State: p.Quests.Clone()})
	if !repSys.IsAvailable(inn, p, "rep_q") {
		t.Fatal("expected IsAvailable=true for completed repeatable:true quest")
	}
}

func TestDialogueQuestWrongNPCTurnInRejected(t *testing.T) {
	g, _, rec, _, _, sessID, _, inn := setupDialogueQuestGame(t, nil)
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	// Switch to Town Square and give the Informant a dialogue attempting to turn in Innkeeper's quest.
	town := g.findStageBySlug("town_square")
	informantID := uuid.MustParse("11111111-0000-4000-8000-000000000010")
	inn.RemovePlayer(p.ID)
	sess.stageID = town.ID
	town.AddPlayer(p, stage.DefaultSpawnPoint)
	movePlayerImmediate(town, g, sessID, spatial.Vec3{X: 16, Z: 22})

	wrongDlgCat := &dialogue.Catalog{
		Definitions: map[string]dialogue.Definition{
			"town_informant": {
				ID: "town_informant",
				EntryRules: []dialogue.EntryRule{
					{Condition: dialogue.Condition{Type: dialogue.ConditionAlways}, NodeID: "greeting"},
				},
				Nodes: map[string]dialogue.Node{
					"greeting": {
						Text: "Want me to take those tails?",
						Responses: []dialogue.Response{
							{
								ID:         "wrong_turn_in",
								Text:       "Turn in rat tails here.",
								Condition:  &dialogue.Condition{Type: dialogue.ConditionQuestReadyToTurnIn, QuestID: "inn_cellar_rats"},
								Action:     dialogue.ActionQuestTurnIn,
								QuestID:    "inn_cellar_rats",
								NextNodeID: "done",
							},
						},
					},
					"done": {Text: "Done.", Responses: []dialogue.Response{}},
				},
			},
		},
	}
	dlgSys := npc.NewDialogue(wrongDlgCat)
	dlgSys.QuestSys = g.sys.quest
	g.sys.dialogue = dlgSys
	g.router.dialogue.dialogue = dlgSys

	// Make quest ready to turn in.
	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{SessionID: sessID, CorrelationID: "acc", QuestID: "inn_cellar_rats"})
	for range 5 {
		emitKill(g, town, p.EntityID, "/creatures/wildlife/rat")
	}
	addCarriedStack(t, town, p, "/materials/rat_tail", 10)
	g.router.notifyInventoryChanged(town, sess)

	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "talk-inf", TargetID: informantID})
	if len(rec.dlgStates) != 1 {
		t.Fatalf("expected informant dialogue opened, got %+v", rec.dlgStates)
	}
	dlgID := rec.dlgStates[0].DialogueSessionID
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "wrong-ti", DialogueSessionID: dlgID,
		NPCID: informantID, NodeID: "greeting", ResponseID: "wrong_turn_in",
	})
	if len(rec.rejects) != 1 || rec.rejects[0].Code != gameevents.RejectionInvalidStageState {
		t.Fatalf("expected RejectionInvalidStageState for wrong NPC turn-in, got %+v", rec.rejects)
	}
	if len(rec.qDone) != 0 || len(rec.dlgEnded) != 0 || sess.activeDialogue == nil {
		t.Fatalf("expected quest not completed and dialogue kept open, done=%+v ended=%+v active=%+v", rec.qDone, rec.dlgEnded, sess.activeDialogue)
	}
	inv, _ := ecs.Get[stage.InventoryComponent](town.ECS, p.EntityID)
	if inv.TotalQuantity("/materials/rat_tail") != 10 || inv.TotalQuantity("/currency/gold_coin") != 0 {
		t.Fatalf("expected no items consumed or gold granted, tails=%d gold=%d",
			inv.TotalQuantity("/materials/rat_tail"), inv.TotalQuantity("/currency/gold_coin"))
	}
}

func TestDialogueQuestStaleConditionReEvaluationAndRefresh(t *testing.T) {
	g, _, rec, _, _, sessID, _, inn := setupDialogueQuestGame(t, nil)
	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	// Case A: accept becomes stale after opening cellar_rats.
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t1", TargetID: innkeeperID})
	dlg1 := rec.dlgStates[0].DialogueSessionID
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "ask1", DialogueSessionID: dlg1,
		NPCID: innkeeperID, NodeID: "greeting", ResponseID: "ask_cellar",
	})
	// Accept outside the dialogue choice while cellar_rats is open.
	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{SessionID: sessID, CorrelationID: "side-acc", QuestID: "inn_cellar_rats"})

	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "stale-acc", DialogueSessionID: dlg1,
		NPCID: innkeeperID, NodeID: "cellar_rats", ResponseID: "accept_cellar_rats",
	})
	if len(rec.rejects) != 1 || rec.rejects[0].Code != gameevents.RejectionNotInteractable {
		t.Fatalf("expected RejectionNotInteractable for stale accept choice, got %+v", rec.rejects)
	}
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "cellar_rats" || hasDialogueResponse(rec.dlgStates[0].Responses, "accept_cellar_rats") {
		t.Fatalf("expected refreshed cellar_rats state without accept_cellar_rats, got %+v", rec.dlgStates)
	}
	if sess.activeDialogue == nil || sess.activeDialogue.SessionID != dlg1 {
		t.Fatalf("expected dialogue session preserved after stale accept rejection, got %+v", sess.activeDialogue)
	}

	// Case B: turn-in becomes stale after rat tails are removed while cellar_turn_in is open.
	for range 5 {
		emitKill(g, inn, p.EntityID, "/creatures/wildlife/rat")
	}
	addCarriedStack(t, inn, p, "/materials/rat_tail", 10)
	g.router.notifyInventoryChanged(inn, sess)

	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t2", TargetID: innkeeperID})
	dlg2 := rec.dlgStates[0].DialogueSessionID
	if rec.dlgStates[0].NodeID != "cellar_turn_in" || !hasDialogueResponse(rec.dlgStates[0].Responses, "turn_in_cellar_rats") {
		t.Fatalf("expected cellar_turn_in with turn_in_cellar_rats, got %+v", rec.dlgStates[0])
	}

	// Remove 1 Rat Tail while dialogue remains open.
	inv, _ := ecs.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	if err := inv.RemoveStack("/materials/rat_tail", 1); err != nil {
		t.Fatalf("RemoveStack: %v", err)
	}
	p.Inventory = inv.Clone()

	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "stale-ti", DialogueSessionID: dlg2,
		NPCID: innkeeperID, NodeID: "cellar_turn_in", ResponseID: "turn_in_cellar_rats",
	})
	if len(rec.rejects) != 1 || rec.rejects[0].Code != gameevents.RejectionNotInteractable {
		t.Fatalf("expected RejectionNotInteractable for stale turn-in, got %+v", rec.rejects)
	}
	if len(rec.qDone) != 0 {
		t.Fatalf("expected quest not completed on stale turn-in")
	}
	if len(rec.dlgStates) != 1 || rec.dlgStates[0].NodeID != "cellar_turn_in" || hasDialogueResponse(rec.dlgStates[0].Responses, "turn_in_cellar_rats") {
		t.Fatalf("expected refreshed cellar_turn_in state without turn_in_cellar_rats, got %+v", rec.dlgStates)
	}
	if sess.activeDialogue == nil || sess.activeDialogue.SessionID != dlg2 {
		t.Fatalf("expected dialogue session preserved after stale turn-in, got %+v", sess.activeDialogue)
	}
}

func TestDialogueQuestFullInventoryNetCapacity(t *testing.T) {
	g, _, rec, _, _, sessID, _, inn := setupDialogueQuestGame(t, nil)
	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	// Accept quest and complete kill objective.
	g.router.handleQuestAccept(gameevents.QuestAcceptRequested{SessionID: sessID, CorrelationID: "acc", QuestID: "inn_cellar_rats"})
	for range 5 {
		emitKill(g, inn, p.EntityID, "/creatures/wildlife/rat")
	}

	// Fill 19 slots with non-gold items and put 11 Rat Tails in slot 19 (consuming 10 leaves 1 -> 0 slots freed!).
	wolfDef, ok := inn.ItemCatalog.Get("/materials/wolf_pelt")
	if !ok {
		t.Fatal("missing wolf_pelt")
	}
	inv, _ := ecs.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	for i := range 19 {
		inv.Slots[i] = stage.ItemEntry{DefinitionID: wolfDef.ID, Quantity: wolfDef.MaxStack}
	}
	inv.Slots[19] = stage.ItemEntry{DefinitionID: "/materials/rat_tail", Quantity: 11}
	p.Inventory = inv.Clone()

	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t1", TargetID: innkeeperID})
	dlgID := rec.dlgStates[0].DialogueSessionID
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "ti-full", DialogueSessionID: dlgID,
		NPCID: innkeeperID, NodeID: "cellar_turn_in", ResponseID: "turn_in_cellar_rats",
	})
	if len(rec.rejects) != 1 || len(rec.qDone) != 0 || len(rec.dlgEnded) != 0 || sess.activeDialogue == nil {
		t.Fatalf("expected atomic failure on full inventory, rejects=%+v done=%+v ended=%+v active=%+v",
			rec.rejects, rec.qDone, rec.dlgEnded, sess.activeDialogue)
	}
	if inv.TotalQuantity("/materials/rat_tail") != 11 || inv.TotalQuantity("/currency/gold_coin") != 0 {
		t.Fatalf("expected unchanged inventory on failed net-capacity turn-in, tails=%d gold=%d",
			inv.TotalQuantity("/materials/rat_tail"), inv.TotalQuantity("/currency/gold_coin"))
	}

	// Reduce Rat Tails to exact 10 -> consuming them frees 1 slot for 50 Gold Coins.
	inv.Slots[19] = stage.ItemEntry{DefinitionID: "/materials/rat_tail", Quantity: 10}
	p.Inventory = inv.Clone()
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID, CorrelationID: "ti-exact", DialogueSessionID: dlgID,
		NPCID: innkeeperID, NodeID: "cellar_turn_in", ResponseID: "turn_in_cellar_rats",
	})
	if len(rec.rejects) != 0 || len(rec.qDone) != 1 {
		t.Fatalf("expected turn-in to succeed when delivery frees 1 slot, rejects=%+v done=%+v", rec.rejects, rec.qDone)
	}
	inv, _ = ecs.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	if inv.TotalQuantity("/materials/rat_tail") != 0 || inv.TotalQuantity("/currency/gold_coin") != 50 {
		t.Fatalf("expected 0 tails and 50 gold coins after exact-slot turn-in, tails=%d gold=%d",
			inv.TotalQuantity("/materials/rat_tail"), inv.TotalQuantity("/currency/gold_coin"))
	}
}

func TestDialogueQuestPersistenceFailuresPreserveStateAndDialogue(t *testing.T) {
	failErr := errors.New("simulated db error")

	// 1. Accept persistence failure.
	g1, _, rec1, _, _, sessID1, _, inn1 := setupDialogueQuestGame(t, func(mem *character.MemoryItemStore) character.QuestStore {
		return &failingProgressSaveQuestStore{
			QuestStore: character.NewMemoryQuestStore(mem),
			failSaves:  true,
			failErr:    failErr,
		}
	})
	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	sess1, _ := g1.sessions.getBySession(sessID1)
	g1.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID1, CorrelationID: "t1", TargetID: innkeeperID})
	dlg1 := rec1.dlgStates[0].DialogueSessionID
	g1.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID1, CorrelationID: "ask1", DialogueSessionID: dlg1,
		NPCID: innkeeperID, NodeID: "greeting", ResponseID: "ask_cellar",
	})
	rec1.reset()
	g1.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID1, CorrelationID: "acc-fail", DialogueSessionID: dlg1,
		NPCID: innkeeperID, NodeID: "cellar_rats", ResponseID: "accept_cellar_rats",
	})
	if len(rec1.rejects) != 1 || len(rec1.qUpdated) != 0 || len(rec1.dlgStates) != 0 || len(rec1.dlgEnded) != 0 || sess1.activeDialogue == nil || sess1.activeDialogue.CurrentNodeID != "cellar_rats" {
		t.Fatalf("expected failed accept to reject without advancing dialogue or mutating quest, rejects=%+v qUpdated=%+v dlgStates=%+v active=%+v",
			rec1.rejects, rec1.qUpdated, rec1.dlgStates, sess1.activeDialogue)
	}
	if g1.sys.quest.IsActive(inn1, sess1.player, "inn_cellar_rats") {
		t.Fatal("expected quest not active after failed SaveCharacterQuest")
	}

	// 2. Turn-in persistence failure.
	g2, _, rec2, _, _, sessID2, _, inn2 := setupDialogueQuestGame(t, func(mem *character.MemoryItemStore) character.QuestStore {
		return &failingTurnInQuestStore{
			QuestStore: character.NewMemoryQuestStore(mem),
			failErr:    failErr,
		}
	})
	sess2, _ := g2.sessions.getBySession(sessID2)
	g2.router.handleQuestAccept(gameevents.QuestAcceptRequested{SessionID: sessID2, CorrelationID: "acc", QuestID: "inn_cellar_rats"})
	for range 5 {
		emitKill(g2, inn2, sess2.player.EntityID, "/creatures/wildlife/rat")
	}
	addCarriedStack(t, inn2, sess2.player, "/materials/rat_tail", 10)
	g2.router.notifyInventoryChanged(inn2, sess2)

	rec2.reset()
	g2.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID2, CorrelationID: "t2", TargetID: innkeeperID})
	dlg2 := rec2.dlgStates[0].DialogueSessionID
	rec2.reset()
	g2.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID: sessID2, CorrelationID: "ti-fail", DialogueSessionID: dlg2,
		NPCID: innkeeperID, NodeID: "cellar_turn_in", ResponseID: "turn_in_cellar_rats",
	})
	if len(rec2.rejects) != 1 || len(rec2.qDone) != 0 || len(rec2.dlgStates) != 0 || len(rec2.dlgEnded) != 0 || sess2.activeDialogue == nil || sess2.activeDialogue.CurrentNodeID != "cellar_turn_in" {
		t.Fatalf("expected failed turn-in to reject without advancing dialogue, rejects=%+v done=%+v dlgStates=%+v active=%+v",
			rec2.rejects, rec2.qDone, rec2.dlgStates, sess2.activeDialogue)
	}
	inv2, _ := ecs.Get[stage.InventoryComponent](inn2.ECS, sess2.player.EntityID)
	if inv2.TotalQuantity("/materials/rat_tail") != 10 || inv2.TotalQuantity("/currency/gold_coin") != 0 {
		t.Fatalf("expected unchanged inventory after failed turn-in persistence, tails=%d gold=%d",
			inv2.TotalQuantity("/materials/rat_tail"), inv2.TotalQuantity("/currency/gold_coin"))
	}
	if !g2.sys.quest.IsActive(inn2, sess2.player, "inn_cellar_rats") {
		t.Fatal("expected quest to remain active after failed CompleteQuestTurnIn")
	}
}

func TestDialogueQuestSQLiteReconnect(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "dlg_quest.db")
	db, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}

	accID := uuid.New()
	if err := db.Accounts().Create(ctx, auth.Account{
		ID:           auth.AccountID(accID),
		Username:     "dlg_quest_user",
		PasswordHash: "$2a$04$dummyhash0000000000000000000000000000000000000000000",
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Accounts().Create: %v", err)
	}
	ch, err := character.NewCharacter(
		character.AccountID(accID),
		"CellarHero",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter: %v", err)
	}
	if err := db.Characters().Create(ctx, ch); err != nil {
		t.Fatalf("Characters().Create: %v", err)
	}

	start := func(openDB *storage.DB) (*Game, *events.Bus, *dialogueQuestRecorder, uuid.UUID, *stage.Stage) {
		bus := events.NewBus()
		g := New(Options{
			TickRateHz:       20,
			DataDir:          "../../../data",
			DefaultStage:     "inn",
			ItemStore:        openDB.CharacterItems(),
			CharacterRepo:    openDB.Characters(),
			ProgressionStore: openDB.CharacterProgression(),
			QuestStore:       openDB.CharacterQuests(),
		}, bus)
		if err := g.Start(ctx); err != nil {
			t.Fatalf("Game.Start: %v", err)
		}
		rec := attachDQRecorder(bus)
		sid := uuid.New()
		g.handleConnect(netevents.SessionConnected{SessionID: sid, Character: ch})
		inn := g.stages[g.defaultStageID]
		g.router.handleStageLoaded(gameevents.StageLoadedRequested{SessionID: sid, CorrelationID: "load", StageID: uuid.UUID(inn.ID)})
		movePlayerImmediate(inn, g, sid, spatial.Vec3{X: 0.9, Z: -4.8})
		rec.reset()
		return g, bus, rec, sid, inn
	}

	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")

	// Session 1: accept through dialogue, kill 5 rats, gather 10 tails, persist inventory, disconnect.
	g1, bus1, rec1, sid1, inn1 := start(db)
	g1.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sid1, CorrelationID: "t1", TargetID: innkeeperID})
	dlg1 := rec1.dlgStates[0].DialogueSessionID
	g1.router.handleDialogueChoose(gameevents.DialogueChooseRequested{SessionID: sid1, CorrelationID: "a1", DialogueSessionID: dlg1, NPCID: innkeeperID, NodeID: "greeting", ResponseID: "ask_cellar"})
	g1.router.handleDialogueChoose(gameevents.DialogueChooseRequested{SessionID: sid1, CorrelationID: "ac1", DialogueSessionID: dlg1, NPCID: innkeeperID, NodeID: "cellar_rats", ResponseID: "accept_cellar_rats"})
	sess1, _ := g1.sessions.getBySession(sid1)
	for range 5 {
		emitKill(g1, inn1, sess1.player.EntityID, "/creatures/wildlife/rat")
	}
	addCarriedStack(t, inn1, sess1.player, "/materials/rat_tail", 10)
	if err := g1.syncAndPersistPlayerState(inn1, sess1.player); err != nil {
		t.Fatalf("syncAndPersistPlayerState: %v", err)
	}
	g1.handleDisconnect(sid1)
	_ = db.Close()
	bus1.Close()

	// Session 2: reconnect -> Innkeeper enters cellar_turn_in -> turn in -> disconnect.
	db2, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("reopen db2: %v", err)
	}
	g2, bus2, rec2, sid2, _ := start(db2)
	g2.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sid2, CorrelationID: "t2", TargetID: innkeeperID})
	if len(rec2.dlgStates) != 1 || rec2.dlgStates[0].NodeID != "cellar_turn_in" {
		t.Fatalf("expected cellar_turn_in after reconnect, got %+v", rec2.dlgStates)
	}
	dlg2 := rec2.dlgStates[0].DialogueSessionID
	rec2.reset()
	g2.router.handleDialogueChoose(gameevents.DialogueChooseRequested{SessionID: sid2, CorrelationID: "ti2", DialogueSessionID: dlg2, NPCID: innkeeperID, NodeID: "cellar_turn_in", ResponseID: "turn_in_cellar_rats"})
	if len(rec2.qDone) != 1 || len(rec2.dlgStates) != 1 || rec2.dlgStates[0].NodeID != "cellar_quest_completed" {
		t.Fatalf("expected turn-in completion after reconnect, done=%+v dlg=%+v rejects=%+v", rec2.qDone, rec2.dlgStates, rec2.rejects)
	}
	g2.handleDisconnect(sid2)
	_ = db2.Close()
	bus2.Close()

	// Session 3: reconnect -> Innkeeper enters greeting_after_rats & 50 gold coins persisted.
	db3, err := storage.Open(ctx, storage.Options{Driver: storage.DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("reopen db3: %v", err)
	}
	defer db3.Close()
	g3, bus3, rec3, sid3, _ := start(db3)
	defer bus3.Close()

	g3.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sid3, CorrelationID: "t3", TargetID: innkeeperID})
	if len(rec3.dlgStates) != 1 || rec3.dlgStates[0].NodeID != "greeting_after_rats" {
		t.Fatalf("expected greeting_after_rats after reconnect, got %+v", rec3.dlgStates)
	}
	items3, err := db3.CharacterItems().LoadCharacterItems(ctx, ch.ID)
	if err != nil {
		t.Fatalf("LoadCharacterItems: %v", err)
	}
	if len(items3) != 1 || items3[0].DefinitionID != "/currency/gold_coin" || items3[0].Quantity != 50 {
		t.Fatalf("expected only 50 gold coins persisted after reconnect, got %+v", items3)
	}
}
