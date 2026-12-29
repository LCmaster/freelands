package game

import (
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
)

type combatHandler struct {
	closeActiveDialogue func(sess *playerSession, reason string)
	ctx                 *routerContext
	attack              *combat.Attack
}

func (h *combatHandler) handleTargetAttack(evt gameevents.TargetAttackRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	err := h.attack.Attack(s, sess.player.EntityID, evt.TargetID)
	var msg string
	if err != nil {
		msg = err.Error()
	}

	h.ctx.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionTargetAttack,
		TargetID:      evt.TargetID,
		Success:       err == nil,
		Message:       msg,
	})
}
