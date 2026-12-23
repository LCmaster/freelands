package stage

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/progression"
)

type DamageEvent struct {
	StageID          StageID
	Target           EntityID
	Source           EntityID
	RawAmount        float64
	ArmorPenetration float64
	WeaponDiscipline progression.DisciplineID
	FromAttack       bool
}

type AttackStartedEvent struct {
	StageID  StageID
	SourceID EntityID
	TargetID EntityID
}

type AttackExecutedEvent struct {
	StageID          StageID
	SourceID         EntityID
	TargetID         EntityID
	Damage           int32
	WeaponDiscipline progression.DisciplineID
}

type AttackStoppedEvent struct {
	StageID  StageID
	SourceID EntityID
	TargetID EntityID
}

type EntityDiedEvent struct {
	StageID          StageID
	EntityID         EntityID
	KillerEntityID   EntityID
	WeaponDiscipline progression.DisciplineID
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
