package events

import "github.com/google/uuid"

type NPCTalkRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type DialogueChooseRequested struct {
	SessionID         uuid.UUID
	CorrelationID     string
	DialogueSessionID string
	NPCID             uuid.UUID
	NodeID            string
	ResponseID        string
}

type DialogueCloseRequested struct {
	SessionID         uuid.UUID
	CorrelationID     string
	DialogueSessionID string
}

type DialogueResponseOptionView struct {
	ID   string
	Text string
}

type DialogueStateUpdated struct {
	SessionID         uuid.UUID
	DialogueSessionID string
	NPCID             uuid.UUID
	NPCName           string
	NodeID            string
	Text              string
	Responses         []DialogueResponseOptionView
	IsTerminal        bool
}

type DialogueEnded struct {
	SessionID         uuid.UUID
	DialogueSessionID string
	Reason            string
}
