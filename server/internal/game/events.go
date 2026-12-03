package game

import "github.com/LCmaster/freelands/server/internal/ecs"

type MovementStartedEvent struct {
	StageID     StageID
	EntityID    ecs.EntityID
	Destination Vec3
	Path        []Vec3
}

type DoorOpenedEvent struct {
	StageID  StageID
	PlayerID PlayerID
	DoorID   ecs.EntityID
}

type DoorClosedEvent struct {
	StageID  StageID
	PlayerID PlayerID
	DoorID   ecs.EntityID
}

type DoorLockedEvent struct {
	StageID  StageID
	PlayerID PlayerID
	DoorID   ecs.EntityID
	Message  string
}

type NPCSpokeEvent struct {
	StageID  StageID
	PlayerID PlayerID
	NPCID    ecs.EntityID
	Message  string
}

type StageTransitionEvent struct {
	FromStage     *Stage
	PlayerID      PlayerID
	TargetID      ecs.EntityID
	TargetStageID StageID
	TargetSpawn   SpawnPointID
}
