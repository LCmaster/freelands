package systems

import (
	"fmt"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
)

type Door struct{}

func NewDoor() *Door {
	return &Door{}
}

func (d *Door) Name() string {
	return "door"
}

func resolveDoor(s *stage.Stage, actorID, targetID stage.EntityID, action string) (*stage.DoorComponent, error) {
	if err := s.ResolveInteractable(actorID, targetID, action); err != nil {
		return nil, err
	}

	door, hasDoor := stage.Get[stage.DoorComponent](s.ECS, targetID)
	if !hasDoor {
		return nil, fmt.Errorf("%w: target is not a door", stage.ErrNotInteractable)
	}
	return door, nil
}

func (d *Door) Open(s *stage.Stage, characterID character.CharacterID, actorID, targetID stage.EntityID) error {
	door, err := resolveDoor(s, actorID, targetID, stage.ActionDoorOpen)
	if err != nil {
		return err
	}

	if lock, hasLock := stage.Get[stage.LockComponent](s.ECS, targetID); hasLock && lock.Locked {
		replyMsg := lock.LockedMessage
		if replyMsg == "" {
			replyMsg = "It is locked."
		}
		if s.Events != nil {
			s.Events.Emit(stage.DoorLockedEvent{
				StageID:     s.ID,
				CharacterID: characterID,
				DoorID:      targetID,
				Message:     replyMsg,
			})
		}
		return &stage.DoorLockedError{Message: replyMsg}
	}

	if portal, hasPortal := stage.Get[stage.PortalComponent](s.ECS, targetID); hasPortal && !portal.TargetStageID.IsNil() {
		if s.Events != nil {
			s.Events.Emit(stage.StageTransitionEvent{
				FromStage:     s,
				CharacterID:   characterID,
				TargetID:      actorID,
				TargetStageID: portal.TargetStageID,
				TargetSpawn:   portal.TargetSpawn,
				Reason:        stage.StageTransitionNormal,
			})
		}
		return nil
	}

	door.IsOpen = true
	if ic, ok := stage.Get[stage.InteractableComponent](s.ECS, targetID); ok {
		ic.Action = stage.ActionDoorClose
		ic.Label = door.ResolveCloseLabel()
	}
	if s.Events != nil {
		s.Events.Emit(stage.DoorOpenedEvent{
			StageID:     s.ID,
			CharacterID: characterID,
			DoorID:      targetID,
		})
	}
	return nil
}

func (d *Door) Close(s *stage.Stage, characterID character.CharacterID, actorID, targetID stage.EntityID) error {
	door, err := resolveDoor(s, actorID, targetID, stage.ActionDoorClose)
	if err != nil {
		return err
	}

	door.IsOpen = false
	if ic, ok := stage.Get[stage.InteractableComponent](s.ECS, targetID); ok {
		ic.Action = stage.ActionDoorOpen
		ic.Label = door.ResolveOpenLabel()
	}
	if s.Events != nil {
		s.Events.Emit(stage.DoorClosedEvent{
			StageID:     s.ID,
			CharacterID: characterID,
			DoorID:      targetID,
		})
	}
	return nil
}
