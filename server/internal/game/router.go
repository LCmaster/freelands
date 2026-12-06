package game

import (
	"errors"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/network"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	"github.com/google/uuid"
)

type router struct {
	transport Transport
	sessions  *sessionRegistry
	stages    map[stage.StageID]*stage.Stage
	tick      *uint64
	movement  *systems.Movement
	door      *systems.Door
	dialogue  *systems.Dialogue
	logger    *logger.Logger
}

func (r *router) handle(clientID network.ClientID, msg protocol.Message) {
	sess, ok := r.sessions.getByClient(clientID)
	if !ok {
		return
	}

	if msg.Type != protocol.MsgRequest {
		r.send(clientID, protocol.NewError(msg.RequestID, protocol.ErrInvalidMessage, "Expected a request message."))
		return
	}

	switch msg.Action {
	case protocol.ActionHandshake:
		r.send(clientID, protocol.NewError(msg.RequestID, protocol.ErrAlreadyHandshaked, "Handshake already completed."))

	case protocol.ActionStageLoaded:
		r.handleStageLoaded(sess, msg)

	case protocol.ActionChatMessage:
		r.handleChat(sess, msg)

	case protocol.ActionPlayerMove:
		r.handleMove(sess, msg)

	case protocol.ActionDoorOpen:
		r.handleDoorOpen(sess, msg)

	case protocol.ActionDoorClose:
		r.handleDoorClose(sess, msg)

	case protocol.ActionNPCTalk:
		r.handleNPCTalk(sess, msg)

	default:
		r.send(clientID, protocol.NewError(msg.RequestID, protocol.ErrUnknownAction, "Unsupported action."))
	}
}

func (r *router) handleStageLoaded(sess *playerSession, msg protocol.Message) {
	req, err := protocol.DecodePayload[protocol.StageLoadedPayload](msg)
	if err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}
	parsedID, err := uuid.Parse(req.StageID)
	if err != nil {
		r.send(sess.clientID, protocol.NewError(msg.RequestID, protocol.ErrInvalidPayload, "stage_id must be a valid UUID."))
		return
	}

	targetStageID := stage.StageID(parsedID)
	if sess.state != sessionStateStageLoading || sess.pendingStageID != targetStageID {
		r.send(sess.clientID, protocol.NewError(msg.RequestID, protocol.ErrInvalidStageState, "Stage is not pending load."))
		return
	}

	s, ok := r.stages[targetStageID]
	if !ok {
		r.send(sess.clientID, protocol.NewError(msg.RequestID, protocol.ErrStageNotFound, "Target stage does not exist."))
		return
	}

	avatarID := s.AddPlayer(sess.player, sess.pendingSpawn)
	sess.stageID = s.ID
	sess.pendingStageID = stage.StageID{}
	sess.pendingSpawn = ""
	sess.state = sessionStateStageLoaded

	snapMsg, err := protocol.NewEvent(protocol.ActionSnapshot, buildStageSnapshot(s, *r.tick))
	if err != nil {
		r.logger.Error("Failed to encode initial stage snapshot", logger.String("stage", s.Name), logger.Err(err))
	} else {
		r.send(sess.clientID, snapMsg)
	}

	joinedMsg, err := protocol.NewEvent(protocol.ActionPlayerJoined, protocol.PlayerJoinedPayload{
		StageID:    s.ID.String(),
		PlayerID:   sess.player.ID.String(),
		PlayerName: sess.player.Name,
		Entity:     buildEntitySnapshot(s, avatarID),
	})
	if err != nil {
		r.logger.Error("Failed to encode player.joined event", logger.String("stage", s.Name), logger.Err(err))
	} else {
		r.broadcastStage(s, joinedMsg, sess.player.ID)
	}

	r.logger.Info("Player spawned in stage",
		logger.String("player_id", sess.player.ID.String()),
		logger.String("stage", s.Name),
		logger.Int("stage_players", s.PlayerCount()),
	)
}

func (r *router) handleChat(sess *playerSession, msg protocol.Message) {
	s, ok := r.requireActiveStage(sess, msg.RequestID)
	if !ok {
		return
	}

	req, err := protocol.DecodePayload[protocol.ChatSendPayload](msg)
	if err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}

	chatEvt, err := protocol.NewEvent(protocol.ActionChatMessage, protocol.ChatEventPayload{
		StageID:    s.ID.String(),
		PlayerID:   sess.player.ID.String(),
		PlayerName: sess.player.Name,
		Text:       req.Text,
	})
	if err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}
	r.broadcastStage(s, chatEvt, stage.PlayerID{})
}

func (r *router) handleMove(sess *playerSession, msg protocol.Message) {
	s, ok := r.requireActiveStage(sess, msg.RequestID)
	if !ok {
		return
	}

	req, err := protocol.DecodePayload[protocol.MoveRequestPayload](msg)
	if err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}

	if err := r.movement.Move(s, sess.player.EntityID, *req.X, *req.Z); err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}

	resp, err := protocol.NewResponse(protocol.ActionPlayerMove, msg.RequestID, protocol.MoveResponsePayload{
		Success: true,
	})
	if err != nil {
		r.logger.Error("Failed to encode move response", logger.Err(err))
		return
	}
	r.send(sess.clientID, resp)
}

