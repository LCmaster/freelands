package game

import (
	"context"
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/item"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

type dialogueRecorder struct {
	states  []gameevents.DialogueStateUpdated
	ended   []gameevents.DialogueEnded
	rejects []gameevents.ActionRejected
}

func (r *dialogueRecorder) reset() {
	r.states = nil
	r.ended = nil
	r.rejects = nil
}

func setupDialogueGame(t *testing.T, blades uint16) (*Game, *events.Bus, *dialogueRecorder, uuid.UUID, character.Character, *stage.Stage) {
	t.Helper()
	ctx := context.Background()
	bus := events.NewBus()
	t.Cleanup(bus.Close)

	charRepo := character.NewMemoryCharacterStore()
	g := New(Options{
		TickRateHz:       20,
		DataDir:          "../../../data",
		DefaultStage:     "town_square",
		ItemStore:        character.NewMemoryItemStore(),
		CharacterRepo:    charRepo,
		ProgressionStore: character.NewMemoryProgressionStore(),
	}, bus)
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Game.Start: %v", err)
	}

	rec := &dialogueRecorder{}
	events.On(bus, func(evt gameevents.DialogueStateUpdated) { rec.states = append(rec.states, evt) })
	events.On(bus, func(evt gameevents.DialogueEnded) { rec.ended = append(rec.ended, evt) })
	events.On(bus, func(evt gameevents.ActionRejected) { rec.rejects = append(rec.rejects, evt) })

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Speaker",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter: %v", err)
	}
	ch.Disciplines.Blades = blades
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
	return g, bus, rec, sessID, ch, s
}

func movePlayerImmediate(s *stage.Stage, g *Game, sessID uuid.UUID, pos spatial.Vec3) {
	sess, _ := g.sessions.getBySession(sessID)
	ecs.Set(s.ECS, sess.player.EntityID, spatial.NewTransform(pos))
}

func TestInformationalDialogueAndTerminalClose(t *testing.T) {
	g, _, rec, sessID, _, s := setupDialogueGame(t, 0)
	guardID := uuid.MustParse("11111111-0000-4000-8000-000000000004") // (26, 0, 18)
	movePlayerImmediate(s, g, sessID, spatial.Vec3{X: 25, Z: 18})

	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t1", TargetID: guardID})
	if len(rec.states) != 1 {
		t.Fatalf("expected 1 DialogueStateUpdated, got %d", len(rec.states))
	}
	st := rec.states[0]
	if !st.IsTerminal || len(st.Responses) != 0 || st.NPCName != "Town Guard" {
		t.Fatalf("unexpected informational dialogue state: %+v", st)
	}
	if len(rec.ended) != 1 || rec.ended[0].DialogueSessionID != st.DialogueSessionID || rec.ended[0].Reason != systems.DialogueEndCompleted {
		t.Fatalf("expected completed DialogueEnded for informational node, got %+v", rec.ended)
	}
	sess, _ := g.sessions.getBySession(sessID)
	if sess.activeDialogue != nil {
		t.Fatalf("expected no active dialogue retained after terminal node, got %+v", sess.activeDialogue)
	}

	// Follow-up choice against a completed session must be rejected.
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "c-after-end",
		DialogueSessionID: st.DialogueSessionID,
		NPCID:             guardID,
		NodeID:            st.NodeID,
		ResponseID:        "anything",
	})
	if len(rec.rejects) != 1 {
		t.Fatalf("expected rejection for choice after terminal dialogue, got %+v", rec.rejects)
	}
}

