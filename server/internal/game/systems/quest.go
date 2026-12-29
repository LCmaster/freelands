package systems

import (
	"fmt"
	"slices"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

// TurnInContext carries the authoritative world target for a quest turn-in.
// Quests that declare TurnInTargetID require a matching context and cannot be
// completed via an unrestricted client turn-in request.
type TurnInContext struct {
	TargetArchetypeID string
}

type TurnInPlan struct {
	QuestID       quest.QuestID
	NextProgress  *quest.Progress
	NextInventory stage.InventoryComponent
	Equipment     stage.EquipmentComponent
}

type Quest struct {
	catalog *quest.Catalog
}

func NewQuest(cat *quest.Catalog) *Quest {
	return &Quest{catalog: cat}
}

func (q *Quest) Name() string { return "quest" }

func (q *Quest) Catalog() *quest.Catalog {
	if q == nil {
		return nil
	}
	return q.catalog
}

func playerQuestState(s *stage.Stage, p *stage.Player) quest.CharacterState {
	if s != nil && s.ECS != nil && p != nil && p.EntityID != uuid.Nil {
		if qc, ok := ecs.Get[stage.QuestComponent](s.ECS, p.EntityID); ok {
			if qc.State.Quests == nil {
				qc.State.Quests = make(map[quest.QuestID]*quest.Progress)
			}
			return qc.State
		}
	}
	if p != nil && p.Quests.Quests != nil {
		return p.Quests
	}
	return quest.NewCharacterState()
}

func setPlayerQuestProgress(s *stage.Stage, p *stage.Player, prog *quest.Progress) {
	if p == nil || prog == nil {
		return
	}
	if p.Quests.Quests == nil {
		p.Quests = quest.NewCharacterState()
	}
	p.Quests.Quests[prog.QuestID] = prog.Clone()

	if s != nil && s.ECS != nil && p.EntityID != uuid.Nil {
		qc, ok := ecs.Get[stage.QuestComponent](s.ECS, p.EntityID)
		if !ok {
			ecs.Set(s.ECS, p.EntityID, stage.QuestComponent{State: p.Quests.Clone()})
			return
		}
		if qc.State.Quests == nil {
			qc.State.Quests = make(map[quest.QuestID]*quest.Progress)
		}
		qc.State.Quests[prog.QuestID] = prog.Clone()
	}
}

func carriedInventory(s *stage.Stage, p *stage.Player) stage.InventoryComponent {
	if s != nil && s.ECS != nil && p != nil && p.EntityID != uuid.Nil {
		if inv, ok := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID); ok {
			return inv.Clone()
		}
	}
	if p != nil {
		return p.Inventory.Clone()
	}
	return stage.NewInventory(stage.DefaultInventoryCapacity)
}

func playerEquipment(s *stage.Stage, p *stage.Player) stage.EquipmentComponent {
	if s != nil && s.ECS != nil && p != nil && p.EntityID != uuid.Nil {
		if eq, ok := ecs.Get[stage.EquipmentComponent](s.ECS, p.EntityID); ok {
			return eq.Clone()
		}
	}
	if p != nil {
		return p.Equipment.Clone()
	}
	return stage.NewEquipment()
}

func clampProgress(value, required int32) int32 {
	if value <= 0 {
		return 0
	}
	if value > required {
		return required
	}
	return value
}

func recomputeInventoryObjectives(def quest.Definition, prog *quest.Progress, inv stage.InventoryComponent) bool {
	if prog == nil || prog.Status != quest.StatusActive {
		return false
	}
	if prog.Objectives == nil {
		prog.Objectives = make(map[quest.ObjectiveID]int32, len(def.Objectives))
	}
	changed := false
	for _, obj := range def.Objectives {
		if obj.Type != quest.ObjectiveCollect && obj.Type != quest.ObjectiveDeliver {
			continue
		}
		next := clampProgress(inv.TotalQuantity(obj.ItemDefID), obj.RequiredCount)
		if prog.Objectives[obj.ID] != next {
			prog.Objectives[obj.ID] = next
			changed = true
		}
	}
	return changed
}

