package game

import "errors"

var (
	ErrCannotMove         = errors.New("entity cannot move")
	ErrEntityNotFound     = errors.New("entity not found")
	ErrNotInteractable    = errors.New("target is not interactable")
	ErrOutOfRange         = errors.New("target is out of range")
	ErrDoorLocked         = errors.New("door is locked")
	ErrClientDisconnected = errors.New("client disconnected")
)

type DoorLockedError struct {
	Message string
}

func (e *DoorLockedError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return ErrDoorLocked.Error()
}

func (e *DoorLockedError) Unwrap() error {
	return ErrDoorLocked
}
