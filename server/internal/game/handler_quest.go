package game

import (
	"context"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/quest"
)

type questHandler struct {
	ctx          *routerContext
	quest        *npc.Quest
	questCatalog *quest.Catalog
	questStore   character.QuestStore
}

func (h *questHandler) syncAndPersistInventoryQuests(s *stage.Stage, sess *playerSession, publish bool) {
	if h.quest == nil || sess == nil || sess.player == nil {
		return
	}
	updated := h.quest.SyncInventoryObjectives(s, sess.player, time.Now().UTC())
	if len(updated) == 0 {
		return
	}
	for _, nextProg := range updated {
		if h.questStore != nil {
			if err := h.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(nextProg)); err != nil {
				h.ctx.logger.Error("Failed to persist quest inventory progress",
					logger.String("character_id", sess.player.ID.String()),
					logger.String("quest_id", string(nextProg.QuestID)),
					logger.Err(err),
				)
				continue
			}
		}
		h.quest.CommitProgress(s, sess.player, nextProg)
		if publish {
			publishQuestUpdated(h.ctx.bus, s, sess, h.questCatalog, s.ItemCatalog, nextProg.QuestID)
		}
	}
}

// notifyInventoryChanged is the typed internal notification invoked after every
// successful carried-inventory mutation so collect/deliver objectives stay in sync.

func (h *questHandler) notifyInventoryChanged(s *stage.Stage, sess *playerSession) {
	h.syncAndPersistInventoryQuests(s, sess, true)
}

// notifyInteractionResolved is the typed internal notification invoked after every
// successful authoritative world interaction so interact objectives advance cleanly.

func (h *questHandler) notifyInteractionResolved(s *stage.Stage, sess *playerSession, targetArchetypeID string) {
	if h.quest == nil || sess == nil || sess.player == nil || targetArchetypeID == "" {
		return
	}
	updated := h.quest.OnEntityInteracted(s, sess.player, targetArchetypeID, time.Now().UTC())
	if len(updated) == 0 {
		return
	}
	for _, nextProg := range updated {
		if h.questStore != nil {
			if err := h.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(nextProg)); err != nil {
				h.ctx.logger.Error("Failed to persist quest interaction progress",
					logger.String("character_id", sess.player.ID.String()),
					logger.String("quest_id", string(nextProg.QuestID)),
					logger.Err(err),
				)
				continue
			}
		}
		h.quest.CommitProgress(s, sess.player, nextProg)
		publishQuestUpdated(h.ctx.bus, s, sess, h.questCatalog, s.ItemCatalog, nextProg.QuestID)
	}
}

func (h *questHandler) acceptQuestForSession(s *stage.Stage, sess *playerSession, qid quest.QuestID) error {
	prog, err := h.quest.Accept(s, sess.player, qid, time.Now().UTC())
	if err != nil {
		return err
	}
	if h.questStore != nil {
		if err := h.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(prog)); err != nil {
			return err
		}
	}
	h.quest.CommitProgress(s, sess.player, prog)
	publishQuestUpdated(h.ctx.bus, s, sess, h.questCatalog, s.ItemCatalog, qid)
	return nil
}

func (h *questHandler) completeQuestForSession(s *stage.Stage, sess *playerSession, qid quest.QuestID, turnInCtx npc.TurnInContext) error {
	plan, err := h.quest.PrepareTurnIn(s, sess.player, qid, turnInCtx, time.Now().UTC())
	if err != nil {
		return err
	}
	if h.questStore != nil {
		itemRecords := encodePlayerItemRecords(plan.NextInventory, plan.Equipment)
		if err := h.questStore.CompleteQuestTurnIn(context.Background(), sess.player.ID, toQuestRecord(plan.NextProgress), itemRecords); err != nil {
			return err
		}
	}
	h.quest.ApplyTurnIn(s, sess.player, plan)
	publishPlayerInventory(h.ctx.bus, s, sess)
	if def, ok := h.questCatalog.Get(qid); ok {
		h.ctx.bus.Publish(gameevents.QuestCompleted{
			SessionID: sess.sessionID,
			Quest:     buildQuestEntryView(def, plan.NextProgress, s.ItemCatalog, plan.NextInventory),
		})
	}
	h.notifyInventoryChanged(s, sess)
	return nil
}

func (h *questHandler) handleQuestAccept(evt gameevents.QuestAcceptRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.quest == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
		return
	}
	if err := h.acceptQuestForSession(s, sess, quest.QuestID(evt.QuestID)); err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.accept", err)
	}
}

func (h *questHandler) handleQuestAbandon(evt gameevents.QuestAbandonRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.quest == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
		return
	}
	qid := quest.QuestID(evt.QuestID)
	prog, err := h.quest.Abandon(s, sess.player, qid, time.Now().UTC())
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.abandon", err)
		return
	}
	if h.questStore != nil {
		if err := h.questStore.SaveCharacterQuest(context.Background(), sess.player.ID, toQuestRecord(prog)); err != nil {
			h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.abandon", err)
			return
		}
	}
	h.quest.CommitProgress(s, sess.player, prog)
	if def, ok := h.questCatalog.Get(qid); ok {
		inv := currentPlayerInventory(s, sess.player)
		h.ctx.bus.Publish(gameevents.QuestAbandoned{
			SessionID: sess.sessionID,
			QuestID:   string(qid),
			Quest:     buildQuestEntryView(def, prog, s.ItemCatalog, inv),
		})
	}
}

func (h *questHandler) handleQuestComplete(evt gameevents.QuestCompleteRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.quest == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
		return
	}
	if err := h.completeQuestForSession(s, sess, quest.QuestID(evt.QuestID), npc.TurnInContext{}); err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "quest.complete", err)
	}
}
