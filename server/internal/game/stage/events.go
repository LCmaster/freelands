package stage

import (
	"github.com/LCmaster/freelands/server/internal/character"
)

type MovementStartedEvent struct {
	StageID     StageID
	EntityID    EntityID
	Destination Vec3
	Path        []Vec3
}

type DoorOpenedEvent struct {
	StageID     StageID
	CharacterID character.CharacterID
	DoorID      EntityID
}

type DoorClosedEvent struct {
	StageID     StageID
	CharacterID character.CharacterID
	DoorID      EntityID
}

type DoorLockedEvent struct {
	StageID     StageID
	CharacterID character.CharacterID
	DoorID      EntityID
	Message     string
}

type NPCSpokeEvent struct {
	StageID     StageID
	CharacterID character.CharacterID
	NPCID       EntityID
	Message     string
}

type DamageEvent struct {
	StageID    StageID
	Target     EntityID
	Source     EntityID
	RawAmount  float64
	FromAttack bool
}

type AttackEvent struct {
	StageID StageID
	Target  EntityID
	Source  EntityID
}

type AttackStartedEvent struct {
	StageID  StageID
	SourceID EntityID
	TargetID EntityID
}

type AttackExecutedEvent struct {
	StageID  StageID
	SourceID EntityID
	TargetID EntityID
	Damage   int32
}

type AttackStoppedEvent struct {
	StageID  StageID
	SourceID EntityID
	TargetID EntityID
}

type EntityDiedEvent struct {
	StageID        StageID
	EntityID       EntityID
	KillerEntityID EntityID
}

type EntityDamagedEvent struct {
	StageID  StageID
	EntityID EntityID
	SourceID EntityID
	Damage   int32
}

type StageTransitionEvent struct {
	FromStage     *Stage
	CharacterID   character.CharacterID
	TargetID      EntityID
	TargetStageID StageID
	TargetSpawn   SpawnPointID
}

type PlayerRespawnEvent struct {
	CharacterID  character.CharacterID
	EntityID     EntityID
	FromStage    *Stage
	ToStageID    StageID
	ToSpawnPoint SpawnPointID
}
