package systems

import (
	"fmt"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
)

type Door struct{}

func NewDoor() *Door {
	return &Door{}
}

func (d *Door) Name() string {
	return "door"
}

func resolveDoor(s *stage.Stage, actorID, targetID ecs.EntityID, action string) (*stage.DoorComponent, error) {
	if err := s.ResolveInteractable(actorID, targetID, action); err != nil {
		return nil, err
	}

	door, hasDoor := ecs.Get[stage.DoorComponent](s.ECS, targetID)
	if !hasDoor {
		return nil, fmt.Errorf("%w: target is not a door", stage.ErrNotInteractable)
	}
	return door, nil
}

func (d *Door) Open(s *stage.Stage, characterID character.CharacterID, actorID, targetID ecs.EntityID) error {
	door, err := resolveDoor(s, actorID, targetID, stage.ActionDoorOpen)
	if err != nil {
		return err
	}

	if lock, hasLock := ecs.Get[stage.LockComponent](s.ECS, targetID); hasLock && lock.Locked {
		replyMsg := lock.LockedMessage
		if replyMsg == "" {
			replyMsg = "It is locked."
		}
		return &stage.DoorLockedError{Message: replyMsg}
	}

	if portal, hasPortal := ecs.Get[stage.PortalComponent](s.ECS, targetID); hasPortal && !portal.TargetStageID.IsNil() {
		if s.Events != nil {
			s.Events.Emit(stage.StageTransitionEvent{
				FromStage:     s,
				CharacterID:   characterID,
				TargetID:      actorID,
				TargetStageID: portal.TargetStageID,
				TargetSpawn:   portal.TargetSpawn,
			})
		}
		return nil
	}

	door.IsOpen = true
	if ic, ok := ecs.Get[stage.InteractableComponent](s.ECS, targetID); ok {
		ic.Action = stage.ActionDoorClose
		ic.Label = door.ResolveCloseLabel()
	}
	return nil
}

func (d *Door) Close(s *stage.Stage, characterID character.CharacterID, actorID, targetID ecs.EntityID) error {
	door, err := resolveDoor(s, actorID, targetID, stage.ActionDoorClose)
	if err != nil {
		return err
	}

	door.IsOpen = false
	if ic, ok := ecs.Get[stage.InteractableComponent](s.ECS, targetID); ok {
		ic.Action = stage.ActionDoorOpen
		ic.Label = door.ResolveOpenLabel()
	}
	return nil
}