func aggregateDeliveryRequirements(def quest.Definition) ([]item.ItemDefinitionID, map[item.ItemDefinitionID]int32) {
	deliverTotals := make(map[item.ItemDefinitionID]int32)
	var deliverIDs []item.ItemDefinitionID
	for _, obj := range def.Objectives {
		if obj.Type != quest.ObjectiveDeliver {
			continue
		}
		if _, seen := deliverTotals[obj.ItemDefID]; !seen {
			deliverIDs = append(deliverIDs, obj.ItemDefID)
		}
		deliverTotals[obj.ItemDefID] += obj.RequiredCount
	}
	slices.Sort(deliverIDs)
	return deliverIDs, deliverTotals
}

func hasDeliveryItems(inv stage.InventoryComponent, deliverIDs []item.ItemDefinitionID, deliverTotals map[item.ItemDefinitionID]int32) bool {
	for _, defID := range deliverIDs {
		if inv.TotalQuantity(defID) < deliverTotals[defID] {
			return false
		}
	}
	return true
}

// IsAvailable reports whether the player may currently accept questID.
// Missing definitions or inconsistent statuses conservatively return false.
func (q *Quest) IsAvailable(s *stage.Stage, p *stage.Player, questID quest.QuestID) bool {
	if q == nil || q.catalog == nil || p == nil {
		return false
	}
	def, ok := q.catalog.Get(questID)
	if !ok {
		return false
	}
	state := playerQuestState(s, p)
	existing, exists := state.Quests[questID]
	if !exists || existing == nil {
		return true
	}
	switch existing.Status {
	case quest.StatusActive:
		return false
	case quest.StatusCompleted:
		return def.Repeatable
	case quest.StatusAbandoned:
		return true
	default:
		return false
	}
}

// IsActive reports whether the player currently has questID active.
func (q *Quest) IsActive(s *stage.Stage, p *stage.Player, questID quest.QuestID) bool {
	if q == nil || q.catalog == nil || p == nil {
		return false
	}
	if _, ok := q.catalog.Get(questID); !ok {
		return false
	}
	state := playerQuestState(s, p)
	existing, exists := state.Quests[questID]
	return exists && existing != nil && existing.Status == quest.StatusActive
}

// IsReadyToTurnIn reports whether questID is active, has not granted rewards,
// and satisfies all objectives including live carried-inventory requirements.
func (q *Quest) IsReadyToTurnIn(s *stage.Stage, p *stage.Player, questID quest.QuestID) bool {
	if q == nil || q.catalog == nil || p == nil {
		return false
	}
	def, ok := q.catalog.Get(questID)
	if !ok {
		return false
	}
	state := playerQuestState(s, p)
	existing, exists := state.Quests[questID]
	if !exists || existing == nil || existing.Status != quest.StatusActive || existing.RewardGranted {
		return false
	}
	checkProg := existing.Clone()
	inv := carriedInventory(s, p)
	recomputeInventoryObjectives(def, checkProg, inv)
	if !checkProg.IsComplete(def) {
		return false
	}
	deliverIDs, deliverTotals := aggregateDeliveryRequirements(def)
	return hasDeliveryItems(inv, deliverIDs, deliverTotals)
}

// IsCompleted reports whether the player has completed questID.
func (q *Quest) IsCompleted(s *stage.Stage, p *stage.Player, questID quest.QuestID) bool {
	if q == nil || q.catalog == nil || p == nil {
		return false
	}
	if _, ok := q.catalog.Get(questID); !ok {
		return false
	}
	state := playerQuestState(s, p)
	existing, exists := state.Quests[questID]
	return exists && existing != nil && existing.Status == quest.StatusCompleted
}

