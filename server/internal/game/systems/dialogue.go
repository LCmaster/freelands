package systems

import (
	"errors"
	"fmt"

	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/quest"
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
	NPCEntityID ecs.EntityID
	NPCName     string
	NodeID      string
	Text        string
	Responses   []dialogue.Response
	IsTerminal  bool
}

type Dialogue struct {
	catalog  *dialogue.Catalog
	QuestSys *Quest
}

func NewDialogue(cat *dialogue.Catalog) *Dialogue {
	return &Dialogue{catalog: cat}
}

func (d *Dialogue) Name() string {
	return "dialogue"
}

type playerQuestEvaluator struct {
	questSys *Quest
	stage    *stage.Stage
	player   *stage.Player
}

func (e playerQuestEvaluator) IsQuestAvailable(questID string) bool {
	return e.questSys.IsAvailable(e.stage, e.player, quest.QuestID(questID))
}

func (e playerQuestEvaluator) IsQuestActive(questID string) bool {
	return e.questSys.IsActive(e.stage, e.player, quest.QuestID(questID))
}

func (e playerQuestEvaluator) IsQuestReadyToTurnIn(questID string) bool {
	return e.questSys.IsReadyToTurnIn(e.stage, e.player, quest.QuestID(questID))
}

func (e playerQuestEvaluator) IsQuestCompleted(questID string) bool {
	return e.questSys.IsCompleted(e.stage, e.player, quest.QuestID(questID))
}

func findPlayerByEntity(s *stage.Stage, entityID ecs.EntityID) *stage.Player {
	if s == nil || entityID == uuid.Nil {
		return nil
	}
	for _, p := range s.Players {
		if p != nil && p.EntityID == entityID {
			return p
		}
	}
	return nil
}

func (d *Dialogue) evalContextForActor(s *stage.Stage, actorID ecs.EntityID) dialogue.EvalContext {
	var ctx dialogue.EvalContext
	if s != nil && s.ECS != nil {
		if discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, actorID); ok {
			ctx.Disciplines = discCmp.Disciplines
		}
	}
	if d != nil && d.QuestSys != nil {
		if p := findPlayerByEntity(s, actorID); p != nil {
			ctx.Quests = playerQuestEvaluator{
				questSys: d.QuestSys,
				stage:    s,
				player:   p,
			}
		}
	}
	return ctx
}

func resolveNPCName(s *stage.Stage, npcID ecs.EntityID) string {
	if s != nil && s.ECS != nil {
		if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, npcID); ok && ident.Name != "" {
			return ident.Name
		}
	}
	return "NPC"
}

