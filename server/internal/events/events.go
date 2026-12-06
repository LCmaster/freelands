package events

import (
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type ClientID uuid.UUID

func NewClientID() ClientID {
	return ClientID(uuid.New())
}

func (id ClientID) String() string {
	return uuid.UUID(id).String()
}

func (id ClientID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

type ClientConnected struct {
	ClientID  ClientID
	AccountID uuid.UUID
	Username  string
}

type ClientMessage struct {
	ClientID ClientID
	Message  protocol.Message
}

type ClientDisconnected struct {
	ClientID  ClientID
	AccountID uuid.UUID
}

type SendMessage struct {
	ClientID ClientID
	Message  protocol.Message
}

type SendSnapshot struct {
	ClientID ClientID
	Message  protocol.Message
}
