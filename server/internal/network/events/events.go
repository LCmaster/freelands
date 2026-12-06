package events

import "github.com/google/uuid"

type SessionID = uuid.UUID

func NewSessionID() SessionID {
	return uuid.New()
}

type SessionConnected struct {
	SessionID SessionID
	AccountID uuid.UUID
	Username  string
}

type SessionDisconnected struct {
	SessionID SessionID
	AccountID uuid.UUID
}