func TestBranchingDialogueConditionalFilteringAndStaleRejections(t *testing.T) {
	g, _, rec, sessID, _, s := setupDialogueGame(t, 0)
	informantID := uuid.MustParse("11111111-0000-4000-8000-000000000010") // (16, 0, 21)
	movePlayerImmediate(s, g, sessID, spatial.Vec3{X: 16, Z: 22})

	// Novice (Blades 0): veteran_blades must be filtered out.
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "talk", TargetID: informantID})
	if len(rec.states) != 1 {
		t.Fatalf("expected 1 dialogue state, got %d", len(rec.states))
	}
	st := rec.states[0]
	if st.IsTerminal || st.NodeID != "greeting" {
		t.Fatalf("unexpected entry state: %+v", st)
	}
	for _, r := range st.Responses {
		if r.ID == "veteran_blades" {
			t.Fatalf("expected veteran_blades filtered at Blades 0, got %+v", st.Responses)
		}
	}

	// Stale session_id rejected without altering active session.
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "stale-sess",
		DialogueSessionID: uuid.NewString(),
		NPCID:             informantID,
		NodeID:            "greeting",
		ResponseID:        "ask_cellar",
	})
	if len(rec.rejects) != 1 {
		t.Fatalf("expected rejection for stale session_id")
	}

	// Mismatched node_id rejected.
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "bad-node",
		DialogueSessionID: st.DialogueSessionID,
		NPCID:             informantID,
		NodeID:            "cellar_rumor",
		ResponseID:        "back_to_greeting",
	})
	if len(rec.rejects) != 1 {
		t.Fatalf("expected rejection for mismatched node_id")
	}

	// Unavailable conditional response rejected even if forged by client.
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "forged-cond",
		DialogueSessionID: st.DialogueSessionID,
		NPCID:             informantID,
		NodeID:            "greeting",
		ResponseID:        "veteran_blades",
	})
	if len(rec.rejects) != 1 {
		t.Fatalf("expected rejection for unmet conditional response")
	}

	// Valid branching: greeting -> cellar_rumor -> greeting -> wolf_rumor (terminal).
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "c1",
		DialogueSessionID: st.DialogueSessionID,
		NPCID:             informantID,
		NodeID:            "greeting",
		ResponseID:        "ask_cellar",
	})
	if len(rec.rejects) != 0 || len(rec.states) != 1 || rec.states[0].NodeID != "cellar_rumor" {
		t.Fatalf("expected transition to cellar_rumor, got rejects=%+v states=%+v", rec.rejects, rec.states)
	}

	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "c2",
		DialogueSessionID: st.DialogueSessionID,
		NPCID:             informantID,
		NodeID:            "cellar_rumor",
		ResponseID:        "back_to_greeting",
	})
	if len(rec.states) != 1 || rec.states[0].NodeID != "greeting" {
		t.Fatalf("expected return to greeting, got %+v", rec.states)
	}

	// Raise Blades to 5 and restart conversation -> veteran_blades now visible and selectable.
	sess, _ := g.sessions.getBySession(sessID)
	ecs.Set(s.ECS, sess.player.EntityID, stage.DisciplinesComponent{Disciplines: progression.Disciplines{Blades: 5}})
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "talk2", TargetID: informantID})
	if len(rec.ended) != 1 || rec.ended[0].Reason != systems.DialogueEndInterrupted {
		t.Fatalf("expected previous session interrupted on re-talk, got %+v", rec.ended)
	}
	st2 := rec.states[0]
	foundCond := false
	for _, r := range st2.Responses {
		if r.ID == "veteran_blades" {
			foundCond = true
		}
	}
	if !foundCond {
		t.Fatalf("expected veteran_blades available at Blades 5, got %+v", st2.Responses)
	}

	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "c-blades",
		DialogueSessionID: st2.DialogueSessionID,
		NPCID:             informantID,
		NodeID:            "greeting",
		ResponseID:        "veteran_blades",
	})
	if len(rec.states) != 1 || rec.states[0].NodeID != "blades_tip" {
		t.Fatalf("expected transition to blades_tip, got %+v", rec.states)
	}

	// Ending via ends_conversation: true emits DialogueEnded(completed) and clears session.
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "c-leave",
		DialogueSessionID: st2.DialogueSessionID,
		NPCID:             informantID,
		NodeID:            "blades_tip",
		ResponseID:        "leave_tip",
	})
	if len(rec.ended) != 1 || rec.ended[0].Reason != systems.DialogueEndCompleted || sess.activeDialogue != nil {
		t.Fatalf("expected completed end and nil session, got ended=%+v active=%+v", rec.ended, sess.activeDialogue)
	}
}

