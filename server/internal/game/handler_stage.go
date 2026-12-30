package game

import (
	"errors"

	"github.com/LCmaster/freelands/server/internal/character"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

type stageHandler struct {
	attack              *combat.Attack
	closeActiveDialogue func(sess *playerSession, reason string)
	ctx                 *routerContext
	movement            *world.Movement
	door                *world.Door
	quests              *questHandler
}

func (h *stageHandler) handleStageLoaded(evt gameevents.StageLoadedRequested) {
	sess, ok := h.ctx.sessions.getBySession(evt.SessionID)
	if !ok || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return
	}

	targetStageID := stage.StageID(evt.StageID)
	if sess.state != sessionStateStageLoading || sess.pendingStageID != targetStageID {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInvalidStageState, "Stage is not pending load.")
		return
	}

	s, ok := h.ctx.stages[targetStageID]
	if !ok {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionStageNotFound, "Target stage does not exist.")
		return
	}

	spawn := sess.pendingSpawn
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	} else if _, exists := s.SpawnPoints[spawn]; !exists {
		spawn = stage.DefaultSpawnPoint
	}

	// Ensure the character cannot remain registered in any other stage.
	for _, other := range h.ctx.stages {
		if other.ID != s.ID {
			if prevPlayer, exists := other.Players[sess.player.ID]; exists {
				prevEntityID := prevPlayer.EntityID
				recipients := h.ctx.stageRecipients(other, sess.player.ID)
				other.RemovePlayer(sess.player.ID)
				if h.ctx.onPlayerRemoved != nil {
					h.ctx.onPlayerRemoved(other, prevEntityID, recipients)
				}
			}
		}
	}

	avatarID := s.AddPlayer(sess.player, spawn)
	sess.stageID = s.ID
	sess.state = sessionStateStageLoaded
	sess.pendingStageID = stage.StageID{}
	sess.pendingSpawn = ""

	h.ctx.bus.Publish(gameevents.StageSnapshotUpdated{
		Recipients:    []uuid.UUID{sess.sessionID},
		StageID:       uuid.UUID(s.ID),
		Tick:          *h.ctx.tick,
		Entities:      buildStageEntitiesWithCatalog(s, h.ctx.appearanceCatalog),
		Initial:       true,
		LocalEntityID: uuid.UUID(avatarID),
	})
	publishPlayerResources(h.ctx.bus, s, sess, true, true)
	publishPlayerInventory(h.ctx.bus, s, sess)
	publishPlayerProgression(h.ctx.bus, s, sess, h.ctx.progressionCatalog, false, h.ctx.unarmedNoviceBase, h.ctx.unarmedEliteBase)
	h.quests.syncAndPersistInventoryQuests(s, sess, false)
	publishPlayerQuests(h.ctx.bus, s, sess, h.quests.questCatalog, s.ItemCatalog)

	if others := h.ctx.stageRecipients(s, sess.player.ID); len(others) > 0 {
		h.ctx.bus.Publish(gameevents.PlayerJoinedStage{
			Recipients:  others,
			StageID:     uuid.UUID(s.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			PlayerName:  sess.player.Name,
			Entity:      buildEntityViewWithCatalog(s, avatarID, h.ctx.appearanceCatalog),
		})
	}

	h.ctx.logger.Info("Player spawned in stage",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("stage", s.Name),
		logger.Int("stage_players", s.PlayerCount()),
	)
}

func (h *stageHandler) handleChat(evt gameevents.ChatRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	recipients := h.ctx.stageRecipients(s, character.CharacterID{})
	if len(recipients) == 0 {
		return
	}

	h.ctx.bus.Publish(gameevents.ChatMessageBroadcast{
		Recipients:  recipients,
		StageID:     uuid.UUID(s.ID),
		CharacterID: uuid.UUID(sess.player.ID),
		PlayerName:  sess.player.Name,
		Text:        evt.Text,
	})
}

func (h *stageHandler) handleMove(evt gameevents.MoveRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	if err := h.movement.Move(s, sess.player.EntityID, evt.X, evt.Z, evt.Y); err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "player.move", err)
		return
	}
	if h.attack != nil {
		h.attack.Stop(s, sess.player.EntityID)
	}

	h.ctx.bus.Publish(gameevents.MoveResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Success:       true,
	})
}

func (h *stageHandler) handleDoorOpen(evt gameevents.DoorOpenRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	err := h.door.Open(s, sess.player.ID, sess.player.EntityID, evt.TargetID)
	if err != nil {
		var lockedErr *stage.DoorLockedError
		if errors.As(err, &lockedErr) {
			h.ctx.bus.Publish(gameevents.InteractionResolved{
				SessionID:     sess.sessionID,
				CorrelationID: evt.CorrelationID,
				Action:        gameevents.InteractionDoorOpen,
				TargetID:      evt.TargetID,
				Success:       false,
				Message:       lockedErr.Message,
			})
			return
		}
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionDoorOpen, err)
		return
	}

	h.ctx.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionDoorOpen,
		TargetID:      evt.TargetID,
		Success:       true,
	})
	h.quests.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (h *stageHandler) handleDoorClose(evt gameevents.DoorCloseRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	if err := h.door.Close(s, sess.player.ID, sess.player.EntityID, evt.TargetID); err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionDoorClose, err)
		return
	}

	h.ctx.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionDoorClose,
		TargetID:      evt.TargetID,
		Success:       true,
	})
	h.quests.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}
