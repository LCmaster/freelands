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

func TestMerchantAndInventoryDropTranslation(t *testing.T) {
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

	merchantID := uuid.New()
	for _, tc := range []struct {
		action gameevents.MerchantAction
		wire   protocol.Action
		reqID  string
	}{
		{action: gameevents.MerchantActionOpen, wire: protocol.ActionMerchantOpen, reqID: "req-mopen"},
		{action: gameevents.MerchantActionBuy, wire: protocol.ActionMerchantBuy, reqID: "req-mbuy"},
	} {
		bus.Publish(gameevents.MerchantResolved{
			SessionID:     sid,
			CorrelationID: tc.reqID,
			Action:        tc.action,
			TargetID:      merchantID,
			Name:          "Shop Keeper",
			Offers: []gameevents.MerchantOfferView{
				{
					Item: gameevents.ItemSummaryView{
						DefinitionID: "/weapons/rusty_dagger",
						Name:         "Rusty Dagger",
						Category:     "weapons",
						Type:         "equipment",
						Slot:         "main_hand",
						Weight:       1000,
						MaxStack:     1,
						Value:        10,
						Quantity:     1,
					},
					Price: 10,
					Stock: -1,
				},
			},
		})
		msg := <-c.reliable
		if msg.Type != protocol.MsgResponse || msg.Action != tc.wire || msg.RequestID != tc.reqID {
			t.Fatalf("unexpected merchant response frame for %v: %+v", tc.action, msg)
		}
		payload, err := protocol.DecodePayload[protocol.MerchantResponsePayload](msg)
		if err != nil || payload.TargetID != merchantID.String() || len(payload.Offers) != 1 {
			t.Fatalf("unexpected MerchantResponsePayload: %+v err=%v", payload, err)
		}
	}

	bagID := uuid.New()
	bus.Publish(gameevents.InventoryDropResolved{
		SessionID:     sid,
		CorrelationID: "req-drop-1",
		Slot:          3,
		ItemID:        "/materials/rat_tail",
		Quantity:      2,
		BagID:         bagID,
	})
	dropMsg := <-c.reliable
	if dropMsg.Type != protocol.MsgResponse || dropMsg.Action != protocol.ActionInventoryDrop || dropMsg.RequestID != "req-drop-1" {
		t.Fatalf("unexpected inventory.drop response frame: %+v", dropMsg)
	}
	dropPayload, err := protocol.DecodePayload[protocol.InventoryDropResponsePayload](dropMsg)
	if err != nil || dropPayload.Slot != 3 || dropPayload.Quantity != 2 || dropPayload.BagID != bagID.String() {
		t.Fatalf("unexpected InventoryDropResponsePayload: %+v err=%v", dropPayload, err)
	}
}
