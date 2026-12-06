package game

import (
	"errors"
	"log/slog"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/event"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
)

type pendingResponse struct {
	clientID  ClientID
	action    string
	requestID string
	stage     *Stage
	cmd       command.Command
	reply     <-chan error
	onResult  func(w *World, client *Client, stage *Stage, reqID string, cmd command.Command, err error)
}

func (w *World) handleMessage(clientID ClientID, msg protocol.Message) {
	client, ok := w.clients[clientID]
	if !ok {
		return
	}

	if msg.Type != protocol.MsgRequest {
		client.Send(protocol.NewError(msg.RequestID, protocol.ErrInvalidMessage, "Expected a request message."))
		return
	}

	route, ok := actionRoutes[msg.Action]
	if !ok {
		client.Send(protocol.NewError(msg.RequestID, protocol.ErrUnknownAction, "Unsupported action."))
		return
	}

	var stage *Stage
	switch route.guard {
	case guardSession:
		if err := w.requireSession(client); err != nil {
			w.sendCommandError(client, msg.Action, msg.RequestID, err)
			return
		}
	case guardActiveStage:
		var err error
		stage, err = w.requireActiveStage(client)
		if err != nil {
			w.sendCommandError(client, msg.Action, msg.RequestID, err)
			return
		}
	}

	cmd, err := route.decode(client, stage, msg)
	if err != nil {
		w.sendCommandError(client, msg.Action, msg.RequestID, err)
		return
	}

	reply := w.commands.Submit(cmd)
	w.pendingResponses = append(w.pendingResponses, pendingResponse{
		clientID:  clientID,
		action:    msg.Action,
		requestID: msg.RequestID,
		stage:     stage,
		cmd:       cmd,
		reply:     reply,
		onResult:  route.onResult,
	})
}

func (w *World) deliverResponses() {
	if len(w.pendingResponses) == 0 {
		return
	}

	remaining := w.pendingResponses[:0]
	for _, pending := range w.pendingResponses {
		select {
		case err := <-pending.reply:
			client, ok := w.clients[pending.clientID]
			if !ok {
				continue
			}
			if pending.onResult != nil {
				pending.onResult(w, client, pending.stage, pending.requestID, pending.cmd, err)
			} else if err != nil {
				w.sendCommandError(client, pending.action, pending.requestID, err)
			}
		default:
			remaining = append(remaining, pending)
		}
	}
	clear(w.pendingResponses[len(remaining):])
	w.pendingResponses = remaining
}

func (w *World) sendCommandError(client *Client, action, requestID string, err error) {
	var perr *protocol.ProtocolError
	switch {
	case errors.As(err, &perr):
		client.Send(perr.ToMessage(requestID))
	case errors.Is(err, ErrCannotMove):
		client.Send(protocol.NewError(requestID, protocol.ErrCannotMove, "Player entity cannot move."))
	case errors.Is(err, ErrEntityNotFound):
		client.Send(protocol.NewError(requestID, protocol.ErrEntityNotFound, "Entity not found."))
	case errors.Is(err, ErrNotInteractable):
		client.Send(protocol.NewError(requestID, protocol.ErrNotInteractable, "Target is not interactable."))
	case errors.Is(err, ErrOutOfRange):
		client.Send(protocol.NewError(requestID, protocol.ErrOutOfRange, "Target is out of range."))
	case errors.Is(err, command.ErrClosed):
		slog.Warn("Command rejected because world is closing", slog.String("action", action))
		client.Send(protocol.NewError(requestID, protocol.ErrInternal, "Server is shutting down."))
	default:
		slog.Error("Unexpected error handling command", slog.String("action", action), slog.Any("error", err))
		client.Send(protocol.NewError(requestID, protocol.ErrInternal, "Request could not be processed."))
	}
}

func (w *World) requireSession(client *Client) error {
	if client.Player == nil {
		return &protocol.ProtocolError{Code: protocol.ErrHandshakeRequired, Message: "Handshake is required before sending gameplay messages."}
	}
	return nil
}

func (w *World) requireActiveStage(client *Client) (*Stage, error) {
	if err := w.requireSession(client); err != nil {
		return nil, err
	}
	if client.State != ClientStateStageLoaded {
		return nil, &protocol.ProtocolError{Code: protocol.ErrInvalidStageState, Message: "Player has not finished loading into a stage."}
	}
	stage, ok := w.stages[client.StageID]
	if !ok {
		return nil, &protocol.ProtocolError{Code: protocol.ErrStageNotFound, Message: "Current stage not found."}
	}
	return stage, nil
}

