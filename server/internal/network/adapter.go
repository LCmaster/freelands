package network

import (
	"errors"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type gameAdapter struct {
	hub    *hub
	bus    *events.Bus
	logger *logger.Logger
}

func newGameAdapter(h *hub, bus *events.Bus, log *logger.Logger) *gameAdapter {
	if log == nil {
		log = logger.Nop()
	}
	return &gameAdapter{
		hub:    h,
		bus:    bus,
		logger: log,
	}
}

func (a *gameAdapter) sendEvent(sessionID netevents.SessionID, action protocol.Action, payload any, reliable bool) {
	msg, err := protocol.NewEvent(action, payload)
	if err != nil {
		a.logger.Error("Failed to encode outbound event", logger.String("action", action.String()), logger.Err(err))
		return
	}
	if reliable {
		a.hub.Send(sessionID, msg)
	} else {
		a.hub.SendSnapshot(sessionID, msg)
	}
}

func (a *gameAdapter) broadcastEvent(recipients []netevents.SessionID, action protocol.Action, payload any, reliable bool) {
	if len(recipients) == 0 {
		return
	}
	msg, err := protocol.NewEvent(action, payload)
	if err != nil {
		a.logger.Error("Failed to encode broadcast event", logger.String("action", action.String()), logger.Err(err))
		return
	}
	for _, sid := range recipients {
		if reliable {
			a.hub.Send(sid, msg)
		} else {
			a.hub.SendSnapshot(sid, msg)
		}
	}
}

func (a *gameAdapter) sendResponse(sessionID netevents.SessionID, reqID string, action protocol.Action, payload any) {
	msg, err := protocol.NewResponse(action, reqID, payload)
	if err != nil {
		a.logger.Error("Failed to encode response", logger.String("action", action.String()), logger.Err(err))
		return
	}
	a.hub.Send(sessionID, msg)
}

func (a *gameAdapter) parseUUIDField(sessionID netevents.SessionID, reqID, raw, field string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		a.hub.Send(sessionID, protocol.NewError(reqID, protocol.ErrInvalidPayload, field+" must be a valid UUID."))
		return uuid.Nil, false
	}
	return id, true
}

func (a *gameAdapter) subscribe() []func() {
	if a.bus == nil {
		return nil
	}
	var unsubs []func()
	unsubs = append(unsubs, a.subscribeStage()...)
	unsubs = append(unsubs, a.subscribeCombat()...)
	unsubs = append(unsubs, a.subscribeDialogue()...)
	unsubs = append(unsubs, a.subscribeInventory()...)
	unsubs = append(unsubs, a.subscribeMerchant()...)
	unsubs = append(unsubs, a.subscribeProgression()...)
	unsubs = append(unsubs, a.subscribeQuest()...)
	return unsubs
}

func (a *gameAdapter) handleInbound(sessionID netevents.SessionID, msg protocol.Message) {
	if msg.Type != protocol.MsgRequest {
		a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrInvalidMessage, "Expected a request message."))
		return
	}
	if a.handleStageInbound(sessionID, msg) ||
		a.handleDialogueInbound(sessionID, msg) ||
		a.handleInventoryInbound(sessionID, msg) ||
		a.handleMerchantInbound(sessionID, msg) ||
		a.handleProgressionInbound(sessionID, msg) ||
		a.handleQuestInbound(sessionID, msg) {
		return
	}
	switch msg.Action {
	case protocol.ActionHandshake:
		a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrAlreadyHandshaked, "Handshake already completed."))
	default:
		a.hub.Send(sessionID, protocol.NewError(msg.RequestID, protocol.ErrUnknownAction, "Unknown action."))
	}
}

func (a *gameAdapter) sendDecodeError(sessionID netevents.SessionID, requestID string, err error) {
	var perr *protocol.ProtocolError
	if errors.As(err, &perr) {
		a.hub.Send(sessionID, perr.ToMessage(requestID))
		return
	}
	a.hub.Send(sessionID, protocol.NewError(requestID, protocol.ErrInvalidPayload, "Invalid request payload."))
}

func mapRejectionCode(code gameevents.RejectionCode) protocol.ErrorCode {
	switch code {
	case gameevents.RejectionInvalidStageState:
		return protocol.ErrInvalidStageState
	case gameevents.RejectionStageNotFound:
		return protocol.ErrStageNotFound
	case gameevents.RejectionEntityNotFound:
		return protocol.ErrEntityNotFound
	case gameevents.RejectionCannotMove:
		return protocol.ErrCannotMove
	case gameevents.RejectionNotInteractable:
		return protocol.ErrNotInteractable
	case gameevents.RejectionOutOfRange:
		return protocol.ErrOutOfRange
	case gameevents.RejectionRateLimited:
		return protocol.ErrRateLimited
	case gameevents.RejectionServerBusy:
		return protocol.ErrServerBusy
	default:
		return protocol.ErrInternal
	}
}
