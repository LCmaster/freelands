package systems

import (
	"fmt"

	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
)

type DialogueSystem struct{}

func (s *DialogueSystem) Name() string {
	return "dialogue"
}

func (s *DialogueSystem) RegisterCommands(d *command.Dispatcher) {
	command.Handle(d, s.handleTalk)
}

func (s *DialogueSystem) handleTalk(cmd game.NPCTalkCommand) error {
	stage := cmd.Stage
	if err := stage.ResolveInteractable(cmd.EntityID, cmd.TargetID, protocol.ActionNPCTalk); err != nil {
		return err
	}

	dlg, hasDialogue := ecs.Get[game.DialogueComponent](stage.ECS, cmd.TargetID)
	if !hasDialogue {
		return fmt.Errorf("%w: target has nothing to say", game.ErrNotInteractable)
	}

	if stage.Events != nil {
		stage.Events.Emit(game.NPCSpokeEvent{
			StageID:  stage.ID,
			PlayerID: cmd.PlayerID,
			NPCID:    cmd.TargetID,
			Message:  dlg.Greeting,
		})
	}
	return nil
}
