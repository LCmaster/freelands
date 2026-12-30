package game

import (
	"errors"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/items"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

type routerContext struct {
	bus                *events.Bus
	sessions           *sessionRegistry
	stages             map[stage.StageID]*stage.Stage
	tick               *uint64
	progressionCatalog *progression.Catalog
	appearanceCatalog  *character.AppearanceCatalog
	unarmedNoviceBase  float64
	unarmedEliteBase   float64
	persistPlayer      func(s *stage.Stage, p *stage.Player) error
	onPlayerRemoved    func(s *stage.Stage, departedID ecs.EntityID, recipients []uuid.UUID)
	logger             *logger.Logger
}

func entityArchetypeID(s *stage.Stage, entityID ecs.EntityID) string {
	if s == nil || s.ECS == nil || entityID == (ecs.EntityID{}) {
		return ""
	}
	if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, entityID); ok {
		return ident.ArchetypeID
	}
	return ""
}

func (c *routerContext) persistOrRollback(s *stage.Stage, p *stage.Player, undo func()) error {
	if c.persistPlayer == nil {
		return nil
	}
	if err := c.persistPlayer(s, p); err != nil {
		if undo != nil {
			undo()
		}
		syncPlayerStateFromECS(s, p)
		return err
	}
	return nil
}

func (c *routerContext) requireActiveStage(sessionID uuid.UUID, correlationID string) (*playerSession, *stage.Stage, bool) {
	sess, ok := c.sessions.getBySession(sessionID)
	if !ok || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return nil, nil, false
	}
	if sess.state != sessionStateStageLoaded || sess.player.EntityID == uuid.Nil {
		c.reject(sess.sessionID, correlationID, gameevents.RejectionInvalidStageState, "Player has not finished loading into a stage.")
		return nil, nil, false
	}
	s, ok := c.stages[sess.stageID]
	if !ok {
		c.reject(sess.sessionID, correlationID, gameevents.RejectionStageNotFound, "Current stage not found.")
		return nil, nil, false
	}
	return sess, s, true
}

func (c *routerContext) stageRecipients(s *stage.Stage, exclude character.CharacterID) []uuid.UUID {
	recipients := make([]uuid.UUID, 0, len(s.Players))
	for pid := range s.Players {
		if !exclude.IsNil() && pid == exclude {
			continue
		}
		if sess, ok := c.sessions.getByPlayer(pid); ok &&
			sess.disconnectedAt.IsZero() &&
			sess.state == sessionStateStageLoaded &&
			sess.stageID == s.ID {
			recipients = append(recipients, sess.sessionID)
		}
	}
	return recipients
}

func (c *routerContext) reject(sessionID uuid.UUID, correlationID string, code gameevents.RejectionCode, message string) {
	c.bus.Publish(gameevents.ActionRejected{
		SessionID:     sessionID,
		CorrelationID: correlationID,
		Code:          code,
		Message:       message,
	})
}

func (c *routerContext) rejectDomainErr(sessionID uuid.UUID, correlationID, action string, err error) {
	switch {
	case errors.Is(err, stage.ErrCannotMove):
		c.reject(sessionID, correlationID, gameevents.RejectionCannotMove, "Player entity cannot move.")
	case errors.Is(err, stage.ErrEntityNotFound):
		c.reject(sessionID, correlationID, gameevents.RejectionEntityNotFound, "Entity not found.")
	case errors.Is(err, stage.ErrNotInteractable):
		c.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, "Target is not interactable.")
	case errors.Is(err, stage.ErrOutOfRange):
		c.reject(sessionID, correlationID, gameevents.RejectionOutOfRange, "Target is out of range.")
	case errors.Is(err, stage.ErrInventoryFull):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Your inventory is full.")
	case errors.Is(err, stage.ErrNotEquippable), errors.Is(err, stage.ErrInvalidEquipmentSlot), errors.Is(err, stage.ErrEquipmentSlotEmpty):
		c.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, stage.ErrInvalidSlot), errors.Is(err, stage.ErrItemNotFound), errors.Is(err, stage.ErrInvalidQuantity), errors.Is(err, stage.ErrInsufficientQuantity):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, err.Error())
	case errors.Is(err, npc.ErrInsufficientGold):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Not enough gold.")
	case errors.Is(err, npc.ErrCannotSellCurrency):
		c.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, "Cannot sell currency.")
	case errors.Is(err, npc.ErrInsufficientStock):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Merchant is out of stock.")
	case errors.Is(err, npc.ErrOfferNotFound), errors.Is(err, npc.ErrNotMerchant):
		c.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, items.ErrNotConsumable), errors.Is(err, items.ErrActorDead):
		c.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, items.ErrConsumableOnCooldown):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Consumable is on cooldown.")
	case errors.Is(err, items.ErrResourceAlreadyFull):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, "Already at full health and stamina.")
	case errors.Is(err, npc.ErrNoActiveDialogue), errors.Is(err, npc.ErrDialogueSessionMismatch):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, err.Error())
	case errors.Is(err, npc.ErrDialogueResponseUnavailable):
		c.reject(sessionID, correlationID, gameevents.RejectionNotInteractable, err.Error())
	case errors.Is(err, quest.ErrQuestNotFound):
		c.reject(sessionID, correlationID, gameevents.RejectionEntityNotFound, err.Error())
	case errors.Is(err, quest.ErrQuestAlreadyActive),
		errors.Is(err, quest.ErrQuestAlreadyCompleted),
		errors.Is(err, quest.ErrQuestNotActive),
		errors.Is(err, quest.ErrObjectivesIncomplete),
		errors.Is(err, quest.ErrRewardAlreadyGranted),
		errors.Is(err, quest.ErrInsufficientDeliveryItems),
		errors.Is(err, quest.ErrInsufficientInventorySpace),
		errors.Is(err, quest.ErrTurnInTargetRequired):
		c.reject(sessionID, correlationID, gameevents.RejectionInvalidStageState, err.Error())
	default:
		c.logger.Error("Unexpected error handling gameplay request", logger.String("action", action), logger.Err(err))
		c.reject(sessionID, correlationID, gameevents.RejectionInternal, "Request could not be processed.")
	}
}
