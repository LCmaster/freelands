package events

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/google/uuid"
)

type SessionID = uuid.UUID

func NewSessionID() SessionID {
	return uuid.New()
}

type SessionConnected struct {
	SessionID SessionID
	AccountID uuid.UUID
	Character character.Character
}

type SessionDisconnected struct {
	SessionID SessionID
	AccountID uuid.UUID
}
