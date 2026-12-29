package game

import (
	"context"
	"fmt"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/quest"
)

func loadPlayerQuestState(store character.QuestStore, cat *quest.Catalog, log *logger.Logger, ch character.Character) (quest.CharacterState, error) {
	state := quest.NewCharacterState()
	if store == nil {
		return state, nil
	}
	records, err := store.LoadCharacterQuests(context.Background(), ch.ID)
	if err != nil {
		return state, err
	}
	for _, rec := range records {
		if rec.QuestID == "" || !quest.IsValidStatus(rec.Status) {
			if log != nil {
				log.Warn("Ignoring invalid persisted quest record",
					logger.String("character_id", ch.ID.String()),
					logger.String("quest_id", string(rec.QuestID)),
				)
			}
			continue
		}
		if cat != nil {
			if _, ok := cat.Get(rec.QuestID); !ok {
				if log != nil {
					log.Warn("Ignoring obsolete persisted quest",
						logger.String("character_id", ch.ID.String()),
						logger.String("quest_id", string(rec.QuestID)),
					)
				}
				continue
			}
		}
		objs := make(map[quest.ObjectiveID]int32, len(rec.Objectives))
		for k, v := range rec.Objectives {
			objs[k] = v
		}
		prog := &quest.Progress{
			QuestID:       rec.QuestID,
			Status:        rec.Status,
			Objectives:    objs,
			RewardGranted: rec.RewardGranted,
			AcceptedAt:    rec.AcceptedAt,
			UpdatedAt:     rec.UpdatedAt,
			CompletedAt:   rec.CompletedAt,
			AbandonedAt:   rec.AbandonedAt,
		}
		state.Quests[rec.QuestID] = prog.Clone()
	}
	return state, nil
}

func toQuestRecord(prog *quest.Progress) character.QuestRecord {
	objs := make(map[quest.ObjectiveID]int32, len(prog.Objectives))
	for k, v := range prog.Objectives {
		objs[k] = v
	}
	var completedAt *time.Time
	if prog.CompletedAt != nil {
		t := *prog.CompletedAt
		completedAt = &t
	}
	var abandonedAt *time.Time
	if prog.AbandonedAt != nil {
		t := *prog.AbandonedAt
		abandonedAt = &t
	}
	return character.QuestRecord{
		QuestID:       prog.QuestID,
		Status:        prog.Status,
		Objectives:    objs,
		RewardGranted: prog.RewardGranted,
		AcceptedAt:    prog.AcceptedAt,
		UpdatedAt:     prog.UpdatedAt,
		CompletedAt:   completedAt,
		AbandonedAt:   abandonedAt,
	}
}

func questObjectiveLabel(obj quest.ObjectiveDef, items *item.Catalog) string {
	if obj.Description != "" {
		return obj.Description
	}
	switch obj.Type {
	case quest.ObjectiveKill:
		return fmt.Sprintf("Slay %s", obj.TargetArchetypeID)
	case quest.ObjectiveCollect:
		name := string(obj.ItemDefID)
		if def, ok := items.Get(obj.ItemDefID); ok {
			name = def.Name
		}
		return fmt.Sprintf("Carry %s", name)
	case quest.ObjectiveDeliver:
		name := string(obj.ItemDefID)
		if def, ok := items.Get(obj.ItemDefID); ok {
			name = def.Name
		}
		return fmt.Sprintf("Deliver %s", name)
	case quest.ObjectiveInteract:
		return fmt.Sprintf("Interact with %s", obj.TargetID)
	default:
		return string(obj.ID)
	}
}

func buildQuestEntryView(def quest.Definition, prog *quest.Progress, items *item.Catalog, inv stage.InventoryComponent) gameevents.QuestEntryView {
	objs := make([]gameevents.QuestObjectiveView, 0, len(def.Objectives))
	allComplete := len(def.Objectives) > 0
	for _, obj := range def.Objectives {
		cur := prog.ObjectiveCount(obj.ID)
		if prog.Status == quest.StatusActive && (obj.Type == quest.ObjectiveCollect || obj.Type == quest.ObjectiveDeliver) {
			qty := inv.TotalQuantity(obj.ItemDefID)
			if qty < 0 {
				qty = 0
			}
			if qty > obj.RequiredCount {
				qty = obj.RequiredCount
			}
			cur = qty
		}
		done := cur >= obj.RequiredCount
		if !done {
			allComplete = false
		}
		objs = append(objs, gameevents.QuestObjectiveView{
			ID:          string(obj.ID),
			Type:        string(obj.Type),
			Description: questObjectiveLabel(obj, items),
			Current:     cur,
			Required:    obj.RequiredCount,
			Completed:   done,
		})
	}

	rewards := make([]gameevents.QuestRewardView, 0, len(def.Rewards))
	for _, reward := range def.Rewards {
		name := string(reward.ItemDefID)
		if defItem, ok := items.Get(reward.ItemDefID); ok {
			name = defItem.Name
		}
		rewards = append(rewards, gameevents.QuestRewardView{
			ItemDefID: string(reward.ItemDefID),
			Name:      name,
			Quantity:  reward.Quantity,
		})
	}

	return gameevents.QuestEntryView{
		QuestID:       string(def.ID),
		Title:         def.Title,
		Description:   def.Description,
		Status:        string(prog.Status),
		Repeatable:    def.Repeatable,
		RewardGranted: prog.RewardGranted,
		CanComplete:   prog.Status == quest.StatusActive && !prog.RewardGranted && allComplete && def.TurnInTargetID == "",
		Objectives:    objs,
		Rewards:       rewards,
	}
}