func TestDialogueDisconnectReconnectRangeAndInvalidation(t *testing.T) {
	// 1. Disconnect clears session immediately; grace-period reconnect cannot resume old session.
	g, _, rec, sessID, ch, s := setupDialogueGame(t, 0)
	informantID := uuid.MustParse("11111111-0000-4000-8000-000000000010")
	movePlayerImmediate(s, g, sessID, spatial.Vec3{X: 16, Z: 22})

	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t1", TargetID: informantID})
	oldDlgID := rec.states[0].DialogueSessionID
	sess, _ := g.sessions.getBySession(sessID)
	if sess.activeDialogue == nil {
		t.Fatal("expected active dialogue session")
	}

	rec.reset()
	g.handleDisconnect(sessID)
	if sess.activeDialogue != nil {
		t.Fatalf("expected active dialogue cleared immediately on disconnect, got %+v", sess.activeDialogue)
	}
	if len(rec.ended) != 0 {
		t.Fatalf("expected no DialogueEnded pushed to disconnected session, got %+v", rec.ended)
	}

	// Reconnect within grace period.
	sessID2 := uuid.New()
	g.handleConnect(netevents.SessionConnected{SessionID: sessID2, Character: ch})
	g.router.handleStageLoaded(gameevents.StageLoadedRequested{SessionID: sessID2, CorrelationID: "load2", StageID: uuid.UUID(s.ID)})
	sess2, _ := g.sessions.getBySession(sessID2)
	if sess2.activeDialogue != nil {
		t.Fatalf("expected reconnected session to have no inherited dialogue, got %+v", sess2.activeDialogue)
	}
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID2,
		CorrelationID:     "resume-old",
		DialogueSessionID: oldDlgID,
		NPCID:             informantID,
		NodeID:            "greeting",
		ResponseID:        "ask_wolves",
	})
	if len(rec.rejects) != 1 {
		t.Fatalf("expected reconnected client rejected when submitting old session_id")
	}

	// 2. Range exit automatically ends session and emits out_of_range on tick.
	movePlayerImmediate(s, g, sessID2, spatial.Vec3{X: 16, Z: 22})
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID2, CorrelationID: "t-range", TargetID: informantID})
	rec.reset()
	movePlayerImmediate(s, g, sessID2, spatial.Vec3{X: 30, Z: 30})
	g.step(0.05)
	if len(rec.ended) != 1 || rec.ended[0].Reason != systems.DialogueEndOutOfRange || sess2.activeDialogue != nil {
		t.Fatalf("expected out_of_range termination, got ended=%+v active=%+v", rec.ended, sess2.activeDialogue)
	}

	// 3. Explicit dialogue.close emits closed.
	movePlayerImmediate(s, g, sessID2, spatial.Vec3{X: 16, Z: 22})
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID2, CorrelationID: "t-close", TargetID: informantID})
	dlgIDClose := rec.states[0].DialogueSessionID
	rec.reset()
	g.router.handleDialogueClose(gameevents.DialogueCloseRequested{SessionID: sessID2, CorrelationID: "close-1", DialogueSessionID: dlgIDClose})
	if len(rec.ended) != 1 || rec.ended[0].Reason != systems.DialogueEndClosed || sess2.activeDialogue != nil {
		t.Fatalf("expected closed termination, got ended=%+v active=%+v", rec.ended, sess2.activeDialogue)
	}

	// 4. Interaction replacement: talking to another NPC interrupts the first dialogue.
	guardID := uuid.MustParse("11111111-0000-4000-8000-000000000004") // (26, 0, 18)
	movePlayerImmediate(s, g, sessID2, spatial.Vec3{X: 16, Z: 22})
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID2, CorrelationID: "t-swap-1", TargetID: informantID})
	firstID := rec.states[0].DialogueSessionID
	movePlayerImmediate(s, g, sessID2, spatial.Vec3{X: 25, Z: 18})
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID2, CorrelationID: "t-swap-2", TargetID: guardID})
	if len(rec.ended) != 2 || rec.ended[0].DialogueSessionID != firstID || rec.ended[0].Reason != systems.DialogueEndInterrupted {
		t.Fatalf("expected first dialogue interrupted by second NPC talk, got %+v", rec.ended)
	}

	// 5. NPC invalidation: removing NPC terminates active session cleanly.
	movePlayerImmediate(s, g, sessID2, spatial.Vec3{X: 16, Z: 22})
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID2, CorrelationID: "t-rm", TargetID: informantID})
	rec.reset()
	s.RemoveEntity(informantID)
	g.step(0.05)
	if len(rec.ended) != 1 || rec.ended[0].Reason != systems.DialogueEndInvalidTarget || sess2.activeDialogue != nil {
		t.Fatalf("expected invalid_target termination after NPC removal, got ended=%+v active=%+v", rec.ended, sess2.activeDialogue)
	}
}

