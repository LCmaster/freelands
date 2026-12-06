package stage

type MovementStartedEvent struct {
	StageID     StageID
	EntityID    EntityID
	Destination Vec3
	Path        []Vec3
}

type DoorOpenedEvent struct {
	StageID  StageID
	PlayerID PlayerID
	DoorID   EntityID
}

type DoorClosedEvent struct {
	StageID  StageID
	PlayerID PlayerID
	DoorID   EntityID
}

type DoorLockedEvent struct {
	StageID  StageID
	PlayerID PlayerID
	DoorID   EntityID
	Message  string
}

type NPCSpokeEvent struct {
	StageID  StageID
	PlayerID PlayerID
	NPCID    EntityID
	Message  string
}

type StageTransitionEvent struct {
	FromStage     *Stage
	PlayerID      PlayerID
	TargetID      EntityID
	TargetStageID StageID
	TargetSpawn   SpawnPointID
}
