package game

import (
	"errors"
	"log/slog"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
	"github.com/google/uuid"
)

type PlayerRequest struct {
	Stage    *Stage
	PlayerID PlayerID
	EntityID ecs.EntityID
}

type TargetRequest struct {
	PlayerRequest
	TargetID ecs.EntityID
}

type HandshakeCommand struct {
	ClientID   ClientID
	PlayerName string
}

func (HandshakeCommand) CommandName() string { return protocol.ActionHandshake }

type StageLoadedCommand struct {
	ClientID ClientID
	StageID  StageID
}

func (StageLoadedCommand) CommandName() string { return protocol.ActionStageLoaded }

type ChatCommand struct {
	Stage  *Stage
	Player *Player
	Text   string
}

func (ChatCommand) CommandName() string { return protocol.ActionChatMessage }

type MoveCommand struct {
	Stage    *Stage
	EntityID ecs.EntityID
	X        float64
	Z        float64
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
	guard    messageGuard
	decode   func(client *Client, stage *Stage, msg protocol.Message) (command.Command, error)
	onResult func(w *World, client *Client, stage *Stage, reqID string, cmd command.Command, err error)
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
				ClientID:   client.ID,
				PlayerName: req.PlayerName,
			}, nil
		},
		onResult: func(w *World, client *Client, _ *Stage, reqID string, _ command.Command, err error) {
			if err != nil {
				w.sendCommandError(client, protocol.ActionHandshake, reqID, err)
				return
			}
			w.sendHandshakeSuccess(client, reqID)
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
				ClientID: client.ID,
				StageID:  StageID(parsedID),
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
		guard:  guardActiveStage,
		decode: decodeMoveCommand,
		onResult: func(w *World, client *Client, _ *Stage, reqID string, _ command.Command, err error) {
			if err != nil {
				w.sendCommandError(client, protocol.ActionPlayerMove, reqID, err)
				return
			}
			resp, encErr := protocol.NewResponse(protocol.ActionPlayerMove, reqID, protocol.MoveResponsePayload{
				Success: true,
			})
			if encErr != nil {
				slog.Error("Failed to encode move response", slog.Any("error", encErr))
				return
			}
			client.Send(resp)
		},
	},
	protocol.ActionDoorOpen: {
		guard: guardActiveStage,
		decode: targetCommandDecoder(func(req TargetRequest) command.Command {
			return DoorOpenCommand{TargetRequest: req}
		}),
		onResult: func(w *World, client *Client, _ *Stage, reqID string, cmd command.Command, err error) {
			doorCmd := cmd.(DoorOpenCommand)
			if err != nil {
				var lockedErr *DoorLockedError
				if errors.As(err, &lockedErr) {
					w.sendInteractResponse(client, protocol.ActionDoorOpen, reqID, doorCmd.TargetID, false, lockedErr.Message)
					return
				}
				w.sendCommandError(client, protocol.ActionDoorOpen, reqID, err)
				return
			}
			w.sendInteractResponse(client, protocol.ActionDoorOpen, reqID, doorCmd.TargetID, true, "")
		},
	},
	protocol.ActionDoorClose: {
		guard: guardActiveStage,
		decode: targetCommandDecoder(func(req TargetRequest) command.Command {
			return DoorCloseCommand{TargetRequest: req}
		}),
		onResult: func(w *World, client *Client, _ *Stage, reqID string, cmd command.Command, err error) {
			doorCmd := cmd.(DoorCloseCommand)
			if err != nil {
				w.sendCommandError(client, protocol.ActionDoorClose, reqID, err)
				return
			}
			w.sendInteractResponse(client, protocol.ActionDoorClose, reqID, doorCmd.TargetID, true, "")
		},
	},
	protocol.ActionNPCTalk: {
		guard: guardActiveStage,
		decode: targetCommandDecoder(func(req TargetRequest) command.Command {
			return NPCTalkCommand{TargetRequest: req}
		}),
		onResult: func(w *World, client *Client, stage *Stage, reqID string, cmd command.Command, err error) {
			talkCmd := cmd.(NPCTalkCommand)
			if err != nil {
				w.sendCommandError(client, protocol.ActionNPCTalk, reqID, err)
				return
			}
			var greeting string
			if stage != nil {
				if dlg, ok := ecs.Get[DialogueComponent](stage.ECS, talkCmd.TargetID); ok {
					greeting = dlg.Greeting
				}
			}
			w.sendInteractResponse(client, protocol.ActionNPCTalk, reqID, talkCmd.TargetID, true, greeting)
		},
	},
}

func decodeMoveCommand(client *Client, stage *Stage, msg protocol.Message) (command.Command, error) {
	req, err := protocol.DecodePayload[protocol.MoveRequestPayload](msg)
	if err != nil {
		return nil, err
	}
	return MoveCommand{
		Stage:    stage,
		EntityID: client.Player.EntityID,
		X:        *req.X,
		Z:        *req.Z,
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
				Stage:    stage,
				PlayerID: client.Player.ID,
				EntityID: client.Player.EntityID,
			},
			TargetID: targetID,
		}), nil
	}
}
