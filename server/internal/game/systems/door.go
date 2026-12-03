package systems

import (
	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/protocol"
)

type DoorSystem struct{}

func (s *DoorSystem) Name() string {
	return "door"
}

func (s *DoorSystem) RegisterCommands(d *command.Dispatcher) {
	command.Handle(d, s.handleOpen)
	command.Handle(d, s.handleClose)
}

func resolveDoor(req game.TargetRequest, action string) (*game.DoorComponent, error) {
	stage := req.Stage
	if err := stage.ResolveInteractable(req.EntityID, req.TargetID, action); err != nil {
		return nil, err
	}

	door, hasDoor := ecs.Get[game.DoorComponent](stage.ECS, req.TargetID)
	if !hasDoor {
		return nil, &protocol.ProtocolError{
			Code:    protocol.ErrNotInteractable,
			Message: "Target is not a door.",
		}
	}
	return door, nil
}

func (s *DoorSystem) handleOpen(cmd game.DoorOpenCommand) error {
	stage := cmd.Stage
	door, err := resolveDoor(cmd.TargetRequest, protocol.ActionDoorOpen)
	if err != nil {
		return err
	}

	if lock, hasLock := ecs.Get[game.LockComponent](stage.ECS, cmd.TargetID); hasLock && lock.Locked {
		replyMsg := lock.LockedMessage
		if replyMsg == "" {
			replyMsg = "It is locked."
		}
		stage.Events.Emit(game.DoorLockedEvent{
			PlayerID:  cmd.PlayerID,
			RequestID: cmd.RequestID,
			DoorID:    cmd.TargetID,
			Message:   replyMsg,
		})
		return nil
	}

	if portal, hasPortal := ecs.Get[game.PortalComponent](stage.ECS, cmd.TargetID); hasPortal && !portal.TargetStageID.IsNil() {
		stage.Events.Emit(game.StageTransitionEvent{
			FromStage:     stage,
			PlayerID:      cmd.PlayerID,
			RequestID:     cmd.RequestID,
			Action:        protocol.ActionDoorOpen,
			TargetID:      cmd.TargetID,
			TargetStageID: portal.TargetStageID,
			TargetSpawn:   portal.TargetSpawn,
		})
		return nil
	}

	door.IsOpen = true
	if ic, ok := ecs.Get[game.InteractableComponent](stage.ECS, cmd.TargetID); ok {
		ic.Action = protocol.ActionDoorClose
		ic.Label = door.ResolveCloseLabel()
	}
	stage.Events.Emit(game.DoorOpenedEvent{
		PlayerID:  cmd.PlayerID,
		RequestID: cmd.RequestID,
		DoorID:    cmd.TargetID,
	})
	return nil
}

func (s *DoorSystem) handleClose(cmd game.DoorCloseCommand) error {
	stage := cmd.Stage
	door, err := resolveDoor(cmd.TargetRequest, protocol.ActionDoorClose)
	if err != nil {
		return err
	}

	door.IsOpen = false
	if ic, ok := ecs.Get[game.InteractableComponent](stage.ECS, cmd.TargetID); ok {
		ic.Action = protocol.ActionDoorOpen
		ic.Label = door.ResolveOpenLabel()
	}
	stage.Events.Emit(game.DoorClosedEvent{
		PlayerID:  cmd.PlayerID,
		RequestID: cmd.RequestID,
		DoorID:    cmd.TargetID,
	})
	return nil
}