func currentPlayerInventory(s *stage.Stage, p *stage.Player) stage.InventoryComponent {
	if s != nil && s.ECS != nil && p != nil && p.EntityID != (ecs.EntityID{}) {
		if inv, ok := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID); ok {
			return inv.Clone()
		}
	}
	if p != nil {
		return p.Inventory.Clone()
	}
	return stage.NewInventory(stage.DefaultInventoryCapacity)
}

func currentPlayerQuestState(s *stage.Stage, p *stage.Player) quest.CharacterState {
	if s != nil && s.ECS != nil && p != nil && p.EntityID != (ecs.EntityID{}) {
		if qc, ok := ecs.Get[stage.QuestComponent](s.ECS, p.EntityID); ok && qc.State.Quests != nil {
			return qc.State
		}
	}
	if p != nil && p.Quests.Quests != nil {
		return p.Quests
	}
	return quest.NewCharacterState()
}

func publishPlayerQuests(bus *events.Bus, s *stage.Stage, sess *playerSession, cat *quest.Catalog, items *item.Catalog) {
	if bus == nil || sess == nil || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return
	}
	state := currentPlayerQuestState(s, sess.player)
	inv := currentPlayerInventory(s, sess.player)

	entries := make([]gameevents.QuestEntryView, 0, len(state.Quests))
	for _, qid := range state.SortedIDs() {
		prog := state.Quests[qid]
		if prog == nil {
			continue
		}
		def, ok := cat.Get(qid)
		if !ok {
			continue
		}
		entries = append(entries, buildQuestEntryView(def, prog, items, inv))
	}

	bus.Publish(gameevents.QuestStateUpdated{
		SessionID: sess.sessionID,
		Quests:    entries,
	})
}

func publishQuestUpdated(bus *events.Bus, s *stage.Stage, sess *playerSession, cat *quest.Catalog, items *item.Catalog, questID quest.QuestID) {
	if bus == nil || sess == nil || sess.player == nil || !sess.disconnectedAt.IsZero() {
		return
	}
	def, ok := cat.Get(questID)
	if !ok {
		return
	}
	state := currentPlayerQuestState(s, sess.player)
	prog, ok := state.Quests[questID]
	if !ok || prog == nil {
		return
	}
	inv := currentPlayerInventory(s, sess.player)
	bus.Publish(gameevents.QuestUpdated{
		SessionID: sess.sessionID,
		Quest:     buildQuestEntryView(def, prog, items, inv),
	})
}

func (g *Game) onEntityKilledForQuests(s *stage.Stage, evt stage.EntityDiedEvent) {
	if g.sys.quest == nil || evt.KillerEntityID == (ecs.EntityID{}) {
		return
	}
	var killer *stage.Player
	for _, p := range s.Players {
		if p != nil && p.EntityID == evt.KillerEntityID {
			killer = p
			break
		}
	}
	if killer == nil {
		return
	}
	archID := evt.ArchetypeID
	if archID == "" && s.ECS != nil {
		if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, evt.EntityID); ok {
			archID = ident.ArchetypeID
		}
	}
	if archID == "" {
		return
	}

	updated := g.sys.quest.OnCreatureKilled(s, killer, archID, time.Now().UTC())
	if len(updated) == 0 {
		return
	}

	sess, hasSess := g.sessions.getByPlayer(killer.ID)
	for _, nextProg := range updated {
		if g.stores.quests != nil {
			if err := g.stores.quests.SaveCharacterQuest(context.Background(), killer.ID, toQuestRecord(nextProg)); err != nil {
				g.logger.Error("Failed to persist quest kill progress",
					logger.String("character_id", killer.ID.String()),
					logger.String("quest_id", string(nextProg.QuestID)),
					logger.Err(err),
				)
				continue
			}
		}
		g.sys.quest.CommitProgress(s, killer, nextProg)
		if hasSess && sess.disconnectedAt.IsZero() {
			publishQuestUpdated(g.bus, s, sess, g.catalogs.quests, g.catalogs.items, nextProg.QuestID)
		}
	}
}
