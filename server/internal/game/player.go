package game

import (
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type PlayerID uuid.UUID

type Player struct {
	ID       PlayerID
	EntityID EntityID
}

type Connection struct {
	ID       uuid.UUID
	PlayerID PlayerID

	Outbound chan protocol.Message
}

type PlayerSession struct {
	PlayerID     PlayerID
	ConnectionID uuid.UUID
	StageID      StageID
	State        string
}
