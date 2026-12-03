package systems

import (
	"github.com/LCmaster/freelands/server/internal/command"
	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/game"
	"github.com/LCmaster/freelands/server/internal/protocol"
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
		return &protocol.ProtocolError{
			Code:    protocol.ErrNotInteractable,
			Message: "Target has nothing to say.",
		}
	}

	stage.Events.Emit(game.NPCSpokeEvent{
		PlayerID:  cmd.PlayerID,
		RequestID: cmd.RequestID,
		NPCID:     cmd.TargetID,
		Message:   dlg.Greeting,
	})
	return nil
}
