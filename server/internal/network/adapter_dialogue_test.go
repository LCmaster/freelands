package network

import (
	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
	"testing"
)

func TestDialogueAdapterTranslation(t *testing.T) {
	bus := events.NewBus()
	defer bus.Close()

	h := newHub()
	adapter := newGameAdapter(h, bus, logger.Nop())
	unsubs := adapter.subscribe()
	defer func() {
		for _, u := range unsubs {
			u()
		}
	}()

	sid := netevents.NewSessionID()
	c := &client{
		id:        sid,
		identity:  auth.Identity{AccountID: auth.AccountID(uuid.New()), Username: "Aldric"},
		logger:    logger.Nop(),
		reliable:  make(chan protocol.Message, 8),
		snapshots: make(chan protocol.Message, 1),
	}
	if !h.Add(c) {
		t.Fatal("hub.Add failed")
	}

	npcID := uuid.New()
	bus.Publish(gameevents.DialogueStateUpdated{
		SessionID:         sid,
		DialogueSessionID: "dlg-1",
		NPCID:             npcID,
		NPCName:           "Town Guard",
		NodeID:            "greeting",
		Text:              "Stay safe.",
		Responses:         nil,
		IsTerminal:        true,
	})
	stMsg := <-c.reliable
	if stMsg.Type != protocol.MsgEvent || stMsg.Action != protocol.ActionDialogueState {
		t.Fatalf("unexpected dialogue.state frame: %+v", stMsg)
	}
	stPayload, err := protocol.DecodePayload[protocol.DialogueStatePayload](stMsg)
	if err != nil || stPayload.Responses == nil || len(stPayload.Responses) != 0 || !stPayload.IsTerminal {
		t.Fatalf("expected non-nil empty responses and terminal flag, got %+v err=%v", stPayload, err)
	}

	bus.Publish(gameevents.DialogueEnded{
		SessionID:         sid,
		DialogueSessionID: "dlg-1",
		Reason:            "completed",
	})
	endMsg := <-c.reliable
	if endMsg.Type != protocol.MsgEvent || endMsg.Action != protocol.ActionDialogueEnded {
		t.Fatalf("unexpected dialogue.ended frame: %+v", endMsg)
	}

	var gotChoose gameevents.DialogueChooseRequested
	var gotClose gameevents.DialogueCloseRequested
	events.On(bus, func(e gameevents.DialogueChooseRequested) { gotChoose = e })
	events.On(bus, func(e gameevents.DialogueCloseRequested) { gotClose = e })

	chooseMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"dialogue.choose","request_id":"d1","payload":{"session_id":"dlg-1","npc_id":"` + npcID.String() + `","node_id":"greeting","response_id":"ask"}}`))
	adapter.handleInbound(sid, chooseMsg)
	if gotChoose.DialogueSessionID != "dlg-1" || gotChoose.NPCID != npcID || gotChoose.ResponseID != "ask" {
		t.Fatalf("unexpected decoded DialogueChooseRequested: %+v", gotChoose)
	}

	closeMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"dialogue.close","request_id":"d2","payload":{"session_id":"dlg-1"}}`))
	adapter.handleInbound(sid, closeMsg)
	if gotClose.DialogueSessionID != "dlg-1" {
		t.Fatalf("unexpected decoded DialogueCloseRequested: %+v", gotClose)
	}
}
