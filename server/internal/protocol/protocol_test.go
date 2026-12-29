package protocol_test

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/LCmaster/freelands/server/internal/protocol"
)

type validFixture struct {
	Name      string          `json:"name"`
	Direction string          `json:"direction"`
	Message   json.RawMessage `json:"message"`
}

type invalidFixture struct {
	Name         string             `json:"name"`
	Raw          string             `json:"raw"`
	ExpectedCode protocol.ErrorCode `json:"expected_code"`
}

func decodeFixturePayload(msg protocol.Message) error {
	switch msg.Action {
	case protocol.ActionHandshake:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.HandshakeRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.HandshakeResponsePayload](msg)
		return err
	case protocol.ActionStageLoad:
		_, err := protocol.DecodePayload[protocol.LoadStagePayload](msg)
		return err
	case protocol.ActionStageLoaded:
		_, err := protocol.DecodePayload[protocol.StageLoadedPayload](msg)
		return err
	case protocol.ActionSnapshot:
		_, err := protocol.DecodePayload[protocol.StageSnapshotPayload](msg)
		return err
	case protocol.ActionPlayerMove:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.MoveRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.MoveResponsePayload](msg)
		return err
	case protocol.ActionPlayerJoined:
		_, err := protocol.DecodePayload[protocol.PlayerJoinedPayload](msg)
		return err
	case protocol.ActionPlayerLeft:
		_, err := protocol.DecodePayload[protocol.PlayerLeftPayload](msg)
		return err
	case protocol.ActionPlayerRespawned:
		_, err := protocol.DecodePayload[protocol.PlayerRespawnedPayload](msg)
		return err
	case protocol.ActionPlayerResources:
		_, err := protocol.DecodePayload[protocol.PlayerResourcesPayload](msg)
		return err
	case protocol.ActionPlayerInventory:
		_, err := protocol.DecodePayload[protocol.PlayerInventoryPayload](msg)
		return err
	case protocol.ActionEntityDied:
		_, err := protocol.DecodePayload[protocol.EntityDiedPayload](msg)
		return err
	case protocol.ActionChatMessage:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.ChatSendPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.ChatEventPayload](msg)
		return err
	case protocol.ActionDoorOpen, protocol.ActionDoorClose, protocol.ActionNPCTalk, protocol.ActionTargetAttack, protocol.ActionItemPickup, protocol.ActionContemplationOpen:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.InteractResponsePayload](msg)
		return err
	case protocol.ActionDialogueChoose:
		_, err := protocol.DecodePayload[protocol.DialogueChooseRequestPayload](msg)
		return err
	case protocol.ActionDialogueClose:
		_, err := protocol.DecodePayload[protocol.DialogueCloseRequestPayload](msg)
		return err
	case protocol.ActionDialogueState:
		_, err := protocol.DecodePayload[protocol.DialogueStatePayload](msg)
		return err
	case protocol.ActionDialogueEnded:
		_, err := protocol.DecodePayload[protocol.DialogueEndedPayload](msg)
		return err
	case protocol.ActionInventoryEquip:
		_, err := protocol.DecodePayload[protocol.InventoryEquipPayload](msg)
		return err
	case protocol.ActionInventoryUnequip:
		_, err := protocol.DecodePayload[protocol.InventoryUnequipPayload](msg)
		return err
	case protocol.ActionInventoryUse:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.InventoryUsePayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.InventoryUseResponsePayload](msg)
		return err
	case protocol.ActionInventoryDrop:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.InventoryDropPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.InventoryDropResponsePayload](msg)
		return err
	case protocol.ActionContainerOpen:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.ContainerResponsePayload](msg)
		return err
	case protocol.ActionContainerTake:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.ContainerTakePayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.ContainerResponsePayload](msg)
		return err
	case protocol.ActionMerchantOpen:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.MerchantResponsePayload](msg)
		return err
	case protocol.ActionMerchantBuy:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.MerchantBuyPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.MerchantResponsePayload](msg)
		return err
	case protocol.ActionMerchantSell:
		_, err := protocol.DecodePayload[protocol.MerchantSellPayload](msg)
		return err
	case protocol.ActionPlayerProgression:
		_, err := protocol.DecodePayload[protocol.PlayerProgressionPayload](msg)
		return err
	case protocol.ActionTechniqueDiscover:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.TechniqueDiscoverRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.TechniqueDiscoverResponsePayload](msg)
		return err
	case protocol.ActionLoadoutUpdate:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.LoadoutUpdateRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.LoadoutUpdateResponsePayload](msg)
		return err
	case protocol.ActionTechniqueToggle:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.TechniqueToggleRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.TechniqueToggleResponsePayload](msg)
		return err
	case protocol.ActionTechniqueUse:
		if msg.Type == protocol.MsgRequest {
			_, err := protocol.DecodePayload[protocol.TechniqueUseRequestPayload](msg)
			return err
		}
		_, err := protocol.DecodePayload[protocol.TechniqueUseResponsePayload](msg)
		return err
	case protocol.ActionQuestAccept, protocol.ActionQuestAbandon, protocol.ActionQuestComplete:
		_, err := protocol.DecodePayload[protocol.QuestActionRequestPayload](msg)
		return err
	case protocol.ActionQuestState:
		_, err := protocol.DecodePayload[protocol.QuestStatePayload](msg)
		return err
	case protocol.ActionQuestUpdated:
		_, err := protocol.DecodePayload[protocol.QuestUpdatedPayload](msg)
		return err
	case protocol.ActionQuestCompleted:
		_, err := protocol.DecodePayload[protocol.QuestCompletedPayload](msg)
		return err
	case protocol.ActionQuestAbandoned:
		_, err := protocol.DecodePayload[protocol.QuestAbandonedPayload](msg)
		return err
	case protocol.ActionAttackStarted:
		_, err := protocol.DecodePayload[protocol.AttackStartedPayload](msg)
		return err
	case protocol.ActionAttackExecuted:
		_, err := protocol.DecodePayload[protocol.AttackExecutedPayload](msg)
		return err
	case protocol.ActionAttackStopped:
		_, err := protocol.DecodePayload[protocol.AttackStoppedPayload](msg)
		return err
	case protocol.ActionError:
		_, err := protocol.DecodePayload[protocol.ErrorPayload](msg)
		return err
	default:
		return &protocol.ProtocolError{Code: protocol.ErrUnknownAction, Message: "unknown action"}
	}
}

