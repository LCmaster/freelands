package stage

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

type DamageEvent struct {
	ActionID         uuid.UUID
	StageID          StageID
	Target           ecs.EntityID
	Source           ecs.EntityID
	RawAmount        float64
	ArmorPenetration float64
	WeaponDiscipline progression.DisciplineID
	FromAttack       bool
}

type AttackStartedEvent struct {
	StageID  StageID
	SourceID ecs.EntityID
	TargetID ecs.EntityID
}

type AttackExecutedEvent struct {
	ActionID         uuid.UUID
	StageID          StageID
	SourceID         ecs.EntityID
	TargetID         ecs.EntityID
	Damage           int32
	WeaponDiscipline progression.DisciplineID
	Lethal           bool
}

type AttackStoppedEvent struct {
	StageID  StageID
	SourceID ecs.EntityID
	TargetID ecs.EntityID
}

type EntityDiedEvent struct {
	ActionID         uuid.UUID
	StageID          StageID
	EntityID         ecs.EntityID
	KillerEntityID   ecs.EntityID
	WeaponDiscipline progression.DisciplineID
	ArchetypeID      string
	Kind             EntityKind
}

type EntityDamagedEvent struct {
	StageID  StageID
	EntityID ecs.EntityID
	SourceID ecs.EntityID
	Damage   int32
}

type StageTransitionEvent struct {
	FromStage     *Stage
	CharacterID   character.CharacterID
	TargetID      ecs.EntityID
	TargetStageID StageID
	TargetSpawn   SpawnPointID
}

type PlayerRespawnEvent struct {
	CharacterID  character.CharacterID
	EntityID     ecs.EntityID
	FromStage    *Stage
	ToStageID    StageID
	ToSpawnPoint SpawnPointID
}
