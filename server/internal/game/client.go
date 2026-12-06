package game

import (
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	"github.com/google/uuid"
)

type ClientID uuid.UUID

func NewClientID() ClientID {
	return ClientID(uuid.New())
}

func (id ClientID) String() string {
	return uuid.UUID(id).String()
}

const (
	ClientStateStageLoaded  = "stage.loaded"
	ClientStateStageLoading = "stage.loading"
)

type Client struct {
	ID ClientID

	Reliable  chan protocol.Message
	Snapshots chan protocol.Message

	Player         *Player
	StageID        StageID
	PendingStageID StageID
	PendingSpawn   SpawnPointID
	State          string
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

func (c *Client) Send(msg protocol.Message) bool {
	select {
	case c.Reliable <- msg:
		return true
	default:
		return false
	}
}

func (c *Client) SendSnapshot(msg protocol.Message) {
	select {
	case c.Snapshots <- msg:
	default:
		select {
		case <-c.Snapshots:
		default:
		}
		select {
		case c.Snapshots <- msg:
		default:
		}
	}
}
