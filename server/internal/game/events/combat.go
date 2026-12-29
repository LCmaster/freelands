package events

import "github.com/google/uuid"

type TargetAttackRequested struct {
	SessionID     uuid.UUID
	CorrelationID string
	TargetID      uuid.UUID
}

type EntityDied struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	EntityID   uuid.UUID
	KillerID   uuid.UUID
}

type AttackStarted struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	AttackerID uuid.UUID
	TargetID   uuid.UUID
}

type AttackExecuted struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	AttackerID uuid.UUID
	TargetID   uuid.UUID
	Damage     int32
}

type AttackStopped struct {
	Recipients []uuid.UUID
	StageID    uuid.UUID
	AttackerID uuid.UUID
	TargetID   uuid.UUID
}
