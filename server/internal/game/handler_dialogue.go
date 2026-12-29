package game

import (
	"errors"

	"github.com/LCmaster/freelands/server/internal/dialogue"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

type dialogueHandler struct {
	ctx        *routerContext
	dialogue   *npc.Dialogue
	npcRoutine *npc.NPCRoutine
	quests     *questHandler
	merchant   *merchantHandler
}

func (h *dialogueHandler) releaseDialogueLock(sess *playerSession, npcEntityIDStr string) {
	if h.npcRoutine == nil || sess == nil || sess.player == nil || npcEntityIDStr == "" {
		return
	}
	npcID, err := uuid.Parse(npcEntityIDStr)
	if err != nil || npcID == uuid.Nil {
		return
	}
	if s, ok := h.ctx.stages[sess.stageID]; ok && s != nil {
		h.npcRoutine.ReleaseDialogueLock(s, npcID, sess.player.EntityID)
	}
}

func (h *dialogueHandler) closeActiveDialogue(sess *playerSession, reason string) {
	if sess == nil || sess.activeDialogue == nil {
		return
	}
	dlgSessID := sess.activeDialogue.SessionID
	npcIDStr := sess.activeDialogue.NPCEntityID
	sess.activeDialogue = nil
	h.releaseDialogueLock(sess, npcIDStr)
	if sess.disconnectedAt.IsZero() && h.ctx.bus != nil {
		h.ctx.bus.Publish(gameevents.DialogueEnded{
			SessionID:         sess.sessionID,
			DialogueSessionID: dlgSessID,
			Reason:            reason,
		})
	}
}

func (h *dialogueHandler) publishDialogueState(sess *playerSession, view npc.DialogueView) {
	if sess == nil || !sess.disconnectedAt.IsZero() || h.ctx.bus == nil {
		return
	}
	responses := make([]gameevents.DialogueResponseOptionView, len(view.Responses))
	for i, resp := range view.Responses {
		responses[i] = gameevents.DialogueResponseOptionView{
			ID:   resp.ID,
			Text: resp.Text,
		}
	}
	h.ctx.bus.Publish(gameevents.DialogueStateUpdated{
		SessionID:         sess.sessionID,
		DialogueSessionID: view.SessionID,
		NPCID:             uuid.UUID(view.NPCEntityID),
		NPCName:           view.NPCName,
		NodeID:            view.NodeID,
		Text:              view.Text,
		Responses:         responses,
		IsTerminal:        view.IsTerminal,
	})
}

func (h *dialogueHandler) handleNPCTalk(evt gameevents.NPCTalkRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}

	active, view, err := h.dialogue.Start(s, sess.player.EntityID, evt.TargetID)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionNPCTalk, err)
		return
	}
	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	sess.activeDialogue = active
	if h.npcRoutine != nil {
		if active != nil {
			h.npcRoutine.AcquireDialogueLock(s, evt.TargetID, sess.player.EntityID)
		} else if view.IsTerminal {
			h.npcRoutine.RefreshTimedLock(s, evt.TargetID, sess.player.EntityID, npc.TerminalDialoguePauseDuration)
		}
	}

	h.ctx.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionNPCTalk,
		TargetID:      evt.TargetID,
		Success:       true,
	})
	h.publishDialogueState(sess, view)
	if view.IsTerminal {
		h.ctx.bus.Publish(gameevents.DialogueEnded{
			SessionID:         sess.sessionID,
			DialogueSessionID: view.SessionID,
			Reason:            npc.DialogueEndCompleted,
		})
	}
	h.quests.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (h *dialogueHandler) refreshActiveDialogue(s *stage.Stage, sess *playerSession) {
	if h.dialogue == nil || sess == nil || sess.activeDialogue == nil {
		return
	}
	view, ok := h.dialogue.RefreshView(s, sess.player.EntityID, sess.activeDialogue)
	if !ok {
		return
	}
	h.publishDialogueState(sess, view)
	if view.IsTerminal {
		dlgID := sess.activeDialogue.SessionID
		npcIDStr := sess.activeDialogue.NPCEntityID
		sess.activeDialogue = nil
		h.releaseDialogueLock(sess, npcIDStr)
		if sess.disconnectedAt.IsZero() && h.ctx.bus != nil {
			h.ctx.bus.Publish(gameevents.DialogueEnded{
				SessionID:         sess.sessionID,
				DialogueSessionID: dlgID,
				Reason:            npc.DialogueEndCompleted,
			})
		}
	}
}

