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
	bus      *events.Bus
	sessions *sessionRegistry
	stages   map[stage.StageID]*stage.Stage
	tick     *uint64
	movement *systems.Movement
	door     *systems.Door
	dialogue *systems.Dialogue
	logger   *logger.Logger
}

func (r *router) handleStageLoaded(evt gameevents.StageLoadedRequested) {
	sess, ok := r.sessions.getBySession(evt.SessionID)
	if !ok {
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
	if sess.pendingReason != stage.StageTransitionNormal && sess.pendingReason != stage.StageTransitionRespawn {
		r.logger.Error("Invalid pending stage transition reason",
			logger.String("player_id", sess.player.ID.String()),
		)
		return
	}

	if sess.pendingReason == stage.StageTransitionRespawn {
		source, ok := r.stages[sess.pendingFromStageID]
		if !ok {
			r.logger.Error("Respawn source stage not found",
				logger.String("stage_id", sess.pendingFromStageID.String()),
			)
			return
		}

		oldEntityID := sess.player.EntityID

		recipients := r.stageRecipients(source, sess.player.ID)

		stage.Remove[stage.HealthComponent](source.ECS, sess.player.EntityID)
		source.RemovePlayer(sess.player.ID)

		if len(recipients) > 0 {
			r.bus.Publish(gameevents.PlayerLeftStage{
				Recipients:  recipients,
				StageID:     uuid.UUID(source.ID),
				CharacterID: uuid.UUID(sess.player.ID),
				EntityID:    uuid.UUID(oldEntityID),
			})
		}
	}

	avatarID := s.AddPlayer(sess.player, sess.pendingSpawn)
	sess.stageID = s.ID
	sess.state = sessionStateStageLoaded
	sess.pendingStageID = stage.StageID{}
	sess.pendingFromStageID = stage.StageID{}
	sess.pendingSpawn = ""
	sess.pendingReason = stage.StageTransitionNormal

	r.bus.Publish(gameevents.StageSnapshotUpdated{
		Recipients:    []uuid.UUID{sess.sessionID},
		StageID:       uuid.UUID(s.ID),
		Tick:          *r.tick,
		Entities:      buildStageEntities(s),
		Initial:       true,
		LocalEntityID: uuid.UUID(avatarID),
	})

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
		logger.String("player_id", sess.player.ID.String()),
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

func (r *router) requireActiveStage(sessionID uuid.UUID, correlationID string) (*playerSession, *stage.Stage, bool) {
	sess, ok := r.sessions.getBySession(sessionID)
	if !ok {
		return nil, nil, false
	}
	if sess.state != sessionStateStageLoaded {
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
		if sess, ok := r.sessions.getByPlayer(pid); ok {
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
