package game

import (
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/google/uuid"
)

type PlayerID uuid.UUID

func NewPlayerID() PlayerID {
	return PlayerID(uuid.New())
}

func (id PlayerID) String() string {
	return uuid.UUID(id).String()
}

func (id PlayerID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

type Player struct {
	ID       PlayerID
	Name     string
	EntityID ecs.EntityID
}
