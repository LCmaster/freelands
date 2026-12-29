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

func TestContainerResolvedTranslation(t *testing.T) {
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

	target := uuid.New()
	cases := []struct {
		domain gameevents.ContainerAction
		wire   protocol.Action
		reqID  string
	}{
		{domain: gameevents.ContainerActionOpen, wire: protocol.ActionContainerOpen, reqID: "req-open"},
		{domain: gameevents.ContainerActionTake, wire: protocol.ActionContainerTake, reqID: "req-take"},
	}
	for _, tc := range cases {
		bus.Publish(gameevents.ContainerResolved{
			SessionID:     sid,
			CorrelationID: tc.reqID,
			Action:        tc.domain,
			TargetID:      target,
			Name:          "Wolf Loot Bag",
			Items: []gameevents.InventorySlotView{
				{
					Slot: 0,
					Item: gameevents.ItemSummaryView{
						DefinitionID: "/materials/wolf_pelt",
						Name:         "Wolf Pelt",
						Category:     "materials",
						Type:         "material",
						Slot:         "none",
						Weight:       500,
						MaxStack:     20,
						Value:        15,
						Quantity:     1,
					},
				},
			},
		})

		msg := <-c.reliable
		if msg.Type != protocol.MsgResponse || msg.Action != tc.wire || msg.RequestID != tc.reqID {
			t.Fatalf("unexpected container wire message for %v: %+v", tc.domain, msg)
		}
		payload, err := protocol.DecodePayload[protocol.ContainerResponsePayload](msg)
		if err != nil {
			t.Fatalf("DecodePayload[ContainerResponsePayload] failed: %v", err)
		}
		if payload.TargetID != target.String() || payload.Name != "Wolf Loot Bag" || len(payload.Items) != 1 || payload.Items[0].Item.DefinitionID != "/materials/wolf_pelt" {
			t.Fatalf("unexpected decoded ContainerResponsePayload: %+v", payload)
		}
	}
}

func TestInventoryUseResolvedTranslation(t *testing.T) {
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

	bus.Publish(gameevents.InventoryUseResolved{
		SessionID:       sid,
		CorrelationID:   "req-use-1",
		Slot:            2,
		ItemID:          "/consumables/hearty_bread",
		HealthRestored:  20,
		StaminaRestored: 25,
		CooldownMs:      3000,
	})

	msg := <-c.reliable
	if msg.Type != protocol.MsgResponse || msg.Action != protocol.ActionInventoryUse || msg.RequestID != "req-use-1" {
		t.Fatalf("unexpected inventory.use response frame: %+v", msg)
	}
	payload, err := protocol.DecodePayload[protocol.InventoryUseResponsePayload](msg)
	if err != nil {
		t.Fatalf("DecodePayload[InventoryUseResponsePayload] failed: %v", err)
	}
	if payload.Slot != 2 || payload.ItemID != "/consumables/hearty_bread" || payload.HealthRestored != 20 || payload.StaminaRestored != 25 || payload.CooldownMs != 3000 {
		t.Fatalf("unexpected InventoryUseResponsePayload: %+v", payload)
	}
}
