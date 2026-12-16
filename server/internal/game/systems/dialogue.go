package systems

import (
	"fmt"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
)

type Dialogue struct{}

func NewDialogue() *Dialogue {
	return &Dialogue{}
}

func (d *Dialogue) Name() string {
	return "dialogue"
}

func (d *Dialogue) Talk(s *stage.Stage, characterID character.CharacterID, actorID, targetID stage.EntityID) (string, error) {
	if err := s.ResolveInteractable(actorID, targetID, stage.ActionNPCTalk); err != nil {
		return "", err
	}

	dlg, hasDialogue := stage.Get[stage.DialogueComponent](s.ECS, targetID)
	if !hasDialogue {
		return "", fmt.Errorf("%w: target has nothing to say", stage.ErrNotInteractable)
	}

	return dlg.Greeting, nil
}