func TestMerchantOpenInterruptsActiveDialogue(t *testing.T) {
	g, _, rec, sessID, _, s := setupDialogueGame(t, 0)
	informantID := uuid.MustParse("11111111-0000-4000-8000-000000000010")
	movePlayerImmediate(s, g, sessID, spatial.Vec3{X: 16, Z: 22})

	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "t1", TargetID: informantID})
	dlgID := rec.states[0].DialogueSessionID
	sess, _ := g.sessions.getBySession(sessID)

	rec.reset()
	g.router.handleMerchantOpen(gameevents.MerchantOpenRequested{
		SessionID:     sessID,
		CorrelationID: "m1",
		TargetID:      uuid.MustParse("55555555-0000-4000-8000-000000000002"),
	})
	if sess.activeDialogue != nil {
		t.Fatalf("expected active dialogue cleared when merchant interaction begins, got %+v", sess.activeDialogue)
	}
	if len(rec.ended) != 1 || rec.ended[0].DialogueSessionID != dlgID || rec.ended[0].Reason != systems.DialogueEndInterrupted {
		t.Fatalf("expected DialogueEnded(interrupted) on merchant open, got %+v", rec.ended)
	}
}

func TestDialogueFirstBrowseWaresForInnkeeperAndShopkeeper(t *testing.T) {
	g, bus, rec, sessID, _, town := setupDialogueGame(t, 0)
	var merchantOpened []gameevents.MerchantResolved
	events.On(bus, func(evt gameevents.MerchantResolved) { merchantOpened = append(merchantOpened, evt) })

	innID := stage.StageID(uuid.MustParse("22222222-2222-4222-8222-222222222222"))
	outfitterID := stage.StageID(uuid.MustParse("55555555-5555-4555-8555-555555555555"))
	inn := g.stages[innID]
	outfitter := g.stages[outfitterID]
	if inn == nil || outfitter == nil {
		t.Fatalf("expected inn and outfitter stages loaded, got inn=%v outfitter=%v", inn, outfitter)
	}

	innkeeperID := uuid.MustParse("22222222-0000-4000-8000-000000000002")
	shopkeeperID := uuid.MustParse("55555555-0000-4000-8000-000000000002")
	informantID := uuid.MustParse("11111111-0000-4000-8000-000000000010")

	// Both merchants expose single-action npc.talk in snapshots.
	innkeeperView := buildEntityView(inn, innkeeperID)
	if innkeeperView.Interactable == nil || innkeeperView.Interactable.Action != gameevents.InteractionNPCTalk {
		t.Fatalf("expected innkeeper action npc.talk, got %+v", innkeeperView.Interactable)
	}
	shopkeeperView := buildEntityView(outfitter, shopkeeperID)
	if shopkeeperView.Interactable == nil || shopkeeperView.Interactable.Action != gameevents.InteractionNPCTalk {
		t.Fatalf("expected shop keeper action npc.talk, got %+v", shopkeeperView.Interactable)
	}

	sess, _ := g.sessions.getBySession(sessID)
	p := sess.player

	// Non-merchant npc.talk NPC must reject merchant.open.
	movePlayerImmediate(town, g, sessID, spatial.Vec3{X: 16, Z: 22})
	rec.reset()
	g.router.handleMerchantOpen(gameevents.MerchantOpenRequested{
		SessionID:     sessID,
		CorrelationID: "informant-shop",
		TargetID:      informantID,
	})
	if len(merchantOpened) != 0 || len(rec.rejects) != 1 {
		t.Fatalf("expected merchant.open on non-merchant informant rejected, got opened=%+v rejects=%+v", merchantOpened, rec.rejects)
	}

	// Move player into The Inn.
	town.RemovePlayer(p.ID)
	sess.stageID = inn.ID
	inn.AddPlayer(p, stage.DefaultSpawnPoint)

	// Out-of-range merchant.open on Innkeeper rejects with RejectionOutOfRange.
	movePlayerImmediate(inn, g, sessID, spatial.Vec3{X: 10, Z: 18})
	rec.reset()
	g.router.handleMerchantOpen(gameevents.MerchantOpenRequested{
		SessionID:     sessID,
		CorrelationID: "inn-oor",
		TargetID:      innkeeperID,
	})
	if len(rec.rejects) != 1 || rec.rejects[0].Code != gameevents.RejectionOutOfRange {
		t.Fatalf("expected RejectionOutOfRange on out-of-range innkeeper shop open, got %+v", rec.rejects)
	}

	// 1. Innkeeper dialogue -> cellar_rats -> browse_wares opens shop (3 offers) & closes dialogue cleanly.
	movePlayerImmediate(inn, g, sessID, spatial.Vec3{X: 10, Z: 6.5})
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "inn-talk", TargetID: innkeeperID})
	if len(rec.states) != 1 || rec.states[0].NodeID != "greeting" || rec.states[0].NPCName != "Innkeeper" {
		t.Fatalf("expected innkeeper greeting state, got %+v", rec.states)
	}
	dlgID := rec.states[0].DialogueSessionID
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "inn-cellar",
		DialogueSessionID: dlgID,
		NPCID:             innkeeperID,
		NodeID:            "greeting",
		ResponseID:        "ask_cellar",
	})
	if len(rec.states) != 2 || rec.states[1].NodeID != "cellar_rats" {
		t.Fatalf("expected innkeeper to advance to cellar_rats, got %+v", rec.states)
	}
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "inn-browse",
		DialogueSessionID: dlgID,
		NPCID:             innkeeperID,
		NodeID:            "cellar_rats",
		ResponseID:        "browse_wares",
	})
	if sess.activeDialogue != nil {
		t.Fatalf("expected active dialogue cleared after browse_wares, got %+v", sess.activeDialogue)
	}
	if len(rec.ended) != 1 || rec.ended[0].DialogueSessionID != dlgID || rec.ended[0].Reason != systems.DialogueEndCompleted {
		t.Fatalf("expected DialogueEnded(completed) after browse_wares, got %+v", rec.ended)
	}
	if len(merchantOpened) != 1 ||
		merchantOpened[0].Action != gameevents.MerchantActionOpen ||
		merchantOpened[0].TargetID != innkeeperID ||
		len(merchantOpened[0].Offers) != 3 {
		t.Fatalf("expected innkeeper MerchantActionOpen with 3 offers, got %+v", merchantOpened)
	}

	// Give player gold and verify stateless Merchant.Buy works against dialogue-first npc.talk merchant.
	goldDef, ok := inn.ItemCatalog.Get(item.GoldCoinDefinitionID)
	if !ok {
		t.Fatal("gold coin definition missing")
	}
	inv, _ := ecs.Get[stage.InventoryComponent](inn.ECS, p.EntityID)
	if _, _, err := inv.AddStack(goldDef, 20); err != nil {
		t.Fatalf("AddStack gold: %v", err)
	}
	p.Inventory = inv.Clone()
	merchantOpened = nil
	rec.reset()
	g.router.handleMerchantBuy(gameevents.MerchantBuyRequested{
		SessionID:     sessID,
		CorrelationID: "inn-buy",
		TargetID:      innkeeperID,
		ItemID:        "/consumables/hearty_bread",
		Quantity:      1,
	})
	if len(rec.rejects) != 0 || len(merchantOpened) != 1 || merchantOpened[0].Action != gameevents.MerchantActionBuy {
		t.Fatalf("expected innkeeper buy to succeed, got rejects=%+v merchant=%+v", rec.rejects, merchantOpened)
	}

	// 2. Shop Keeper dialogue -> weapon_advice -> browse_wares opens shop (6 offers) & closes dialogue cleanly.
	inn.RemovePlayer(p.ID)
	sess.stageID = outfitter.ID
	outfitter.AddPlayer(p, stage.DefaultSpawnPoint)
	movePlayerImmediate(outfitter, g, sessID, spatial.Vec3{X: 10, Z: 6.5})
	rec.reset()
	merchantOpened = nil

	g.router.handleNPCTalk(gameevents.NPCTalkRequested{SessionID: sessID, CorrelationID: "shop-talk", TargetID: shopkeeperID})
	if len(rec.states) != 1 || rec.states[0].NodeID != "greeting" || rec.states[0].NPCName != "Shop Keeper" {
		t.Fatalf("expected shop keeper greeting state, got %+v", rec.states)
	}
	shopDlgID := rec.states[0].DialogueSessionID
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "shop-weapons",
		DialogueSessionID: shopDlgID,
		NPCID:             shopkeeperID,
		NodeID:            "greeting",
		ResponseID:        "ask_weapons",
	})
	if len(rec.states) != 2 || rec.states[1].NodeID != "weapon_advice" {
		t.Fatalf("expected shop keeper to advance to weapon_advice, got %+v", rec.states)
	}
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "shop-browse",
		DialogueSessionID: shopDlgID,
		NPCID:             shopkeeperID,
		NodeID:            "weapon_advice",
		ResponseID:        "browse_wares",
	})
	if sess.activeDialogue != nil {
		t.Fatalf("expected active dialogue cleared after shop browse_wares, got %+v", sess.activeDialogue)
	}
	if len(rec.ended) != 1 || rec.ended[0].DialogueSessionID != shopDlgID || rec.ended[0].Reason != systems.DialogueEndCompleted {
		t.Fatalf("expected DialogueEnded(completed) after shop browse_wares, got %+v", rec.ended)
	}
	if len(merchantOpened) != 1 ||
		merchantOpened[0].Action != gameevents.MerchantActionOpen ||
		merchantOpened[0].TargetID != shopkeeperID ||
		len(merchantOpened[0].Offers) != 6 {
		t.Fatalf("expected shop keeper MerchantActionOpen with 6 offers, got %+v", merchantOpened)
	}
}