func isKnownAction(a protocol.Action) bool {
	switch a {
	case protocol.ActionHandshake, protocol.ActionStageLoad, protocol.ActionStageLoaded, protocol.ActionSnapshot,
		protocol.ActionPlayerMove, protocol.ActionPlayerJoined, protocol.ActionPlayerLeft, protocol.ActionPlayerRespawned,
		protocol.ActionPlayerResources, protocol.ActionPlayerInventory, protocol.ActionEntityDied, protocol.ActionChatMessage,
		protocol.ActionDoorOpen, protocol.ActionDoorClose, protocol.ActionNPCTalk, protocol.ActionDialogueChoose,
		protocol.ActionDialogueClose, protocol.ActionDialogueState, protocol.ActionDialogueEnded, protocol.ActionTargetAttack,
		protocol.ActionItemPickup, protocol.ActionInventoryEquip, protocol.ActionInventoryUnequip, protocol.ActionInventoryUse,
		protocol.ActionInventoryDrop, protocol.ActionContainerOpen, protocol.ActionContainerTake, protocol.ActionMerchantOpen,
		protocol.ActionMerchantBuy, protocol.ActionMerchantSell, protocol.ActionPlayerProgression, protocol.ActionContemplationOpen,
		protocol.ActionTechniqueDiscover, protocol.ActionLoadoutUpdate, protocol.ActionTechniqueToggle, protocol.ActionTechniqueUse,
		protocol.ActionQuestAccept, protocol.ActionQuestAbandon, protocol.ActionQuestComplete, protocol.ActionQuestState,
		protocol.ActionQuestUpdated, protocol.ActionQuestCompleted, protocol.ActionQuestAbandoned, protocol.ActionAttackStarted,
		protocol.ActionAttackExecuted, protocol.ActionAttackStopped, protocol.ActionError:
		return true
	default:
		return false
	}
}

func TestValidFixtures(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/protocol-fixtures/valid.json")
	if err != nil {
		t.Fatalf("read valid fixtures: %v", err)
	}
	var fixtures []validFixture
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatalf("unmarshal valid fixtures: %v", err)
	}
	if len(fixtures) == 0 {
		t.Fatal("expected non-empty valid.json fixtures")
	}

	for _, fx := range fixtures {
		t.Run(fx.Name, func(t *testing.T) {
			msg, err := protocol.Decode(fx.Message)
			if err != nil {
				t.Fatalf("Decode failed: %v", err)
			}
			if err := decodeFixturePayload(msg); err != nil {
				t.Fatalf("DecodePayload(%s/%s) failed: %v", msg.Type, msg.Action, err)
			}
			roundtrip, err := msg.Marshal()
			if err != nil {
				t.Fatalf("Marshal failed: %v", err)
			}
			if _, err := protocol.Decode(roundtrip); err != nil {
				t.Fatalf("roundtrip Decode failed: %v", err)
			}
		})
	}
}