func (w *World) sendInteractResponse(client *Client, action, requestID string, targetID ecs.EntityID, success bool, message string) {
	resp, err := protocol.NewResponse(action, requestID, protocol.InteractResponsePayload{
		TargetID: targetID.String(),
		Success:  success,
		Message:  message,
	})
	if err != nil {
		slog.Error("Failed to encode interact response", slog.String("action", action), slog.Any("error", err))
		return
	}
	client.Send(resp)
}

func (w *World) bindEvents() {
	event.On(w.events, func(evt StageTransitionEvent) {
		client, ok := w.playerClients[evt.PlayerID]
		if !ok {
			return
		}

		destStage, ok := w.stages[evt.TargetStageID]
		if !ok {
			client.Send(protocol.NewError("", protocol.ErrStageNotFound, "Destination stage does not exist."))
			return
		}

		if err := w.beginStageTransition(client, evt.FromStage, destStage, evt.TargetSpawn); err != nil {
			slog.Error("Failed to transition stage", slog.String("player_id", evt.PlayerID.String()), slog.Any("error", err))
		}
	})
}

func (w *World) broadcastSnapshots() {
	for _, stage := range w.stages {
		if !stage.IsActive() {
			continue
		}
		snapMsg, err := protocol.NewEvent(protocol.ActionSnapshot, buildStageSnapshot(stage, w.tick))
		if err != nil {
			slog.Error("Failed to encode stage snapshot", slog.String("stage", stage.Name), slog.Any("error", err))
			continue
		}
		w.broadcastStageSnapshot(stage, snapMsg)
	}
}

func (w *World) broadcastStage(stage *Stage, msg protocol.Message, exclude PlayerID) {
	for pid := range stage.Players {
		if !exclude.IsNil() && pid == exclude {
			continue
		}
		if client, ok := w.playerClients[pid]; ok {
			if !client.Send(msg) {
				slog.Warn("Player reliable buffer full, dropping message",
					slog.String("player_id", pid.String()),
					slog.String("action", msg.Action),
				)
			}
		}
	}
}

func (w *World) broadcastStageSnapshot(stage *Stage, msg protocol.Message) {
	for pid := range stage.Players {
		if client, ok := w.playerClients[pid]; ok {
			client.SendSnapshot(msg)
		}
	}
}

var snapshotQuery = ecs.NewQuery().With(
	ecs.Comp[IdentityComponent](),
	ecs.Comp[Transform](),
)

func buildStageSnapshot(stage *Stage, tick uint64) protocol.StageSnapshotPayload {
	entities := make([]protocol.EntitySnapshot, 0, stage.ECS.EntityCount())
	for id := range snapshotQuery.Iter(stage.ECS) {
		entities = append(entities, buildEntitySnapshot(stage, id))
	}
	return protocol.StageSnapshotPayload{
		StageID:  stage.ID.String(),
		Tick:     tick,
		Entities: entities,
	}
}

func buildEntitySnapshot(stage *Stage, id ecs.EntityID) protocol.EntitySnapshot {
	ident, _ := ecs.Get[IdentityComponent](stage.ECS, id)
	var kind EntityKind
	var archetypeID string
	if ident != nil {
		kind = ident.Kind
		archetypeID = ident.ArchetypeID
	}

	tr, ok := stage.WorldTransform(id)
	if !ok {
		if rawTr, hasTr := ecs.Get[Transform](stage.ECS, id); hasTr {
			tr = *rawTr
		}
	}
	snap := protocol.EntitySnapshot{
		ID:          id.String(),
		Kind:        string(kind),
		ArchetypeID: archetypeID,
		Position: protocol.Vec3Payload{
			X: tr.Position.X,
			Y: tr.Position.Y,
			Z: tr.Position.Z,
		},
		Rotation: protocol.QuatPayload{
			X: tr.Rotation.X,
			Y: tr.Rotation.Y,
			Z: tr.Rotation.Z,
			W: tr.Rotation.W,
		},
	}
	if ic, ok := ecs.Get[InteractableComponent](stage.ECS, id); ok {
		snap.Interactable = &protocol.InteractableSnapshot{
			Action: ic.Action,
			Label:  ic.Label,
			Range:  ic.Range,
		}
	}
	if door, ok := ecs.Get[DoorComponent](stage.ECS, id); ok {
		snap.Door = &protocol.DoorSnapshot{
			IsOpen: door.IsOpen,
		}
	}
	return snap
}
