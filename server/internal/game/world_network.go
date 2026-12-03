package game

import (
	"errors"
	"log/slog"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/event"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

func (w *World) handleMessage(clientID ClientID, msg protocol.Message) {
	client, ok := w.clients[clientID]
	if !ok {
		return
	}

	if err := w.dispatchMessage(client, msg); err != nil {
		var perr *protocol.ProtocolError
		if errors.As(err, &perr) {
			client.Send(perr.ToMessage(msg.RequestID))
		} else {
			slog.Error("Unexpected error handling message", slog.String("action", msg.Action), slog.Any("error", err))
			client.Send(protocol.NewError(msg.RequestID, protocol.ErrInternal, "Request could not be processed."))
		}
	}
}

func (w *World) dispatchMessage(client *Client, msg protocol.Message) error {
	route, ok := actionRoutes[msg.Action]
	if !ok {
		return &protocol.ProtocolError{Code: protocol.ErrUnknownAction, Message: "Unsupported action."}
	}

	var stage *Stage
	switch route.guard {
	case guardSession:
		if err := w.requireSession(client); err != nil {
			return err
		}
	case guardActiveStage:
		var err error
		stage, err = w.requireActiveStage(client)
		if err != nil {
			return err
		}
	}

	cmd, err := route.decode(client, stage, msg)
	if err != nil {
		return err
	}

	if route.stageScoped {
		w.commandQueue.Enqueue(cmd)
		return nil
	}
	return w.commands.Dispatch(cmd)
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

func (w *World) handleCommandError(cmd command.Command, err error) {
	var perr *protocol.ProtocolError
	if errors.As(err, &perr) {
		if pc, ok := cmd.(PlayerCommand); ok && !pc.PlayerMeta().PlayerID.IsNil() {
			meta := pc.PlayerMeta()
			w.events.Emit(ActionErrorEvent{
				PlayerID:  meta.PlayerID,
				RequestID: meta.RequestID,
				Code:      perr.Code,
				Message:   perr.Message,
			})
			return
		}
		slog.Warn("Command failed", slog.String("command", cmd.CommandName()), slog.Int("code", int(perr.Code)), slog.String("message", perr.Message))
		return
	}

	slog.Error("Unexpected error handling command", slog.String("command", cmd.CommandName()), slog.Any("error", err))
	if pc, ok := cmd.(PlayerCommand); ok && !pc.PlayerMeta().PlayerID.IsNil() {
		meta := pc.PlayerMeta()
		w.events.Emit(ActionErrorEvent{
			PlayerID:  meta.PlayerID,
			RequestID: meta.RequestID,
			Code:      protocol.ErrInternal,
			Message:   "Request could not be processed.",
		})
	}
}

func (w *World) sendInteractResponse(playerID PlayerID, action, requestID string, targetID ecs.EntityID, success bool, message string) {
	client, ok := w.playerClients[playerID]
	if !ok {
		return
	}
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
	event.On(w.events, func(evt DoorOpenedEvent) {
		w.sendInteractResponse(evt.PlayerID, protocol.ActionDoorOpen, evt.RequestID, evt.DoorID, true, "")
	})
	event.On(w.events, func(evt DoorClosedEvent) {
		w.sendInteractResponse(evt.PlayerID, protocol.ActionDoorClose, evt.RequestID, evt.DoorID, true, "")
	})
	event.On(w.events, func(evt DoorLockedEvent) {
		w.sendInteractResponse(evt.PlayerID, protocol.ActionDoorOpen, evt.RequestID, evt.DoorID, false, evt.Message)
	})
	event.On(w.events, func(evt NPCSpokeEvent) {
		w.sendInteractResponse(evt.PlayerID, protocol.ActionNPCTalk, evt.RequestID, evt.NPCID, true, evt.Message)
	})
	event.On(w.events, func(evt ActionErrorEvent) {
		if client, ok := w.playerClients[evt.PlayerID]; ok {
			client.Send(protocol.NewError(evt.RequestID, evt.Code, evt.Message))
		}
	})
	event.On(w.events, func(evt StageTransitionEvent) {
		client, ok := w.playerClients[evt.PlayerID]
		if !ok {
			return
		}

		destStage, ok := w.stages[evt.TargetStageID]
		if !ok {
			client.Send(protocol.NewError(evt.RequestID, protocol.ErrStageNotFound, "Destination stage does not exist."))
			return
		}

		w.sendInteractResponse(evt.PlayerID, evt.Action, evt.RequestID, evt.TargetID, true, "")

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
