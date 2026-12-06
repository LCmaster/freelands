package systems

import (
	"fmt"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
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
		return nil, fmt.Errorf("%w: target is not a door", game.ErrNotInteractable)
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
		if stage.Events != nil {
			stage.Events.Emit(game.DoorLockedEvent{
				StageID:  stage.ID,
				PlayerID: cmd.PlayerID,
				DoorID:   cmd.TargetID,
				Message:  replyMsg,
			})
		}
		return &game.DoorLockedError{Message: replyMsg}
	}

	if portal, hasPortal := ecs.Get[game.PortalComponent](stage.ECS, cmd.TargetID); hasPortal && !portal.TargetStageID.IsNil() {
		if stage.Events != nil {
			stage.Events.Emit(game.StageTransitionEvent{
				FromStage:     stage,
				PlayerID:      cmd.PlayerID,
				TargetID:      cmd.TargetID,
				TargetStageID: portal.TargetStageID,
				TargetSpawn:   portal.TargetSpawn,
			})
		}
		return nil
	}

	door.IsOpen = true
	if ic, ok := ecs.Get[game.InteractableComponent](stage.ECS, cmd.TargetID); ok {
		ic.Action = protocol.ActionDoorClose
		ic.Label = door.ResolveCloseLabel()
	}
	if stage.Events != nil {
		stage.Events.Emit(game.DoorOpenedEvent{
			StageID:  stage.ID,
			PlayerID: cmd.PlayerID,
			DoorID:   cmd.TargetID,
		})
	}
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
	if stage.Events != nil {
		stage.Events.Emit(game.DoorClosedEvent{
			StageID:  stage.ID,
			PlayerID: cmd.PlayerID,
			DoorID:   cmd.TargetID,
		})
	}
	return nil
}