func (h *dialogueHandler) handleDialogueChoose(evt gameevents.DialogueChooseRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.dialogue == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Dialogue system unavailable.")
		return
	}
	resp, err := h.dialogue.ValidateChoice(
		s,
		sess.player.EntityID,
		sess.activeDialogue,
		evt.DialogueSessionID,
		evt.NPCID,
		evt.NodeID,
		evt.ResponseID,
	)
	if err != nil {
		if sess.activeDialogue != nil && sess.activeDialogue.SessionID == evt.DialogueSessionID {
			if errors.Is(err, stage.ErrOutOfRange) {
				h.closeActiveDialogue(sess, npc.DialogueEndOutOfRange)
			} else if errors.Is(err, stage.ErrEntityNotFound) || errors.Is(err, stage.ErrNotInteractable) {
				h.closeActiveDialogue(sess, npc.DialogueEndInvalidTarget)
			}
		}
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
		if errors.Is(err, npc.ErrDialogueResponseUnavailable) {
			h.refreshActiveDialogue(s, sess)
		}
		return
	}

	switch resp.Action {
	case dialogue.ActionQuestAccept:
		if h.quests.quest == nil {
			h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
			return
		}
		if err := h.quests.acceptQuestForSession(s, sess, quest.QuestID(resp.QuestID)); err != nil {
			h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
			if errors.Is(err, quest.ErrQuestAlreadyActive) || errors.Is(err, quest.ErrQuestAlreadyCompleted) {
				h.refreshActiveDialogue(s, sess)
			}
			return
		}
	case dialogue.ActionQuestTurnIn:
		if h.quests.quest == nil {
			h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Quest system unavailable.")
			return
		}
		// Derive the NPC target archetype ID strictly server-side from the validated dialogue NPC entity.
		npcArchID := entityArchetypeID(s, evt.NPCID)
		if err := h.quests.completeQuestForSession(s, sess, quest.QuestID(resp.QuestID), npc.TurnInContext{TargetArchetypeID: npcArchID}); err != nil {
			h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
			if errors.Is(err, quest.ErrObjectivesIncomplete) ||
				errors.Is(err, quest.ErrInsufficientDeliveryItems) ||
				errors.Is(err, quest.ErrQuestNotActive) ||
				errors.Is(err, quest.ErrQuestAlreadyCompleted) ||
				errors.Is(err, quest.ErrRewardAlreadyGranted) {
				h.refreshActiveDialogue(s, sess)
			}
			return
		}
	}

	res, err := h.dialogue.AdvanceChoice(s, sess.player.EntityID, sess.activeDialogue, evt.NPCID, resp)
	if err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, "dialogue.choose", err)
		return
	}

	prevSessionID := evt.DialogueSessionID
	prevNPCID := ""
	if sess.activeDialogue != nil {
		prevNPCID = sess.activeDialogue.NPCEntityID
	}
	sess.activeDialogue = res.NextSession
	if res.View != nil {
		h.publishDialogueState(sess, *res.View)
	}
	if res.EndedReason != "" || res.NextSession == nil {
		h.releaseDialogueLock(sess, prevNPCID)
	}
	if res.EndedReason != "" {
		h.ctx.bus.Publish(gameevents.DialogueEnded{
			SessionID:         sess.sessionID,
			DialogueSessionID: prevSessionID,
			Reason:            res.EndedReason,
		})
	}
	if res.Action == dialogue.ActionOpenMerchant {
		h.merchant.openMerchantForSession(sess, s, evt.CorrelationID, evt.NPCID)
	}
}

func (h *dialogueHandler) handleDialogueClose(evt gameevents.DialogueCloseRequested) {
	sess, _, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if sess.activeDialogue == nil {
		return
	}
	if sess.activeDialogue.SessionID != evt.DialogueSessionID {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInvalidStageState, npc.ErrDialogueSessionMismatch.Error())
		return
	}
	h.closeActiveDialogue(sess, npc.DialogueEndClosed)
}
