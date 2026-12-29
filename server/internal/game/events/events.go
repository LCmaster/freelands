package events

import "github.com/google/uuid"

type RejectionCode uint8

const (
	RejectionInvalidStageState RejectionCode = iota + 1
	RejectionStageNotFound
	RejectionEntityNotFound
	RejectionCannotMove
	RejectionNotInteractable
	RejectionOutOfRange
	RejectionInternal
	RejectionRateLimited
	RejectionServerBusy
)

type ActionRejected struct {
	SessionID     uuid.UUID
	CorrelationID string
	Code          RejectionCode
	Message       string
}

type SessionRejected struct {
	SessionID uuid.UUID
	Code      RejectionCode
	Message   string
}