func (d *Dialogue) Start(s *stage.Stage, actorID, targetID ecs.EntityID) (*ActiveDialogueSession, DialogueView, error) {
	if d == nil || d.catalog == nil {
		return nil, DialogueView{}, fmt.Errorf("%w: dialogue catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, targetID, stage.ActionNPCTalk); err != nil {
		return nil, DialogueView{}, err
	}
	if ecs.Has[stage.DeathComponent](s.ECS, targetID) {
		return nil, DialogueView{}, fmt.Errorf("%w: target is dead", stage.ErrNotInteractable)
	}
	dlgCmp, hasDialogue := ecs.Get[stage.DialogueComponent](s.ECS, targetID)
	if !hasDialogue || dlgCmp.DialogueID == "" {
		return nil, DialogueView{}, fmt.Errorf("%w: target has nothing to say", stage.ErrNotInteractable)
	}
	def, ok := d.catalog.Get(dlgCmp.DialogueID)
	if !ok {
		return nil, DialogueView{}, fmt.Errorf("%w: dialogue %q not found", stage.ErrNotInteractable, dlgCmp.DialogueID)
	}

	evalCtx := d.evalContextForActor(s, actorID)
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
	QuestID     string
}

// ValidateChoice verifies the active session, NPC interactability, and that responseID
// exists on the current node with its condition satisfied against current authoritative state.
func (d *Dialogue) ValidateChoice(
	s *stage.Stage,
	actorID ecs.EntityID,
	active *ActiveDialogueSession,
	sessionID string,
	npcID ecs.EntityID,
	nodeID, responseID string,
) (dialogue.Response, error) {
	if active == nil {
		return dialogue.Response{}, ErrNoActiveDialogue
	}
	if active.SessionID != sessionID || active.NPCEntityID != npcID.String() || active.CurrentNodeID != nodeID {
		return dialogue.Response{}, ErrDialogueSessionMismatch
	}
	if d == nil || d.catalog == nil {
		return dialogue.Response{}, fmt.Errorf("%w: dialogue catalog unavailable", stage.ErrNotInteractable)
	}
	if err := s.ResolveInteractable(actorID, npcID, stage.ActionNPCTalk); err != nil {
		return dialogue.Response{}, err
	}
	if ecs.Has[stage.DeathComponent](s.ECS, npcID) {
		return dialogue.Response{}, fmt.Errorf("%w: target is dead", stage.ErrNotInteractable)
	}
	dlgCmp, hasDialogue := ecs.Get[stage.DialogueComponent](s.ECS, npcID)
	if !hasDialogue || dlgCmp.DialogueID != active.DialogueID {
		return dialogue.Response{}, fmt.Errorf("%w: target dialogue changed", stage.ErrNotInteractable)
	}
	def, ok := d.catalog.Get(active.DialogueID)
	if !ok {
		return dialogue.Response{}, fmt.Errorf("%w: dialogue %q not found", stage.ErrNotInteractable, active.DialogueID)
	}

	evalCtx := d.evalContextForActor(s, actorID)
	resp, ok := def.FindResponse(active.CurrentNodeID, responseID, evalCtx)
	if !ok {
		return dialogue.Response{}, ErrDialogueResponseUnavailable
	}
	return resp, nil
}

// AdvanceChoice transitions the active dialogue session according to resp using a fresh
// evaluation context so post-action quest/inventory state is reflected in the next node.
func (d *Dialogue) AdvanceChoice(
	s *stage.Stage,
	actorID ecs.EntityID,
	active *ActiveDialogueSession,
	npcID ecs.EntityID,
	resp dialogue.Response,
) (DialogueChooseResult, error) {
	if active == nil {
		return DialogueChooseResult{}, ErrNoActiveDialogue
	}
	if d == nil || d.catalog == nil {
		return DialogueChooseResult{}, fmt.Errorf("%w: dialogue catalog unavailable", stage.ErrNotInteractable)
	}
	def, ok := d.catalog.Get(active.DialogueID)
	if !ok {
		return DialogueChooseResult{}, fmt.Errorf("%w: dialogue %q not found", stage.ErrNotInteractable, active.DialogueID)
	}

	if resp.Action == dialogue.ActionOpenMerchant {
		return DialogueChooseResult{
			EndedReason: DialogueEndCompleted,
			Action:      resp.Action,
		}, nil
	}
	if resp.EndsConversation || resp.NextNodeID == "" {
		return DialogueChooseResult{
			EndedReason: DialogueEndCompleted,
			Action:      resp.Action,
			QuestID:     resp.QuestID,
		}, nil
	}

	nextNode, ok := def.Nodes[resp.NextNodeID]
	if !ok {
		return DialogueChooseResult{}, fmt.Errorf("%w: next dialogue node %q not found", stage.ErrNotInteractable, resp.NextNodeID)
	}
	evalCtx := d.evalContextForActor(s, actorID)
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
			Action:      resp.Action,
			QuestID:     resp.QuestID,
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
		Action:      resp.Action,
		QuestID:     resp.QuestID,
	}, nil
}

func (d *Dialogue) Choose(
	s *stage.Stage,
	actorID ecs.EntityID,
	active *ActiveDialogueSession,
	sessionID string,
	npcID ecs.EntityID,
	nodeID, responseID string,
) (DialogueChooseResult, error) {
	resp, err := d.ValidateChoice(s, actorID, active, sessionID, npcID, nodeID, responseID)
	if err != nil {
		return DialogueChooseResult{}, err
	}
	return d.AdvanceChoice(s, actorID, active, npcID, resp)
}

// RefreshView re-evaluates available responses for the active session's current node.
func (d *Dialogue) RefreshView(s *stage.Stage, actorID ecs.EntityID, active *ActiveDialogueSession) (DialogueView, bool) {
	if d == nil || d.catalog == nil || active == nil {
		return DialogueView{}, false
	}
	if _, ok := d.ValidateActive(s, actorID, active); !ok {
		return DialogueView{}, false
	}
	npcID, err := uuid.Parse(active.NPCEntityID)
	if err != nil || npcID == uuid.Nil {
		return DialogueView{}, false
	}
	def, ok := d.catalog.Get(active.DialogueID)
	if !ok {
		return DialogueView{}, false
	}
	node, ok := def.Nodes[active.CurrentNodeID]
	if !ok {
		return DialogueView{}, false
	}
	avail, _ := def.AvailableResponses(active.CurrentNodeID, d.evalContextForActor(s, actorID))
	return DialogueView{
		SessionID:   active.SessionID,
		NPCEntityID: npcID,
		NPCName:     resolveNPCName(s, npcID),
		NodeID:      active.CurrentNodeID,
		Text:        node.Text,
		Responses:   avail,
		IsTerminal:  len(avail) == 0,
	}, true
}

func (d *Dialogue) ValidateActive(s *stage.Stage, actorID ecs.EntityID, active *ActiveDialogueSession) (string, bool) {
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
	if ecs.Has[stage.DeathComponent](s.ECS, npcID) {
		return DialogueEndInvalidTarget, false
	}
	dlgCmp, hasDialogue := ecs.Get[stage.DialogueComponent](s.ECS, npcID)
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
