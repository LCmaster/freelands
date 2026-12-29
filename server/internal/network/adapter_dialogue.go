package network

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

func (a *gameAdapter) subscribeDialogue() []func() {
	return []func(){
		events.On(a.bus, func(evt gameevents.DialogueStateUpdated) {
			responses := make([]protocol.DialogueResponseOptionSnapshot, len(evt.Responses))
			for i, r := range evt.Responses {
				responses[i] = protocol.DialogueResponseOptionSnapshot{
					ID:   r.ID,
					Text: r.Text,
				}
			}
			a.sendEvent(evt.SessionID, protocol.ActionDialogueState, protocol.DialogueStatePayload{
				SessionID:  evt.DialogueSessionID,
				NPCID:      evt.NPCID.String(),
				NPCName:    evt.NPCName,
				NodeID:     evt.NodeID,
				Text:       evt.Text,
				Responses:  responses,
				IsTerminal: evt.IsTerminal,
			}, true)
		}),
		events.On(a.bus, func(evt gameevents.DialogueEnded) {
			a.sendEvent(evt.SessionID, protocol.ActionDialogueEnded, protocol.DialogueEndedPayload{
				SessionID: evt.DialogueSessionID,
				Reason:    evt.Reason,
			}, true)
		}),
	}
}

func (a *gameAdapter) handleDialogueInbound(sessionID netevents.SessionID, msg protocol.Message) bool {
	switch msg.Action {
	case protocol.ActionDialogueChoose:
		req, err := protocol.DecodePayload[protocol.DialogueChooseRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		npcID, ok := a.parseUUIDField(sessionID, msg.RequestID, req.NPCID, "npc_id")
		if !ok {
			return true
		}
		a.bus.Publish(gameevents.DialogueChooseRequested{
			SessionID:         sessionID,
			CorrelationID:     msg.RequestID,
			DialogueSessionID: req.SessionID,
			NPCID:             npcID,
			NodeID:            req.NodeID,
			ResponseID:        req.ResponseID,
		})

	case protocol.ActionDialogueClose:
		req, err := protocol.DecodePayload[protocol.DialogueCloseRequestPayload](msg)
		if err != nil {
			a.sendDecodeError(sessionID, msg.RequestID, err)
			return true
		}
		a.bus.Publish(gameevents.DialogueCloseRequested{
			SessionID:         sessionID,
			CorrelationID:     msg.RequestID,
			DialogueSessionID: req.SessionID,
		})
	default:
		return false
	}
	return true
}
