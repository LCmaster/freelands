package systems

import (
	"errors"
	"fmt"

	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

const (
	DialogueEndCompleted     = "completed"
	DialogueEndClosed        = "closed"
	DialogueEndOutOfRange    = "out_of_range"
	DialogueEndInterrupted   = "interrupted"
	DialogueEndInvalidTarget = "invalid_target"
)

var (
	ErrNoActiveDialogue            = errors.New("no active dialogue session")
	ErrDialogueSessionMismatch     = errors.New("dialogue session does not match active conversation")
	ErrDialogueResponseUnavailable = errors.New("dialogue response is not available")
)

type ActiveDialogueSession struct {
	SessionID     string
	NPCEntityID   string
	DialogueID    string
	CurrentNodeID string
}

type DialogueView struct {
	SessionID   string
	NPCEntityID stage.EntityID
	NPCName     string
	NodeID      string
	Text        string
	Responses   []dialogue.Response
	IsTerminal  bool
}

type Dialogue struct {
	catalog *dialogue.Catalog
}

func NewDialogue(cat *dialogue.Catalog) *Dialogue {
	return &Dialogue{catalog: cat}
}

func (d *Dialogue) Name() string {
	return "dialogue"
}

func evalContextForActor(s *stage.Stage, actorID stage.EntityID) dialogue.EvalContext {
	var ctx dialogue.EvalContext
	if s != nil && s.ECS != nil {
		if discCmp, ok := stage.Get[stage.DisciplinesComponent](s.ECS, actorID); ok {
			ctx.Disciplines = discCmp.Disciplines
		}
	}
	return ctx
}

func resolveNPCName(s *stage.Stage, npcID stage.EntityID) string {
	if s != nil && s.ECS != nil {
		if ident, ok := stage.Get[stage.IdentityComponent](s.ECS, npcID); ok && ident.Name != "" {
			return ident.Name
		}
	}
	return "NPC"
}

func (d *Dialogue) Start(s *stage.Stage, actorID, targetID stage.EntityID) (*ActiveDialogueSession, DialogueView, error) {
	if d == nil || d.catalog == nil {
		return nil, DialogueView{}, fmt.Errorf("%w: dialogue catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, targetID, stage.ActionNPCTalk); err != nil {
		return nil, DialogueView{}, err
	}
	if stage.Has[stage.DeathComponent](s.ECS, targetID) {
		return nil, DialogueView{}, fmt.Errorf("%w: target is dead", stage.ErrNotInteractable)
	}
	dlgCmp, hasDialogue := stage.Get[stage.DialogueComponent](s.ECS, targetID)
	if !hasDialogue || dlgCmp.DialogueID == "" {
		return nil, DialogueView{}, fmt.Errorf("%w: target has nothing to say", stage.ErrNotInteractable)
	}
	def, ok := d.catalog.Get(dlgCmp.DialogueID)
	if !ok {
		return nil, DialogueView{}, fmt.Errorf("%w: dialogue %q not found", stage.ErrNotInteractable, dlgCmp.DialogueID)
	}

	evalCtx := evalContextForActor(s, actorID)
	nodeID, node, ok := def.SelectEntryNode(evalCtx)
	if !ok {
		return nil, DialogueView{}, fmt.Errorf("%w: dialogue %q has no matching entry rule", stage.ErrNotInteractable, def.ID)
	}
	avail, _ := def.AvailableResponses(nodeID, evalCtx)
	isTerminal := len(avail) == 0
	sessionID := uuid.NewString()

	view := DialogueView{
		SessionID:   sessionID,
		NPCEntityID: targetID,
		NPCName:     resolveNPCName(s, targetID),
		NodeID:      nodeID,
		Text:        node.Text,
		Responses:   avail,
		IsTerminal:  isTerminal,
	}
	if isTerminal {
		return nil, view, nil
	}
	active := &ActiveDialogueSession{
		SessionID:     sessionID,
		NPCEntityID:   targetID.String(),
		DialogueID:    def.ID,
		CurrentNodeID: nodeID,
	}
	return active, view, nil
}

type DialogueChooseResult struct {
	NextSession *ActiveDialogueSession
	View        *DialogueView
	EndedReason string
	Action      dialogue.ActionType
}

func (d *Dialogue) Choose(
	s *stage.Stage,
	actorID stage.EntityID,
	active *ActiveDialogueSession,
	sessionID string,
	npcID stage.EntityID,
	nodeID, responseID string,
) (DialogueChooseResult, error) {
	if active == nil {
		return DialogueChooseResult{}, ErrNoActiveDialogue
	}
	if active.SessionID != sessionID || active.NPCEntityID != npcID.String() || active.CurrentNodeID != nodeID {
		return DialogueChooseResult{}, ErrDialogueSessionMismatch
	}
	if d == nil || d.catalog == nil {
		return DialogueChooseResult{}, fmt.Errorf("%w: dialogue catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, npcID, stage.ActionNPCTalk); err != nil {
		return DialogueChooseResult{}, err
	}
	if stage.Has[stage.DeathComponent](s.ECS, npcID) {
		return DialogueChooseResult{}, fmt.Errorf("%w: target is dead", stage.ErrNotInteractable)
	}
	dlgCmp, hasDialogue := stage.Get[stage.DialogueComponent](s.ECS, npcID)
	if !hasDialogue || dlgCmp.DialogueID != active.DialogueID {
		return DialogueChooseResult{}, fmt.Errorf("%w: target dialogue changed", stage.ErrNotInteractable)
	}
	def, ok := d.catalog.Get(active.DialogueID)
	if !ok {
		return DialogueChooseResult{}, fmt.Errorf("%w: dialogue %q not found", stage.ErrNotInteractable, active.DialogueID)
	}

	evalCtx := evalContextForActor(s, actorID)
	resp, ok := def.FindResponse(active.CurrentNodeID, responseID, evalCtx)
	if !ok {
		return DialogueChooseResult{}, ErrDialogueResponseUnavailable
	}
	if resp.Action == dialogue.ActionOpenMerchant {
		return DialogueChooseResult{
			EndedReason: DialogueEndCompleted,
			Action:      resp.Action,
		}, nil
	}
	if resp.EndsConversation {
		return DialogueChooseResult{EndedReason: DialogueEndCompleted}, nil
	}

	nextNode, ok := def.Nodes[resp.NextNodeID]
	if !ok {
		return DialogueChooseResult{}, fmt.Errorf("%w: next dialogue node %q not found", stage.ErrNotInteractable, resp.NextNodeID)
	}
	avail, _ := def.AvailableResponses(resp.NextNodeID, evalCtx)
	isTerminal := len(avail) == 0

	view := &DialogueView{
		SessionID:   active.SessionID,
		NPCEntityID: npcID,
		NPCName:     resolveNPCName(s, npcID),
		NodeID:      resp.NextNodeID,
		Text:        nextNode.Text,
		Responses:   avail,
		IsTerminal:  isTerminal,
	}
	if isTerminal {
		return DialogueChooseResult{
			View:        view,
			EndedReason: DialogueEndCompleted,
		}, nil
	}
	nextSession := &ActiveDialogueSession{
		SessionID:     active.SessionID,
		NPCEntityID:   active.NPCEntityID,
		DialogueID:    active.DialogueID,
		CurrentNodeID: resp.NextNodeID,
	}
	return DialogueChooseResult{
		NextSession: nextSession,
		View:        view,
	}, nil
}

func (d *Dialogue) ValidateActive(s *stage.Stage, actorID stage.EntityID, active *ActiveDialogueSession) (string, bool) {
	if active == nil {
		return "", true
	}
	if s == nil || s.ECS == nil || actorID == uuid.Nil || !s.ECS.HasEntity(actorID) {
		return DialogueEndInvalidTarget, false
	}
	npcID, err := uuid.Parse(active.NPCEntityID)
	if err != nil || npcID == uuid.Nil || !s.ECS.HasEntity(npcID) {
		return DialogueEndInvalidTarget, false
	}
	if stage.Has[stage.DeathComponent](s.ECS, npcID) {
		return DialogueEndInvalidTarget, false
	}
	dlgCmp, hasDialogue := stage.Get[stage.DialogueComponent](s.ECS, npcID)
	if !hasDialogue || dlgCmp.DialogueID != active.DialogueID {
		return DialogueEndInvalidTarget, false
	}
	if err := s.ResolveInteractable(actorID, npcID, stage.ActionNPCTalk); err != nil {
		if errors.Is(err, stage.ErrOutOfRange) {
			return DialogueEndOutOfRange, false
		}
		return DialogueEndInvalidTarget, false
	}
	return "", true
}