func (r *router) handleDoorOpen(sess *playerSession, msg protocol.Message) {
	s, targetID, ok := r.requireInteractTarget(sess, msg)
	if !ok {
		return
	}

	err := r.door.Open(s, sess.player.ID, sess.player.EntityID, targetID)
	if err != nil {
		var lockedErr *stage.DoorLockedError
		if errors.As(err, &lockedErr) {
			r.sendInteractResponse(sess.clientID, protocol.ActionDoorOpen, msg.RequestID, targetID, false, lockedErr.Message)
			return
		}
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}
	r.sendInteractResponse(sess.clientID, protocol.ActionDoorOpen, msg.RequestID, targetID, true, "")
}

func (r *router) handleDoorClose(sess *playerSession, msg protocol.Message) {
	s, targetID, ok := r.requireInteractTarget(sess, msg)
	if !ok {
		return
	}

	if err := r.door.Close(s, sess.player.ID, sess.player.EntityID, targetID); err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}
	r.sendInteractResponse(sess.clientID, protocol.ActionDoorClose, msg.RequestID, targetID, true, "")
}

func (r *router) handleNPCTalk(sess *playerSession, msg protocol.Message) {
	s, targetID, ok := r.requireInteractTarget(sess, msg)
	if !ok {
		return
	}

	greeting, err := r.dialogue.Talk(s, sess.player.ID, sess.player.EntityID, targetID)
	if err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return
	}
	r.sendInteractResponse(sess.clientID, protocol.ActionNPCTalk, msg.RequestID, targetID, true, greeting)
}

func (r *router) requireActiveStage(sess *playerSession, requestID string) (*stage.Stage, bool) {
	if sess.state != sessionStateStageLoaded {
		r.send(sess.clientID, protocol.NewError(requestID, protocol.ErrInvalidStageState, "Player has not finished loading into a stage."))
		return nil, false
	}
	s, ok := r.stages[sess.stageID]
	if !ok {
		r.send(sess.clientID, protocol.NewError(requestID, protocol.ErrStageNotFound, "Current stage not found."))
		return nil, false
	}
	return s, true
}

func (r *router) requireInteractTarget(sess *playerSession, msg protocol.Message) (*stage.Stage, stage.EntityID, bool) {
	s, ok := r.requireActiveStage(sess, msg.RequestID)
	if !ok {
		return nil, uuid.Nil, false
	}

	req, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
	if err != nil {
		r.sendError(sess.clientID, msg.Action, msg.RequestID, err)
		return nil, uuid.Nil, false
	}
	targetID, err := uuid.Parse(req.TargetID)
	if err != nil {
		r.send(sess.clientID, protocol.NewError(msg.RequestID, protocol.ErrInvalidPayload, "target_id must be a valid UUID."))
		return nil, uuid.Nil, false
	}
	return s, targetID, true
}

func (r *router) send(id network.ClientID, msg protocol.Message) bool {
	if r.transport == nil {
		return false
	}
	return r.transport.Send(id, msg)
}

func (r *router) sendSnapshot(id network.ClientID, msg protocol.Message) {
	if r.transport == nil {
		return
	}
	r.transport.SendSnapshot(id, msg)
}

func (r *router) sendError(id network.ClientID, action, requestID string, err error) {
	var perr *protocol.ProtocolError
	switch {
	case errors.As(err, &perr):
		r.send(id, perr.ToMessage(requestID))
	case errors.Is(err, stage.ErrCannotMove):
		r.send(id, protocol.NewError(requestID, protocol.ErrCannotMove, "Player entity cannot move."))
	case errors.Is(err, stage.ErrEntityNotFound):
		r.send(id, protocol.NewError(requestID, protocol.ErrEntityNotFound, "Entity not found."))
	case errors.Is(err, stage.ErrNotInteractable):
		r.send(id, protocol.NewError(requestID, protocol.ErrNotInteractable, "Target is not interactable."))
	case errors.Is(err, stage.ErrOutOfRange):
		r.send(id, protocol.NewError(requestID, protocol.ErrOutOfRange, "Target is out of range."))
	default:
		r.logger.Error("Unexpected error handling gameplay request", logger.String("action", action), logger.Err(err))
		r.send(id, protocol.NewError(requestID, protocol.ErrInternal, "Request could not be processed."))
	}
}

func (r *router) sendInteractResponse(id network.ClientID, action, requestID string, targetID stage.EntityID, success bool, message string) {
	resp, err := protocol.NewResponse(action, requestID, protocol.InteractResponsePayload{
		TargetID: targetID.String(),
		Success:  success,
		Message:  message,
	})
	if err != nil {
		r.logger.Error("Failed to encode interact response", logger.String("action", action), logger.Err(err))
		return
	}
	r.send(id, resp)
}

func (r *router) broadcastStage(s *stage.Stage, msg protocol.Message, exclude stage.PlayerID) {
	for pid := range s.Players {
		if !exclude.IsNil() && pid == exclude {
			continue
		}
		if sess, ok := r.sessions.getByPlayer(pid); ok {
			if !r.send(sess.clientID, msg) {
				r.logger.Warn("Player reliable buffer full, dropping message",
					logger.String("player_id", pid.String()),
					logger.String("action", msg.Action),
				)
			}
		}
	}
}

func (r *router) broadcastStageSnapshot(s *stage.Stage, msg protocol.Message) {
	for pid := range s.Players {
		if sess, ok := r.sessions.getByPlayer(pid); ok {
			r.sendSnapshot(sess.clientID, msg)
		}
	}
}
