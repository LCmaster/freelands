package game

import (
	"context"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
)

type progressionHandler struct {
	attack              *combat.Attack
	quests              *questHandler
	closeActiveDialogue func(sess *playerSession, reason string)
	ctx                 *routerContext
	technique           *combat.Technique
	progressionStore    character.ProgressionStore
	onHealAward         func(s *stage.Stage, p *stage.Player, restoredHealth int32)
}

func (h *progressionHandler) handleContemplationOpen(evt gameevents.ContemplationOpenRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if ecs.Has[stage.DeathComponent](s.ECS, sess.player.EntityID) {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, "Cannot contemplate while dead.")
		return
	}
	h.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	if err := s.ResolveInteractable(sess.player.EntityID, evt.TargetID, stage.ActionContemplationOpen); err != nil {
		h.ctx.rejectDomainErr(sess.sessionID, evt.CorrelationID, stage.ActionContemplationOpen, err)
		return
	}
	if !ecs.Has[stage.ContemplationComponent](s.ECS, evt.TargetID) {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, "Target is not a Place of Contemplation.")
		return
	}
	h.ctx.bus.Publish(gameevents.InteractionResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Action:        gameevents.InteractionContemplationOpen,
		TargetID:      evt.TargetID,
		Success:       true,
	})
	publishPlayerProgression(h.ctx.bus, s, sess, h.ctx.progressionCatalog, false, h.ctx.unarmedNoviceBase, h.ctx.unarmedEliteBase)
	h.quests.notifyInteractionResolved(s, sess, entityArchetypeID(s, evt.TargetID))
}

func (h *progressionHandler) handleTechniqueDiscover(evt gameevents.TechniqueDiscoverRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	discCmp, hasDisc := ecs.Get[stage.DisciplinesComponent](s.ECS, sess.player.EntityID)
	progCmp, hasProg := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID)
	if !hasDisc || !hasProg {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Progression state unavailable.")
		return
	}
	techID := progression.TechniqueID(evt.TechniqueID)
	if err := progression.CanDiscoverTechnique(h.ctx.progressionCatalog, techID, discCmp.Disciplines, progCmp.State.DiscoveredTechniques); err != nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}
	if h.progressionStore != nil {
		if err := h.progressionStore.AddDiscoveredTechnique(context.Background(), sess.player.ID, techID); err != nil {
			h.ctx.logger.Error("Failed to persist discovered technique", logger.String("character_id", sess.player.ID.String()), logger.Err(err))
			h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Failed to persist technique discovery.")
			return
		}
	}
	progCmp.State.DiscoveredTechniques[techID] = true
	sess.player.Progression = progCmp.State.Clone()

	h.ctx.bus.Publish(gameevents.TechniqueDiscoverResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		TechniqueID:   string(techID),
		Success:       true,
	})
	publishPlayerProgression(h.ctx.bus, s, sess, h.ctx.progressionCatalog, false, h.ctx.unarmedNoviceBase, h.ctx.unarmedEliteBase)
}

func (h *progressionHandler) handleLoadoutUpdate(evt gameevents.LoadoutUpdateRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	discCmp, hasDisc := ecs.Get[stage.DisciplinesComponent](s.ECS, sess.player.EntityID)
	progCmp, hasProg := ecs.Get[stage.ProgressionComponent](s.ECS, sess.player.EntityID)
	if !hasDisc || !hasProg {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Progression state unavailable.")
		return
	}
	proposed := make([]progression.TechniqueID, len(evt.TechniqueIDs))
	for i, raw := range evt.TechniqueIDs {
		proposed[i] = progression.TechniqueID(raw)
	}
	atSpot := stage.IsAtPlaceOfContemplation(s, sess.player.EntityID)
	if err := progression.ValidateLoadout(h.ctx.progressionCatalog, proposed, discCmp.Disciplines, progCmp.State.DiscoveredTechniques, atSpot); err != nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}
	if h.progressionStore != nil {
		if err := h.progressionStore.SaveLoadout(context.Background(), sess.player.ID, proposed); err != nil {
			h.ctx.logger.Error("Failed to persist loadout update", logger.String("character_id", sess.player.ID.String()), logger.Err(err))
			h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Failed to persist loadout.")
			return
		}
	}
	progCmp.State.ApplyLoadout(proposed)
	sess.player.Progression = progCmp.State.Clone()
	if h.attack != nil {
		h.attack.RefreshActiveAttackStats(s, sess.player.EntityID)
	}

	out := make([]string, len(proposed))
	for i, id := range proposed {
		out[i] = string(id)
	}
	h.ctx.bus.Publish(gameevents.LoadoutUpdateResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		Success:       true,
		Loadout:       out,
	})
	publishPlayerProgression(h.ctx.bus, s, sess, h.ctx.progressionCatalog, false, h.ctx.unarmedNoviceBase, h.ctx.unarmedEliteBase)
}

func (h *progressionHandler) handleTechniqueToggle(evt gameevents.TechniqueToggleRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.technique == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Technique system unavailable.")
		return
	}
	techID := progression.TechniqueID(evt.TechniqueID)
	res, err := h.technique.SetSustained(s, sess.player, h.ctx.progressionCatalog, techID, evt.Active)
	if err != nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}

	h.ctx.bus.Publish(gameevents.TechniqueToggleResolved{
		SessionID:     sess.sessionID,
		CorrelationID: evt.CorrelationID,
		TechniqueID:   string(res.TechniqueID),
		Active:        res.Active,
	})
	publishPlayerResources(h.ctx.bus, s, sess, true, false)
	publishPlayerProgression(h.ctx.bus, s, sess, h.ctx.progressionCatalog, false, h.ctx.unarmedNoviceBase, h.ctx.unarmedEliteBase)
}

func (h *progressionHandler) handleTechniqueUse(evt gameevents.TechniqueUseRequested) {
	sess, s, ok := h.ctx.requireActiveStage(evt.SessionID, evt.CorrelationID)
	if !ok {
		return
	}
	if h.technique == nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionInternal, "Technique system unavailable.")
		return
	}
	techID := progression.TechniqueID(evt.TechniqueID)
	res, err := h.technique.Use(s, sess.player, h.ctx.progressionCatalog, techID)
	if err != nil {
		h.ctx.reject(sess.sessionID, evt.CorrelationID, gameevents.RejectionNotInteractable, err.Error())
		return
	}
	if res.RestoredHealth > 0 && h.onHealAward != nil {
		h.onHealAward(s, sess.player, res.RestoredHealth)
	}
	h.ctx.bus.Publish(gameevents.TechniqueUseResolved{
		SessionID:      sess.sessionID,
		CorrelationID:  evt.CorrelationID,
		TechniqueID:    string(res.TechniqueID),
		Queued:         res.Queued,
		Active:         res.Active,
		CooldownMs:     res.CooldownMs,
		RestoredHealth: res.RestoredHealth,
	})
	publishPlayerResources(h.ctx.bus, s, sess, true, false)
	publishPlayerProgression(h.ctx.bus, s, sess, h.ctx.progressionCatalog, false, h.ctx.unarmedNoviceBase, h.ctx.unarmedEliteBase)
}
