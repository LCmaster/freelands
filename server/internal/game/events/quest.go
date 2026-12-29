package events

import "github.com/google/uuid"

type QuestAcceptRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	QuestID       string
}

type QuestAbandonRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	QuestID       string
}

type QuestCompleteRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	QuestID       string
}

type QuestObjectiveView struct {
	ID          string
	Type        string
	Description string
	Current     int32
	Required    int32
	Completed   bool
}

type QuestRewardView struct {
	ItemDefID string
	Name      string
	Quantity  int32
}

type QuestEntryView struct {
	QuestID       string
	Title         string
	Description   string
	Status        string
	Repeatable    bool
	RewardGranted bool
	CanComplete   bool
	Objectives    []QuestObjectiveView
	Rewards       []QuestRewardView
}

type QuestStateUpdated struct {
	SessionID uuid.UUID
	Quests    []QuestEntryView
}

type QuestUpdated struct {
	SessionID uuid.UUID
	Quest     QuestEntryView
}

type QuestCompleted struct {
	SessionID uuid.UUID
	Quest     QuestEntryView
}

type QuestAbandoned struct {
	SessionID uuid.UUID
	QuestID   string
	Quest     QuestEntryView
}
