package game

import (
	"errors"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

type router struct {
	bus             *events.Bus
	sessions        *sessionRegistry
	stages          map[stage.StageID]*stage.Stage
	tick            *uint64
	attack          *systems.Attack
	movement        *systems.Movement
	door            *systems.Door
	dialogue        *systems.Dialogue
	onPlayerRemoved func(s *stage.Stage, departedID stage.EntityID, recipients []uuid.UUID)
	logger          *logger.Logger
}

func (r *router) handleStageLoaded(evt gameevents.StageLoadedRequested) {
	sess, ok := r.sessions.getBySession(evt.SessionID)
	if !ok || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return
	}

	targetStageID := stage.StageID(evt.StageID)
	if sess.state != sessionStateStageLoading || sess.pendingStageID != targetStageID {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInvalidStageState, "Stage is not pending load.")
		return
	}

	s, ok := r.stages[targetStageID]
	if !ok {
		r.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionStageNotFound, "Target stage does not exist.")
		return
	}

	spawn := sess.pendingSpawn
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	} else if _, exists := s.SpawnPoints[spawn]; !exists {
		spawn = stage.DefaultSpawnPoint
	}

	// Ensure the character cannot remain registered in any other stage.
	for _, other := range r.stages {
		if other.ID != s.ID {
			if prevPlayer, exists := other.Players[sess.player.ID]; exists {
				prevEntityID := prevPlayer.EntityID
				recipients := r.stageRecipients(other, sess.player.ID)
				other.RemovePlayer(sess.player.ID)
				if r.onPlayerRemoved != nil {
					r.onPlayerRemoved(other, prevEntityID, recipients)
				}
			}
		}
	}

	avatarID := s.AddPlayer(sess.player, spawn)
	sess.stageID = s.ID
	sess.state = sessionStateStageLoaded
	sess.pendingStageID = stage.StageID{}
	sess.pendingSpawn = ""

	r.bus.Publish(gameevents.StageSnapshotUpdated{
		Recipients:    []uuid.UUID{sess.sessionID},
		StageID:       uuid.UUID(s.ID),
		Tick:          *r.tick,
		Entities:      buildStageEntities(s),
		Initial:       true,
		LocalEntityID: uuid.UUID(avatarID),
	})
	publishPlayerResources(r.bus, s, sess, true, true)

	if others := r.stageRecipients(s, sess.player.ID); len(others) > 0 {
		r.bus.Publish(gameevents.PlayerJoinedStage{
			Recipients:  others,
			StageID:     uuid.UUID(s.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			PlayerName:  sess.player.Name,
			Entity:      buildEntityView(s, avatarID),
		})
	}

	r.logger.Info("Player spawned in stage",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("stage", s.Name),
		logger.Int("stage_players", s.PlayerCount()),
	)
}

func (r *router) handleChat(evt gameevents.ChatRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	recipients := r.stageRecipients(s, character.CharacterID{})
	if len(recipients) == 0 {
		return
	}

	r.bus.Publish(gameevents.ChatMessageBroadcast{
		Recipients:  recipients,
		StageID:     uuid.UUID(s.ID),
		CharacterID: uuid.UUID(sess.player.ID),
		PlayerName:  sess.player.Name,
		Text:        evt.Text,
	})
}

func (r *router) handleMove(evt gameevents.MoveRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	if err := r.movement.Move(s, sess.player.EntityID, evt.X, evt.Z); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, "player.move", err)
		return
	}
	if r.attack != nil {
		r.attack.Stop(s, sess.player.EntityID)
	}

	r.bus.Publish(gameevents.MoveResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Success:       true,
	})
}

func (r *router) handleDoorOpen(evt gameevents.DoorOpenRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	err := r.door.Open(s, sess.player.ID, sess.player.EntityID, evt.TargetID)
	if err != nil {
		var lockedErr *stage.DoorLockedError
		if errors.As(err, &lockedErr) {
			r.bus.Publish(gameevents.InteractionResolved{
				SessionID:     sess.sessionID,
				CorrelationID: evt.CorrelationID,
				Action:        gameevents.InteractionDoorOpen,
				TargetID:      evt.TargetID,
				Success:       false,
				Message:       lockedErr.Message,
			})
			return
		}
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionDoorOpen, err)
		return
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionDoorOpen,
		TargetID:      evt.TargetID,
		Success:       true,
	})
}