// Accept validates quest acceptance and builds the candidate active Progress without mutating live state.
// Call CommitProgress after persistence succeeds.
func (q *Quest) Accept(s *stage.Stage, p *stage.Player, questID quest.QuestID, now time.Time) (*quest.Progress, error) {
	if q == nil || q.catalog == nil {
		return nil, quest.ErrQuestNotFound
	}
	def, ok := q.catalog.Get(questID)
	if !ok {
		return nil, quest.ErrQuestNotFound
	}

	state := playerQuestState(s, p)
	if existing, exists := state.Quests[questID]; exists && existing != nil {
		switch existing.Status {
		case quest.StatusActive:
			return nil, quest.ErrQuestAlreadyActive
		case quest.StatusCompleted:
			if !def.Repeatable {
				return nil, quest.ErrQuestAlreadyCompleted
			}
		}
	}

	objs := make(map[quest.ObjectiveID]int32, len(def.Objectives))
	for _, obj := range def.Objectives {
		objs[obj.ID] = 0
	}
	nowUTC := now.UTC()
	prog := &quest.Progress{
		QuestID:       def.ID,
		Status:        quest.StatusActive,
		Objectives:    objs,
		RewardGranted: false,
		AcceptedAt:    nowUTC,
		UpdatedAt:     nowUTC,
	}
	inv := carriedInventory(s, p)
	recomputeInventoryObjectives(def, prog, inv)
	return prog, nil
}

// Abandon validates quest abandonment and builds the candidate abandoned Progress without mutating live state.
// Call CommitProgress after persistence succeeds.
func (q *Quest) Abandon(s *stage.Stage, p *stage.Player, questID quest.QuestID, now time.Time) (*quest.Progress, error) {
	if q == nil || q.catalog == nil {
		return nil, quest.ErrQuestNotFound
	}
	def, ok := q.catalog.Get(questID)
	if !ok {
		return nil, quest.ErrQuestNotFound
	}

	state := playerQuestState(s, p)
	existing, exists := state.Quests[questID]
	if !exists || existing == nil || existing.Status != quest.StatusActive {
		return nil, quest.ErrQuestNotActive
	}

	nowUTC := now.UTC()
	abandoned := existing.Clone()
	abandoned.Status = quest.StatusAbandoned
	abandoned.UpdatedAt = nowUTC
	abandoned.AbandonedAt = &nowUTC
	abandoned.CompletedAt = nil
	abandoned.Objectives = make(map[quest.ObjectiveID]int32, len(def.Objectives))
	for _, obj := range def.Objectives {
		abandoned.Objectives[obj.ID] = 0
	}
	return abandoned, nil
}

func (q *Quest) CommitProgress(s *stage.Stage, p *stage.Player, prog *quest.Progress) {
	setPlayerQuestProgress(s, p, prog)
}

func removeNonStackableInstances(inv *stage.InventoryComponent, defID item.ItemDefinitionID, qty int32) error {
	var available int32
	for _, entry := range inv.Slots {
		if !entry.IsEmpty() && entry.DefinitionID == defID {
			available++
		}
	}
	if available < qty {
		return quest.ErrInsufficientDeliveryItems
	}
	remaining := qty
	for i := len(inv.Slots) - 1; i >= 0 && remaining > 0; i-- {
		if !inv.Slots[i].IsEmpty() && inv.Slots[i].DefinitionID == defID {
			inv.Slots[i] = stage.ItemEntry{}
			remaining--
		}
	}
	return nil
}

