package stage

import (
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
)

type DisciplinesComponent struct {
	Disciplines progression.Disciplines `json:"disciplines"`
}

func (DisciplinesComponent) ComponentName() string { return "disciplines" }

type ProgressionComponent struct {
	State progression.CharacterState
}

func (ProgressionComponent) ComponentName() string { return "progression" }

type QuestComponent struct {
	State quest.CharacterState
}

func (QuestComponent) ComponentName() string { return "quests" }

type ContemplationComponent struct {
	Radius float64 `json:"radius"`
}

func (ContemplationComponent) ComponentName() string { return "contemplation" }
