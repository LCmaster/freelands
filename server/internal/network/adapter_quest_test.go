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

func TestQuestAdapterTranslation(t *testing.T) {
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

	var gotAccept gameevents.QuestAcceptRequested
	var gotAbandon gameevents.QuestAbandonRequested
	var gotComplete gameevents.QuestCompleteRequested
	events.On(bus, func(e gameevents.QuestAcceptRequested) { gotAccept = e })
	events.On(bus, func(e gameevents.QuestAbandonRequested) { gotAbandon = e })
	events.On(bus, func(e gameevents.QuestCompleteRequested) { gotComplete = e })

	acceptMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"quest.accept","request_id":"q1","payload":{"quest_id":"forest_wolf_cull"}}`))
	adapter.handleInbound(sid, acceptMsg)
	abandonMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"quest.abandon","request_id":"q2","payload":{"quest_id":"forest_wolf_cull"}}`))
	adapter.handleInbound(sid, abandonMsg)
	completeMsg, _ := protocol.Decode([]byte(`{"type":"request","action":"quest.complete","request_id":"q3","payload":{"quest_id":"pelt_shipment"}}`))
	adapter.handleInbound(sid, completeMsg)

	if gotAccept.QuestID != "forest_wolf_cull" || gotAbandon.QuestID != "forest_wolf_cull" || gotComplete.QuestID != "pelt_shipment" {
		t.Fatalf("unexpected decoded quest requests: accept=%+v abandon=%+v complete=%+v", gotAccept, gotAbandon, gotComplete)
	}

	entry := gameevents.QuestEntryView{
		QuestID:     "forest_wolf_cull",
		Title:       "Timberline Wolf Cull",
		Description: "Slay two wolves.",
		Status:      "active",
		Objectives: []gameevents.QuestObjectiveView{
			{ID: "kill_wolves", Type: "kill", Description: "Slay wolves", Current: 1, Required: 2, Completed: false},
		},
		Rewards: []gameevents.QuestRewardView{
			{ItemDefID: "/currency/gold_coin", Name: "Gold Coin", Quantity: 25},
		},
	}
	bus.Publish(gameevents.QuestStateUpdated{SessionID: sid, Quests: []gameevents.QuestEntryView{entry}})
	bus.Publish(gameevents.QuestUpdated{SessionID: sid, Quest: entry})
	bus.Publish(gameevents.QuestCompleted{SessionID: sid, Quest: entry})
	bus.Publish(gameevents.QuestAbandoned{SessionID: sid, QuestID: entry.QuestID, Quest: entry})

	for _, want := range []protocol.Action{
		protocol.ActionQuestState,
		protocol.ActionQuestUpdated,
		protocol.ActionQuestCompleted,
		protocol.ActionQuestAbandoned,
	} {
		msg := <-c.reliable
		if msg.Type != protocol.MsgEvent || msg.Action != want {
			t.Fatalf("expected wire action %q, got %+v", want, msg)
		}
	}
}