func (r *router) handleDoorClose(evt gameevents.DoorCloseRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	if err := r.door.Close(s, sess.player.ID, sess.player.EntityID, evt.TargetID); err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionDoorClose, err)
		return
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionDoorClose,
		TargetID:      evt.TargetID,
		Success:       true,
	})
}

func (r *router) handleNPCTalk(evt gameevents.NPCTalkRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	greeting, err := r.dialogue.Talk(s, sess.player.ID, sess.player.EntityID, evt.TargetID)
	if err != nil {
		r.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionNPCTalk, err)
		return
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionNPCTalk,
		TargetID:      evt.TargetID,
		Success:       true,
		Message:       greeting,
	})
}

func (r *router) handleTargetAttack(evt gameevents.TargetAttackRequested) {
	sess, s, ok := r.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	err := r.attack.Attack(s, sess.player.EntityID, evt.TargetID)
	var msg string
	if err != nil {
		msg = err.Error()
	}

	r.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionTargetAttack,
		TargetID:      evt.TargetID,
		Success:       err == nil,
		Message:       msg,
	})
}

func (r *router) requireActiveStage(sessionID uuid.UUID, correlationID string) (*playerSession, *stage.Stage, bool) {
	sess, ok := r.sessions.getBySession(sessionID)
	if !ok || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return nil, nil, false
	}
	if sess.state != sessionStateStageLoaded || sess.player.EntityID == uuid.Nil {
		r.reject(sess.sessionID, correlationID, gameevents.RejectionInvalidStageState, "Player has not finished loading into a stage.")
		return nil, nil, false
	}
	s, ok := r.stages[sess.stageID]
	if !ok {
		r.reject(sess.sessionID, correlationID, gameevents.RejectionStageNotFound, "Current stage not found.")
		return nil, nil, false
	}
	return sess, s, true
}

func (r *router) stageRecipients(s *stage.Stage, exclude character.CharacterID) []uuid.UUID {
	recipients := make([]uuid.UUID, 0, len(s.Players))
	for pid := range s.Players {
		if !exclude.IsNil() && pid == exclude {
			continue
		}
		if sess, ok := r.sessions.getByPlayer(pid); ok &&
			sess.disconnectedAt.IsZero() &&
			sess.state == sessionStateStageLoaded &&
			sess.stageID == s.ID {
			recipients = append(recipients, sess.sessionID)
		}
	}
	return recipients
}

func (r *router) reject(sessionID uuid.UUID, correlationID string, code gameevents.RejectionCode, message string) {
	r.bus.Publish(gameevents.ActionRejected{
		SessionID:     sessionID,
		CorrelationID: correlationID,
		Code:          code,
		Message:       message,
	})
}

func (r *router) rejectDomainErr(sessionID uuid.UUID, correlationID, action string, err error) {
	switch {
	case errors.Is(err, stage.ErrCannotMove):
		r.reject(sessionID, correlationID, gameevents.RejectionCannotMove, "Player entity cannot move.")
	case errors.Is(err, stage.ErrEntityNotFound):
		r.reject(sessionID, correlationID, gameevents.RejectionEntityNotFound, "Entity not found.")
	case errors.Is(err, stage.ErrNotInteractable):
		r.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, "Target is not interactable.")
	case errors.Is(err, stage.ErrOutOfRange):
		r.reject(sessionID, correlationID, gameevents.RejectionOutOfRange, "Target is out of range.")
	default:
		r.logger.Error("Unexpected error handling gameplay request", logger.String("action", action), logger.Err(err))
		r.reject(sessionID, correlationID, gameevents.RejectionInternal, "Request could not be processed.")
	}
}
