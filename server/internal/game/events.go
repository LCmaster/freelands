package game

import (
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

type DoorOpenedEvent struct {
	PlayerID  PlayerID
	RequestID string
	DoorID    ecs.EntityID
}

type DoorClosedEvent struct {
	PlayerID  PlayerID
	RequestID string
	DoorID    ecs.EntityID
}

type DoorLockedEvent struct {
	PlayerID  PlayerID
	RequestID string
	DoorID    ecs.EntityID
	Message   string
}

type NPCSpokeEvent struct {
	PlayerID  PlayerID
	RequestID string
	NPCID     ecs.EntityID
	Message   string
}

type StageTransitionEvent struct {
	FromStage     *Stage
	PlayerID      PlayerID
	RequestID     string
	Action        string
	TargetID      ecs.EntityID
	TargetStageID StageID
	TargetSpawn   SpawnPointID
}

type ActionErrorEvent struct {
	PlayerID  PlayerID
	RequestID string
	Code      protocol.ErrorCode
	Message   string
}