// PrepareTurnIn validates completion, delivery items, and net inventory capacity on a cloned inventory
// without mutating live ECS or Player state. Call ApplyTurnIn only after atomic persistence succeeds.
func (q *Quest) PrepareTurnIn(s *stage.Stage, p *stage.Player, questID quest.QuestID, ctx TurnInContext, now time.Time) (TurnInPlan, error) {
	if q == nil || q.catalog == nil {
		return TurnInPlan{}, quest.ErrQuestNotFound
	}
	def, ok := q.catalog.Get(questID)
	if !ok {
		return TurnInPlan{}, quest.ErrQuestNotFound
	}
	if def.TurnInTargetID != "" && ctx.TargetArchetypeID != def.TurnInTargetID {
		return TurnInPlan{}, quest.ErrTurnInTargetRequired
	}
	if s == nil || s.ItemCatalog == nil {
		return TurnInPlan{}, fmt.Errorf("item catalog unavailable")
	}

	state := playerQuestState(s, p)
	existing, exists := state.Quests[questID]
	if !exists || existing == nil {
		return TurnInPlan{}, quest.ErrQuestNotActive
	}
	if existing.Status == quest.StatusCompleted {
		return TurnInPlan{}, quest.ErrQuestAlreadyCompleted
	}
	if existing.RewardGranted {
		return TurnInPlan{}, quest.ErrRewardAlreadyGranted
	}
	if existing.Status != quest.StatusActive {
		return TurnInPlan{}, quest.ErrQuestNotActive
	}

	nextProg := existing.Clone()
	simInv := carriedInventory(s, p)
	eq := playerEquipment(s, p)

	recomputeInventoryObjectives(def, nextProg, simInv)
	if !nextProg.IsComplete(def) {
		return TurnInPlan{}, quest.ErrObjectivesIncomplete
	}

	// Aggregate delivery requirements by item definition ID.
	deliverIDs, deliverTotals := aggregateDeliveryRequirements(def)
	if !hasDeliveryItems(simInv, deliverIDs, deliverTotals) {
		return TurnInPlan{}, quest.ErrInsufficientDeliveryItems
	}

	for _, defID := range deliverIDs {
		itemDef, ok := s.ItemCatalog.Get(defID)
		if !ok {
			return TurnInPlan{}, stage.ErrInvalidItem
		}
		qty := deliverTotals[defID]
		if itemDef.IsStackable() {
			if err := simInv.RemoveStack(defID, qty); err != nil {
				return TurnInPlan{}, quest.ErrInsufficientDeliveryItems
			}
		} else {
			if err := removeNonStackableInstances(&simInv, defID, qty); err != nil {
				return TurnInPlan{}, err
			}
		}
	}

	// Simulate reward insertion directly on simInv so exact net capacity is enforced.
	for _, reward := range def.Rewards {
		itemDef, ok := s.ItemCatalog.Get(reward.ItemDefID)
		if !ok {
			return TurnInPlan{}, stage.ErrInvalidItem
		}
		if itemDef.IsStackable() {
			if !simInv.CanAddStack(itemDef, reward.Quantity) {
				return TurnInPlan{}, quest.ErrInsufficientInventorySpace
			}
			_, rem, err := simInv.AddStack(itemDef, reward.Quantity)
			if err != nil || rem != 0 {
				return TurnInPlan{}, quest.ErrInsufficientInventorySpace
			}
		} else {
			if simInv.EmptySlotCount() < int(reward.Quantity) {
				return TurnInPlan{}, quest.ErrInsufficientInventorySpace
			}
			for range reward.Quantity {
				inst, err := item.NewItemInstance(itemDef)
				if err != nil {
					return TurnInPlan{}, err
				}
				if _, err := simInv.AddInstance(inst, itemDef); err != nil {
					return TurnInPlan{}, quest.ErrInsufficientInventorySpace
				}
			}
		}
	}

	nowUTC := now.UTC()
	nextProg.Status = quest.StatusCompleted
	nextProg.RewardGranted = true
	nextProg.UpdatedAt = nowUTC
	nextProg.CompletedAt = &nowUTC
	nextProg.AbandonedAt = nil

	return TurnInPlan{
		QuestID:       def.ID,
		NextProgress:  nextProg,
		NextInventory: simInv,
		Equipment:     eq,
	}, nil
}

func (q *Quest) ApplyTurnIn(s *stage.Stage, p *stage.Player, plan TurnInPlan) {
	if p == nil || plan.NextProgress == nil {
		return
	}
	invCopy := plan.NextInventory.Clone()
	p.Inventory = invCopy.Clone()
	if s != nil && s.ECS != nil && p.EntityID != uuid.Nil {
		ecs.Set(s.ECS, p.EntityID, invCopy)
	}
	setPlayerQuestProgress(s, p, plan.NextProgress)
}

