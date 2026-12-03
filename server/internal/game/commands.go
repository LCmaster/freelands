package game

import (
	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type PlayerRequest struct {
	Stage     *Stage
	PlayerID  PlayerID
	EntityID  ecs.EntityID
	RequestID string
}

func (r PlayerRequest) PlayerMeta() PlayerRequest {
	return r
}

type PlayerCommand interface {
	command.Command
	PlayerMeta() PlayerRequest
}

type TargetRequest struct {
	PlayerRequest
	TargetID ecs.EntityID
}

type HandshakeCommand struct {
	Client     *Client
	RequestID  string
	PlayerName string
}

func (HandshakeCommand) CommandName() string { return protocol.ActionHandshake }

type StageLoadedCommand struct {
	Client  *Client
	StageID StageID
}

func (StageLoadedCommand) CommandName() string { return protocol.ActionStageLoaded }

type ChatCommand struct {
	Stage  *Stage
	Player *Player
	Text   string
}

func (ChatCommand) CommandName() string { return protocol.ActionChatMessage }

type MoveCommand struct {
	PlayerRequest
	X float64
	Z float64
}

func (MoveCommand) CommandName() string { return protocol.ActionPlayerMove }

type DoorOpenCommand struct {
	TargetRequest
}

func (DoorOpenCommand) CommandName() string { return protocol.ActionDoorOpen }

type DoorCloseCommand struct {
	TargetRequest
}

func (DoorCloseCommand) CommandName() string { return protocol.ActionDoorClose }

type NPCTalkCommand struct {
	TargetRequest
}

func (NPCTalkCommand) CommandName() string { return protocol.ActionNPCTalk }

type messageGuard uint8

const (
	guardNone messageGuard = iota
	guardSession
	guardActiveStage
)

type actionRoute struct {
	guard       messageGuard
	stageScoped bool
	decode      func(client *Client, stage *Stage, msg protocol.Message) (command.Command, error)
}

var actionRoutes = map[string]actionRoute{
	protocol.ActionHandshake: {
		guard: guardNone,
		decode: func(client *Client, _ *Stage, msg protocol.Message) (command.Command, error) {
			req, err := protocol.DecodePayload[protocol.HandshakeRequestPayload](msg)
			if err != nil {
				return nil, err
			}
			return HandshakeCommand{
				Client:     client,
				RequestID:  msg.RequestID,
				PlayerName: req.PlayerName,
			}, nil
		},
	},
	protocol.ActionStageLoaded: {
		guard: guardSession,
		decode: func(client *Client, _ *Stage, msg protocol.Message) (command.Command, error) {
			req, err := protocol.DecodePayload[protocol.StageLoadedPayload](msg)
			if err != nil {
				return nil, err
			}
			parsedID, parseErr := uuid.Parse(req.StageID)
			if parseErr != nil {
				return nil, &protocol.ProtocolError{Code: protocol.ErrInvalidPayload, Message: "stage_id must be a valid UUID."}
			}
			return StageLoadedCommand{
				Client:  client,
				StageID: StageID(parsedID),
			}, nil
		},
	},
	protocol.ActionChatMessage: {
		guard: guardActiveStage,
		decode: func(client *Client, stage *Stage, msg protocol.Message) (command.Command, error) {
			req, err := protocol.DecodePayload[protocol.ChatSendPayload](msg)
			if err != nil {
				return nil, err
			}
			return ChatCommand{
				Stage:  stage,
				Player: client.Player,
				Text:   req.Text,
			}, nil
		},
	},
	protocol.ActionPlayerMove: {
		guard:       guardActiveStage,
		stageScoped: true,
		decode:      decodeMoveCommand,
	},
	protocol.ActionDoorOpen: {
		guard:       guardActiveStage,
		stageScoped: true,
		decode: targetCommandDecoder(func(req TargetRequest) command.Command {
			return DoorOpenCommand{TargetRequest: req}
		}),
	},
	protocol.ActionDoorClose: {
		guard:       guardActiveStage,
		stageScoped: true,
		decode: targetCommandDecoder(func(req TargetRequest) command.Command {
			return DoorCloseCommand{TargetRequest: req}
		}),
	},
	protocol.ActionNPCTalk: {
		guard:       guardActiveStage,
		stageScoped: true,
		decode: targetCommandDecoder(func(req TargetRequest) command.Command {
			return NPCTalkCommand{TargetRequest: req}
		}),
	},
}

func decodeMoveCommand(client *Client, stage *Stage, msg protocol.Message) (command.Command, error) {
	req, err := protocol.DecodePayload[protocol.MoveRequestPayload](msg)
	if err != nil {
		return nil, err
	}
	return MoveCommand{
		PlayerRequest: PlayerRequest{
			Stage:     stage,
			PlayerID:  client.Player.ID,
			EntityID:  client.Player.EntityID,
			RequestID: msg.RequestID,
		},
		X: *req.X,
		Z: *req.Z,
	}, nil
}

func decodeTargetUUID(msg protocol.Message) (ecs.EntityID, error) {
	req, err := protocol.DecodePayload[protocol.InteractRequestPayload](msg)
	if err != nil {
		return uuid.Nil, err
	}

	targetUUID, parseErr := uuid.Parse(req.TargetID)
	if parseErr != nil {
		return uuid.Nil, &protocol.ProtocolError{Code: protocol.ErrInvalidPayload, Message: "target_id must be a valid UUID."}
	}
	return targetUUID, nil
}

func targetCommandDecoder(wrap func(TargetRequest) command.Command) func(*Client, *Stage, protocol.Message) (command.Command, error) {
	return func(client *Client, stage *Stage, msg protocol.Message) (command.Command, error) {
		targetID, err := decodeTargetUUID(msg)
		if err != nil {
			return nil, err
		}
		return wrap(TargetRequest{
			PlayerRequest: PlayerRequest{
				Stage:     stage,
				PlayerID:  client.Player.ID,
				EntityID:  client.Player.EntityID,
				RequestID: msg.RequestID,
			},
			TargetID: targetID,
		}), nil
	}
}
