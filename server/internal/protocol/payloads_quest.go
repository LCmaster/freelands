package protocol

import "strings"

type QuestActionRequestPayload struct {
	QuestID string `json:"quest_id"`
}

func (p *QuestActionRequestPayload) Validate() error {
	id := strings.TrimSpace(p.QuestID)
	if id == "" {
		return &ProtocolError{Code: ErrInvalidPayload, Message: "quest_id is required."}
	}
	p.QuestID = id
	return nil
}

type QuestObjectiveSnapshot struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Current     int32  `json:"current"`
	Required    int32  `json:"required"`
	Completed   bool   `json:"completed"`
}

type QuestRewardSnapshot struct {
	ItemDefID string `json:"item_def_id"`
	Name      string `json:"name"`
	Quantity  int32  `json:"quantity"`
}

type QuestEntrySnapshot struct {
	QuestID       string                   `json:"quest_id"`
	Title         string                   `json:"title"`
	Description   string                   `json:"description"`
	Status        string                   `json:"status"`
	Repeatable    bool                     `json:"repeatable"`
	RewardGranted bool                     `json:"reward_granted"`
	CanComplete   bool                     `json:"can_complete"`
	Objectives    []QuestObjectiveSnapshot `json:"objectives"`
	Rewards       []QuestRewardSnapshot    `json:"rewards"`
}

type QuestStatePayload struct {
	Quests []QuestEntrySnapshot `json:"quests"`
}

type QuestUpdatedPayload struct {
	Quest QuestEntrySnapshot `json:"quest"`
}

type QuestCompletedPayload struct {
	Quest QuestEntrySnapshot `json:"quest"`
}

type QuestAbandonedPayload struct {
	QuestID string             `json:"quest_id"`
	Quest   QuestEntrySnapshot `json:"quest"`
}
