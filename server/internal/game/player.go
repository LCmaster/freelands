package game

import (
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type PlayerID uuid.UUID

func NewPlayerID() PlayerID {
	return PlayerID(uuid.New())
}

func (id PlayerID) String() string {
	return uuid.UUID(id).String()
}

func (id PlayerID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

type Player struct {
	ID       PlayerID
	Name     string
	EntityID EntityID
}

type ConnectionID uuid.UUID

func NewConnectionID() ConnectionID {
	return ConnectionID(uuid.New())
}

func (id ConnectionID) String() string {
	return uuid.UUID(id).String()
}

func (id ConnectionID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

type Connection struct {
	ID        ConnectionID
	PlayerID  PlayerID
	Reliable  chan protocol.Message
	Snapshots chan protocol.Message
}

func NewConnection(reliableBuf int) *Connection {
	if reliableBuf <= 0 {
		reliableBuf = 64
	}
	return &Connection{
		ID:        NewConnectionID(),
		Reliable:  make(chan protocol.Message, reliableBuf),
		Snapshots: make(chan protocol.Message, 1),
	}
}

func (c *Connection) Send(msg protocol.Message) bool {
	select {
	case c.Reliable <- msg:
		return true
	default:
		return false
	}
}

func (c *Connection) SendSnapshot(msg protocol.Message) {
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

func (c *Connection) ClearSnapshot() {
	select {
	case <-c.Snapshots:
	default:
	}
}

const (
	SessionStateConnected    = "connected"
	SessionStateStageLoaded  = "stage.loaded"
	SessionStateStageLoading = "stage.loading"
)

type PlayerSession struct {
	PlayerID       PlayerID
	ConnectionID   ConnectionID
	StageID        StageID
	PendingStageID StageID
	PendingSpawn   SpawnPointID
	State          string
}
