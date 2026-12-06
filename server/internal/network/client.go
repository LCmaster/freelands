package network

import (
	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/LCmaster/freelands/server/internal/network/protocol"
)

type ClientID uuid.UUID

type Client struct {
	// This ID will serve as player ID
	ID   ClientID
	Conn *websocket.Conn

	Reliable  chan protocol.Message
	Snapshots chan protocol.Message
}

func NewClientID() ClientID {
	return ClientID(uuid.New())
}

func (id ClientID) String() string {
	return uuid.UUID(id).String()
}

func NewClient(reliableBuf int) *Client {
	if reliableBuf <= 0 {
		reliableBuf = 64
	}
	return &Client{
		ID:        NewClientID(),
		Reliable:  make(chan protocol.Message, reliableBuf),
		Snapshots: make(chan protocol.Message, 1),
	}
}