// OnCreatureKilled computes candidate updated Progress entries without mutating live state.
// Callers must persist each entry and call CommitProgress only after persistence succeeds.
func (q *Quest) OnCreatureKilled(s *stage.Stage, p *stage.Player, victimArchetypeID string, now time.Time) []*quest.Progress {
	if q == nil || q.catalog == nil || p == nil || victimArchetypeID == "" {
		return nil
	}
	state := playerQuestState(s, p)
	var updated []*quest.Progress
	nowUTC := now.UTC()
	for _, qid := range state.SortedIDs() {
		prog := state.Quests[qid]
		if prog == nil || prog.Status != quest.StatusActive {
			continue
		}
		def, ok := q.catalog.Get(qid)
		if !ok {
			continue
		}
		next := prog.Clone()
		if next.Objectives == nil {
			next.Objectives = make(map[quest.ObjectiveID]int32, len(def.Objectives))
		}
		changed := false
		for _, obj := range def.Objectives {
			if obj.Type != quest.ObjectiveKill || obj.TargetArchetypeID != victimArchetypeID {
				continue
			}
			cur := next.Objectives[obj.ID]
			if cur < obj.RequiredCount {
				next.Objectives[obj.ID] = cur + 1
				changed = true
			}
		}
		if changed {
			next.UpdatedAt = nowUTC
			updated = append(updated, next)
		}
	}
	return updated
}

// SyncInventoryObjectives computes candidate updated Progress entries from carried inventory
// without mutating live state. Callers must persist each entry and call CommitProgress only after persistence succeeds.
func (q *Quest) SyncInventoryObjectives(s *stage.Stage, p *stage.Player, now time.Time) []*quest.Progress {
	if q == nil || q.catalog == nil || p == nil {
		return nil
	}
	state := playerQuestState(s, p)
	inv := carriedInventory(s, p)
	var updated []*quest.Progress
	nowUTC := now.UTC()
	for _, qid := range state.SortedIDs() {
		prog := state.Quests[qid]
		if prog == nil || prog.Status != quest.StatusActive {
			continue
		}
		def, ok := q.catalog.Get(qid)
		if !ok {
			continue
		}
		next := prog.Clone()
		if recomputeInventoryObjectives(def, next, inv) {
			next.UpdatedAt = nowUTC
			updated = append(updated, next)
		}
	}
	return updated
}

// OnEntityInteracted computes candidate updated Progress entries matching an authored target archetype ID
// without mutating live state. Callers must persist each entry and call CommitProgress only after persistence succeeds.
func (q *Quest) OnEntityInteracted(s *stage.Stage, p *stage.Player, targetArchetypeID string, now time.Time) []*quest.Progress {
	if q == nil || q.catalog == nil || p == nil || targetArchetypeID == "" {
		return nil
	}
	state := playerQuestState(s, p)
	var updated []*quest.Progress
	nowUTC := now.UTC()
	for _, qid := range state.SortedIDs() {
		prog := state.Quests[qid]
		if prog == nil || prog.Status != quest.StatusActive {
			continue
		}
		def, ok := q.catalog.Get(qid)
		if !ok {
			continue
		}
		next := prog.Clone()
		if next.Objectives == nil {
			next.Objectives = make(map[quest.ObjectiveID]int32, len(def.Objectives))
		}
		changed := false
		for _, obj := range def.Objectives {
			if obj.Type != quest.ObjectiveInteract || obj.TargetID != targetArchetypeID {
				continue
			}
			cur := next.Objectives[obj.ID]
			if cur < obj.RequiredCount {
				next.Objectives[obj.ID] = cur + 1
				changed = true
			}
		}
		if changed {
			next.UpdatedAt = nowUTC
			updated = append(updated, next)
		}
	}
	return updated
}
