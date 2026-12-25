package quest

import (
	"slices"
	"time"
)

type Progress struct {
	QuestID       QuestID
	Status        Status
	Objectives    map[ObjectiveID]int32
	RewardGranted bool
	AcceptedAt    time.Time
	UpdatedAt     time.Time
	CompletedAt   *time.Time
	AbandonedAt   *time.Time
}

func (p *Progress) Clone() *Progress {
	if p == nil {
		return nil
	}
	objs := make(map[ObjectiveID]int32, len(p.Objectives))
	for k, v := range p.Objectives {
		objs[k] = v
	}
	var completedAt *time.Time
	if p.CompletedAt != nil {
		t := *p.CompletedAt
		completedAt = &t
	}
	var abandonedAt *time.Time
	if p.AbandonedAt != nil {
		t := *p.AbandonedAt
		abandonedAt = &t
	}
	return &Progress{
		QuestID:       p.QuestID,
		Status:        p.Status,
		Objectives:    objs,
		RewardGranted: p.RewardGranted,
		AcceptedAt:    p.AcceptedAt,
		UpdatedAt:     p.UpdatedAt,
		CompletedAt:   completedAt,
		AbandonedAt:   abandonedAt,
	}
}

func (p *Progress) ObjectiveCount(id ObjectiveID) int32 {
	if p == nil || p.Objectives == nil {
		return 0
	}
	return p.Objectives[id]
}

func (p *Progress) IsComplete(def Definition) bool {
	if p == nil || len(def.Objectives) == 0 {
		return false
	}
	for _, obj := range def.Objectives {
		if p.ObjectiveCount(obj.ID) < obj.RequiredCount {
			return false
		}
	}
	return true
}

type CharacterState struct {
	Quests map[QuestID]*Progress
}

func NewCharacterState() CharacterState {
	return CharacterState{
		Quests: make(map[QuestID]*Progress),
	}
}

func (s CharacterState) Clone() CharacterState {
	out := CharacterState{
		Quests: make(map[QuestID]*Progress, len(s.Quests)),
	}
	for id, p := range s.Quests {
		if p != nil {
			out.Quests[id] = p.Clone()
		}
	}
	return out
}

func (s CharacterState) SortedIDs() []QuestID {
	if len(s.Quests) == 0 {
		return nil
	}
	ids := make([]QuestID, 0, len(s.Quests))
	for id := range s.Quests {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
