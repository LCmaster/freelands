package game

import (
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

type merchantHandler struct {
	ctx                 *routerContext
	merchant            *npc.Merchant
	npcRoutine          *npc.NPCRoutine
	quests              *questHandler
	closeActiveDialogue func(sess *playerSession, reason string)
}

func (h *merchantHandler) openMerchantForSession(sess *playerSession, s *stage.Stage, correlationID string, targetID ecs.EntityID) {
	if h.merchant == nil {
		h.ctx.reject(sess.sessionID, correlationID, gameevents.RejectionInternal, "Merchant system unavailable.")
		return
	}
	name, greeting, offers, err := h.merchant.Open(s, sess.player.EntityID, targetID)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, correlationID, "merchant.open", err)
		return
	}
	if h.npcRoutine != nil {
		h.npcRoutine.RefreshTimedLock(s, targetID, sess.player.EntityID, npc.MerchantPauseDuration)
	}
	h.publishMerchantResolved(sess.sessionID, correlationID, gameevents.MerchantActionOpen, targetID, name, greeting, offers)
	h.quests.notifyInteractionResolved(s, sess, entityArchetypeID(s, targetID))
}

func (h *merchantHandler) handleMerchantOpen(evt gameevents.MerchantOpenRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	h.openMerchantForSession(sess, s, evt.CorrelationID, evt.TargetID)
}

func (h *merchantHandler) handleMerchantBuy(evt gameevents.MerchantBuyRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.merchant == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Merchant system unavailable.")
		return
	}

	_, undo, err := h.merchant.Buy(s, sess.player, evt.TargetID, item.ItemDefinitionID(evt.ItemID), evt.Quantity)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.buy", err)
		return
	}
	if persistErr := h.ctx.persistOrRollback(s, sess.player, undo); persistErr != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.buy", persistErr)
		return
	}

	publishPlayerInventory(h.ctx.bus, s, sess)
	h.quests.notifyInventoryChanged(s, sess)
	if h.npcRoutine != nil {
		h.npcRoutine.RefreshTimedLock(s, evt.TargetID, sess.player.EntityID, npc.MerchantPauseDuration)
	}
	if name, greeting, offers, openErr := h.merchant.Open(s, sess.player.EntityID, evt.TargetID); openErr == nil {
		h.publishMerchantResolved(sess.sessionID, evt.CorrelationID, gameevents.MerchantActionBuy, evt.TargetID, name, greeting, offers)
	}
}

func (h *merchantHandler) handleMerchantSell(evt gameevents.MerchantSellRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.merchant == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Merchant system unavailable.")
		return
	}

	_, undo, err := h.merchant.Sell(s, sess.player, evt.TargetID, evt.Slot, evt.Quantity)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.sell", err)
		return
	}
	if persistErr := h.ctx.persistOrRollback(s, sess.player, undo); persistErr != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "merchant.sell", persistErr)
		return
	}

	publishPlayerInventory(h.ctx.bus, s, sess)
	h.quests.notifyInventoryChanged(s, sess)
	if h.npcRoutine != nil {
		h.npcRoutine.RefreshTimedLock(s, evt.TargetID, sess.player.EntityID, npc.MerchantPauseDuration)
	}
}

func (h *merchantHandler) publishMerchantResolved(sessionID uuid.UUID, correlationID string, action gameevents.MerchantAction, targetID uuid.UUID, name, greeting string, offers []npc.MerchantOfferState) {
	views := make([]gameevents.MerchantOfferView, 0, len(offers))
	for _, o := range offers {
		summary := buildItemSummaryView(&item.Catalog{
			ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{o.Definition.ID: o.Definition},
		}, stage.ItemEntry{
			DefinitionID: o.Definition.ID,
			Quantity:     1,
		})
		views = append(views, gameevents.MerchantOfferView{
			Item:  summary,
			Price: o.Price,
			Stock: o.Stock,
		})
	}
	h.ctx.bus.Publish(gameevents.MerchantResolved{
		SessionID:     sessionID,
		CorrelationID: correlationID,
		Action:        action,
		TargetID:      targetID,
		Name:          name,
		Greeting:      greeting,
		Offers:        views,
	})
}