func TestFailedNPCTalkPreservesActiveDialogue(t *testing.T) {
	g, _, rec, sessID, _, s := setupDialogueGame(t, 0)
	informantID := uuid.MustParse("11111111-0000-4000-8000-000000000010")
	guardID := uuid.MustParse("11111111-0000-4000-8000-000000000004")

	movePlayerImmediate(s, g, sessID, spatial.Vec3{X: 16, Z: 22})
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{
		SessionID:     sessID,
		CorrelationID: "talk-informant",
		TargetID:      informantID,
	})
	if len(rec.states) != 1 {
		t.Fatalf("expected initial dialogue state, got %+v", rec.states)
	}
	dlgID := rec.states[0].DialogueSessionID
	sess, _ := g.sessions.getBySession(sessID)

	// Talking to an out-of-range NPC must reject without ending the active dialogue.
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{
		SessionID:     sessID,
		CorrelationID: "talk-guard-oor",
		TargetID:      guardID,
	})
	if len(rec.rejects) != 1 || rec.rejects[0].Code != gameevents.RejectionOutOfRange {
		t.Fatalf("expected RejectionOutOfRange, got %+v", rec.rejects)
	}
	if len(rec.ended) != 0 || sess.activeDialogue == nil || sess.activeDialogue.SessionID != dlgID {
		t.Fatalf("expected active dialogue preserved after out-of-range talk, got ended=%+v active=%+v", rec.ended, sess.activeDialogue)
	}

	// Talking to an unknown entity must reject without ending the active dialogue.
	rec.reset()
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{
		SessionID:     sessID,
		CorrelationID: "talk-missing",
		TargetID:      uuid.New(),
	})
	if len(rec.rejects) != 1 {
		t.Fatalf("expected rejection for unknown entity, got %+v", rec.rejects)
	}
	if len(rec.ended) != 0 || sess.activeDialogue == nil || sess.activeDialogue.SessionID != dlgID {
		t.Fatalf("expected active dialogue preserved after invalid talk, got ended=%+v active=%+v", rec.ended, sess.activeDialogue)
	}

	// Original dialogue session remains usable.
	rec.reset()
	g.router.handleDialogueChoose(gameevents.DialogueChooseRequested{
		SessionID:         sessID,
		CorrelationID:     "choose-wolves",
		DialogueSessionID: dlgID,
		NPCID:             informantID,
		NodeID:            "greeting",
		ResponseID:        "ask_wolves",
	})
	if len(rec.rejects) != 0 || len(rec.states) != 1 || rec.states[0].NodeID != "wolf_rumor" {
		t.Fatalf("expected original dialogue to advance to wolf_rumor, got rejects=%+v states=%+v", rec.rejects, rec.states)
	}
}