func TestInvalidFixtures(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/protocol-fixtures/invalid.json")
	if err != nil {
		t.Fatalf("read invalid fixtures: %v", err)
	}
	var fixtures []invalidFixture
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatalf("unmarshal invalid fixtures: %v", err)
	}
	if len(fixtures) == 0 {
		t.Fatal("expected non-empty invalid.json fixtures")
	}

	for _, fx := range fixtures {
		t.Run(fx.Name, func(t *testing.T) {
			msg, err := protocol.Decode([]byte(fx.Raw))
			if err == nil {
				if !isKnownAction(msg.Action) {
					err = &protocol.ProtocolError{Code: protocol.ErrUnknownAction, Message: "unknown action"}
				} else {
					err = decodeFixturePayload(msg)
				}
			}
			if err == nil {
				t.Fatalf("expected error code %d, got nil", fx.ExpectedCode)
			}
			var perr *protocol.ProtocolError
			if !errors.As(err, &perr) {
				t.Fatalf("expected *ProtocolError, got %T (%v)", err, err)
			}
			if perr.Code != fx.ExpectedCode {
				t.Fatalf("expected code %d, got %d (%s)", fx.ExpectedCode, perr.Code, perr.Message)
			}
		})
	}
}

func TestEnvelopeAndPayloadEdgeCases(t *testing.T) {
	// Response / Event / Error constructors
	resp, err := protocol.NewResponse(protocol.ActionPlayerMove, "r1", protocol.MoveResponsePayload{Success: true})
	if err != nil || resp.Type != protocol.MsgResponse || resp.RequestID != "r1" {
		t.Fatalf("unexpected response message: %+v err=%v", resp, err)
	}
	evt, err := protocol.NewEvent(protocol.ActionDialogueEnded, protocol.DialogueEndedPayload{SessionID: "s", Reason: "closed"})
	if err != nil || evt.Type != protocol.MsgEvent || evt.RequestID != "" {
		t.Fatalf("unexpected event message: %+v err=%v", evt, err)
	}
	errEvt := protocol.NewError("", protocol.ErrInternal, "boom")
	if errEvt.Type != protocol.MsgEvent || errEvt.Action != protocol.ActionError {
		t.Fatalf("expected event error when requestID empty, got %+v", errEvt)
	}
	errResp := protocol.NewError("r2", protocol.ErrInvalidPayload, "bad")
	if errResp.Type != protocol.MsgResponse || errResp.RequestID != "r2" {
		t.Fatalf("expected response error when requestID set, got %+v", errResp)
	}

	// Non-object / null payloads rejected
	for _, bad := range []string{"", "null", "[]", `"str"`} {
		msg := protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionStageLoaded, Payload: json.RawMessage(bad)}
		if _, err := protocol.DecodePayload[protocol.StageLoadedPayload](msg); err == nil {
			t.Errorf("expected payload %q to be rejected", bad)
		}
	}

	// Payload Validate() edge cases
	p := func(s string) json.RawMessage { return json.RawMessage(s) }
	cases := []struct {
		name string
		msg  protocol.Message
	}{
		{"handshake bad uuid", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionHandshake, Payload: p(`{"protocol_version":"1.0","client_version":"0.1.0","token":"t","character_id":"not-a-uuid"}`)}},
		{"handshake nil uuid", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionHandshake, Payload: p(`{"protocol_version":"1.0","client_version":"0.1.0","token":"t","character_id":"00000000-0000-0000-0000-000000000000"}`)}},
		{"chat too long", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionChatMessage, Payload: p(`{"text":"` + strings.Repeat("a", protocol.MaxChatTextLength+1) + `"}`)}},
		{"loadout > 5", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionLoadoutUpdate, Payload: p(`{"technique_ids":["a","b","c","d","e","f"]}`)}},
		{"loadout duplicate", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionLoadoutUpdate, Payload: p(`{"technique_ids":["a","a"]}`)}},
		{"loadout empty entry", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionLoadoutUpdate, Payload: p(`{"technique_ids":["  "]}`)}},
		{"merchant buy zero qty", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionMerchantBuy, Payload: p(`{"target_id":"id","item_id":"item","quantity":0}`)}},
		{"merchant sell negative slot", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionMerchantSell, Payload: p(`{"target_id":"id","slot":-1,"quantity":1}`)}},
		{"inventory drop zero qty", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionInventoryDrop, Payload: p(`{"slot":0,"quantity":0}`)}},
		{"container take negative slot", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionContainerTake, Payload: p(`{"target_id":"t","slot":-1}`)}},
		{"technique toggle missing active", protocol.Message{Type: protocol.MsgRequest, Action: protocol.ActionTechniqueToggle, Payload: p(`{"technique_id":"t1"}`)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := decodeFixturePayload(tc.msg); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}

	// MoveRequestPayload NaN / Inf check
	nan := math.NaN()
	inf := math.Inf(1)
	x := 1.0
	if err := (&protocol.MoveRequestPayload{X: &x, Z: &nan}).Validate(); err == nil {
		t.Fatal("expected NaN Z to fail validation")
	}
	if err := (&protocol.MoveRequestPayload{X: &x, Z: &inf}).Validate(); err == nil {
		t.Fatal("expected Inf Z to fail validation")
	}
}
