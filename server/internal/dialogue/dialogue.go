package dialogue

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/LCmaster/freelands/server/internal/progression"
)

type ConditionType string

const (
	ConditionAlways              ConditionType = "always"
	ConditionDisciplineAtLeast   ConditionType = "discipline_at_least"
	ConditionQuestAvailable      ConditionType = "quest_available"
	ConditionQuestActive         ConditionType = "quest_active"
	ConditionQuestReadyToTurnIn  ConditionType = "quest_ready_to_turn_in"
	ConditionQuestCompleted      ConditionType = "quest_completed"
)

type ActionType string

const (
	ActionOpenMerchant ActionType = "open_merchant"
	ActionQuestAccept  ActionType = "quest_accept"
	ActionQuestTurnIn  ActionType = "quest_turn_in"
)

var (
	ErrInvalidDialogue = errors.New("dialogue: invalid definition")
	ErrNotFound        = errors.New("dialogue: definition not found")
)

type Condition struct {
	Type           ConditionType            `json:"type"`
	DisciplineID   progression.DisciplineID `json:"discipline_id,omitempty"`
	MinProficiency uint16                   `json:"min_proficiency,omitempty"`
	QuestID        string                   `json:"quest_id,omitempty"`
}

// QuestEvaluator supplies read-only quest status predicates to dialogue evaluation
// without coupling internal/dialogue to internal/quest.
type QuestEvaluator interface {
	IsQuestAvailable(questID string) bool
	IsQuestActive(questID string) bool
	IsQuestReadyToTurnIn(questID string) bool
	IsQuestCompleted(questID string) bool
}

// EvalContext holds the explicit character facts available to declarative dialogue conditions.
type EvalContext struct {
	Disciplines progression.Disciplines
	Quests      QuestEvaluator
}

func (c *Condition) Validate() error {
	if c == nil {
		return nil
	}
	switch c.Type {
	case ConditionAlways:
		if c.DisciplineID != "" || c.MinProficiency != 0 || strings.TrimSpace(c.QuestID) != "" {
			return fmt.Errorf("%w: condition %q must not specify discipline_id, min_proficiency, or quest_id", ErrInvalidDialogue, c.Type)
		}
		return nil
	case ConditionDisciplineAtLeast:
		if strings.TrimSpace(c.QuestID) != "" {
			return fmt.Errorf("%w: condition %q must not specify quest_id", ErrInvalidDialogue, c.Type)
		}
		if !progression.IsValidDiscipline(c.DisciplineID) {
			return fmt.Errorf("%w: condition %q references unknown discipline %q", ErrInvalidDialogue, c.Type, c.DisciplineID)
		}
		if c.MinProficiency > progression.MaxProficiency {
			return fmt.Errorf("%w: condition %q min_proficiency %d exceeds max %d", ErrInvalidDialogue, c.Type, c.MinProficiency, progression.MaxProficiency)
		}
		return nil
	case ConditionQuestAvailable, ConditionQuestActive, ConditionQuestReadyToTurnIn, ConditionQuestCompleted:
		if c.DisciplineID != "" || c.MinProficiency != 0 {
			return fmt.Errorf("%w: condition %q must not specify discipline_id or min_proficiency", ErrInvalidDialogue, c.Type)
		}
		if strings.TrimSpace(c.QuestID) == "" {
			return fmt.Errorf("%w: condition %q requires non-empty quest_id", ErrInvalidDialogue, c.Type)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown condition type %q", ErrInvalidDialogue, c.Type)
	}
}

func (c *Condition) Evaluate(ctx EvalContext) bool {
	if c == nil {
		return true
	}
	switch c.Type {
	case ConditionAlways:
		return true
	case ConditionDisciplineAtLeast:
		val, err := ctx.Disciplines.Get(c.DisciplineID)
		return err == nil && val >= c.MinProficiency
	case ConditionQuestAvailable:
		return ctx.Quests != nil && ctx.Quests.IsQuestAvailable(c.QuestID)
	case ConditionQuestActive:
		return ctx.Quests != nil && ctx.Quests.IsQuestActive(c.QuestID)
	case ConditionQuestReadyToTurnIn:
		return ctx.Quests != nil && ctx.Quests.IsQuestReadyToTurnIn(c.QuestID)
	case ConditionQuestCompleted:
		return ctx.Quests != nil && ctx.Quests.IsQuestCompleted(c.QuestID)
	default:
		return false
	}
}

type EntryRule struct {
	Condition Condition `json:"condition"`
	NodeID    string    `json:"node_id"`
}

type Response struct {
	ID               string     `json:"id"`
	Text             string     `json:"text"`
	Condition        *Condition `json:"condition,omitempty"`
	Action           ActionType `json:"action,omitempty"`
	QuestID          string     `json:"quest_id,omitempty"`
	NextNodeID       string     `json:"next_node_id,omitempty"`
	EndsConversation bool       `json:"ends_conversation,omitempty"`
}

type Node struct {
	Text      string     `json:"text"`
	Responses []Response `json:"responses"`
}

type Definition struct {
	ID         string          `json:"id"`
	EntryRules []EntryRule     `json:"entry_rules"`
	Nodes      map[string]Node `json:"nodes"`
}

type Catalog struct {
	Definitions map[string]Definition
}

func (c *Catalog) Get(id string) (Definition, bool) {
	if c == nil {
		return Definition{}, false
	}
	def, ok := c.Definitions[id]
	return def, ok
}

// ValidateQuestReferences verifies that every quest_id referenced by any dialogue
// entry rule or response exists according to questExists.
func (c *Catalog) ValidateQuestReferences(questExists func(questID string) bool) error {
	if c == nil {
		return nil
	}
	ids := make([]string, 0, len(c.Definitions))
	for id := range c.Definitions {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	check := func(dlgID, loc, questID string) error {
		if strings.TrimSpace(questID) == "" {
			return nil
		}
		if questExists == nil || !questExists(questID) {
			return fmt.Errorf("%w: dialogue %q %s references unknown quest %q", ErrInvalidDialogue, dlgID, loc, questID)
		}
		return nil
	}

	for _, id := range ids {
		def := c.Definitions[id]
		for i, rule := range def.EntryRules {
			if err := check(def.ID, fmt.Sprintf("entry_rules[%d]", i), rule.Condition.QuestID); err != nil {
				return err
			}
		}
		nodeIDs := make([]string, 0, len(def.Nodes))
		for nodeID := range def.Nodes {
			nodeIDs = append(nodeIDs, nodeID)
		}
		slices.Sort(nodeIDs)
		for _, nodeID := range nodeIDs {
			node := def.Nodes[nodeID]
			for _, resp := range node.Responses {
				if resp.Condition != nil {
					if err := check(def.ID, fmt.Sprintf("node %q response %q condition", nodeID, resp.ID), resp.Condition.QuestID); err != nil {
						return err
					}
				}
				if err := check(def.ID, fmt.Sprintf("node %q response %q action", nodeID, resp.ID), resp.QuestID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (d Definition) Validate() error {
	if strings.TrimSpace(d.ID) == "" {
		return fmt.Errorf("%w: dialogue id cannot be empty", ErrInvalidDialogue)
	}
	if len(d.Nodes) == 0 {
		return fmt.Errorf("%w: dialogue %q must define at least one node", ErrInvalidDialogue, d.ID)
	}
	if len(d.EntryRules) == 0 {
		return fmt.Errorf("%w: dialogue %q must define at least one entry rule", ErrInvalidDialogue, d.ID)
	}

	fallbackCount := 0
	for i, rule := range d.EntryRules {
		if err := rule.Condition.Validate(); err != nil {
			return fmt.Errorf("dialogue %q entry_rules[%d]: %w", d.ID, i, err)
		}
		if rule.Condition.Type == ConditionAlways {
			fallbackCount++
			if i != len(d.EntryRules)-1 {
				return fmt.Errorf("%w: dialogue %q entry_rules[%d] fallback %q rule must be last", ErrInvalidDialogue, d.ID, i, ConditionAlways)
			}
		}
		if strings.TrimSpace(rule.NodeID) == "" {
			return fmt.Errorf("%w: dialogue %q entry_rules[%d] node_id cannot be empty", ErrInvalidDialogue, d.ID, i)
		}
		if _, ok := d.Nodes[rule.NodeID]; !ok {
			return fmt.Errorf("%w: dialogue %q entry_rules[%d] references missing node %q", ErrInvalidDialogue, d.ID, i, rule.NodeID)
		}
	}
	if fallbackCount != 1 {
		return fmt.Errorf("%w: dialogue %q must include exactly one fallback %q entry rule as its final rule", ErrInvalidDialogue, d.ID, ConditionAlways)
	}

	for nodeID, node := range d.Nodes {
		if strings.TrimSpace(nodeID) == "" {
			return fmt.Errorf("%w: dialogue %q node id cannot be empty", ErrInvalidDialogue, d.ID)
		}
		if strings.TrimSpace(node.Text) == "" {
			return fmt.Errorf("%w: dialogue %q node %q text cannot be empty", ErrInvalidDialogue, d.ID, nodeID)
		}
		seenResp := make(map[string]struct{}, len(node.Responses))
		for i, resp := range node.Responses {
			if strings.TrimSpace(resp.ID) == "" {
				return fmt.Errorf("%w: dialogue %q node %q responses[%d] id cannot be empty", ErrInvalidDialogue, d.ID, nodeID, i)
			}
			if _, dup := seenResp[resp.ID]; dup {
				return fmt.Errorf("%w: dialogue %q node %q has duplicate response id %q", ErrInvalidDialogue, d.ID, nodeID, resp.ID)
			}
			seenResp[resp.ID] = struct{}{}

			if strings.TrimSpace(resp.Text) == "" {
				return fmt.Errorf("%w: dialogue %q node %q response %q text cannot be empty", ErrInvalidDialogue, d.ID, nodeID, resp.ID)
			}
			if err := resp.Condition.Validate(); err != nil {
				return fmt.Errorf("dialogue %q node %q response %q: %w", d.ID, nodeID, resp.ID, err)
			}
			switch resp.Action {
			case "":
				if strings.TrimSpace(resp.QuestID) != "" {
					return fmt.Errorf("%w: dialogue %q node %q response %q must not specify quest_id without a quest action", ErrInvalidDialogue, d.ID, nodeID, resp.ID)
				}
				if resp.EndsConversation {
					if strings.TrimSpace(resp.NextNodeID) != "" {
						return fmt.Errorf("%w: dialogue %q node %q response %q cannot specify both ends_conversation and next_node_id", ErrInvalidDialogue, d.ID, nodeID, resp.ID)
					}
				} else {
					if strings.TrimSpace(resp.NextNodeID) == "" {
						return fmt.Errorf("%w: dialogue %q node %q response %q must specify next_node_id, action, or ends_conversation", ErrInvalidDialogue, d.ID, nodeID, resp.ID)
					}
					if _, ok := d.Nodes[resp.NextNodeID]; !ok {
						return fmt.Errorf("%w: dialogue %q node %q response %q references missing next_node_id %q", ErrInvalidDialogue, d.ID, nodeID, resp.ID, resp.NextNodeID)
					}
				}
			case ActionOpenMerchant:
				if strings.TrimSpace(resp.QuestID) != "" {
					return fmt.Errorf("%w: dialogue %q node %q response %q action %q must not specify quest_id", ErrInvalidDialogue, d.ID, nodeID, resp.ID, resp.Action)
				}
				if strings.TrimSpace(resp.NextNodeID) != "" {
					return fmt.Errorf("%w: dialogue %q node %q response %q cannot specify both action and next_node_id", ErrInvalidDialogue, d.ID, nodeID, resp.ID)
				}
			case ActionQuestAccept, ActionQuestTurnIn:
				if strings.TrimSpace(resp.QuestID) == "" {
					return fmt.Errorf("%w: dialogue %q node %q response %q action %q requires non-empty quest_id", ErrInvalidDialogue, d.ID, nodeID, resp.ID, resp.Action)
				}
				if resp.EndsConversation && strings.TrimSpace(resp.NextNodeID) != "" {
					return fmt.Errorf("%w: dialogue %q node %q response %q cannot specify both ends_conversation and next_node_id", ErrInvalidDialogue, d.ID, nodeID, resp.ID)
				}
				if strings.TrimSpace(resp.NextNodeID) != "" {
					if _, ok := d.Nodes[resp.NextNodeID]; !ok {
						return fmt.Errorf("%w: dialogue %q node %q response %q references missing next_node_id %q", ErrInvalidDialogue, d.ID, nodeID, resp.ID, resp.NextNodeID)
					}
				}
			default:
				return fmt.Errorf("%w: dialogue %q node %q response %q has unknown action %q", ErrInvalidDialogue, d.ID, nodeID, resp.ID, resp.Action)
			}
		}
	}

	return nil
}

// SelectEntryNode evaluates entry_rules top-to-bottom and returns the first matching node.
func (d Definition) SelectEntryNode(ctx EvalContext) (string, Node, bool) {
	for _, rule := range d.EntryRules {
		if rule.Condition.Evaluate(ctx) {
			node, ok := d.Nodes[rule.NodeID]
			if ok {
				return rule.NodeID, node, true
			}
		}
	}
	return "", Node{}, false
}

// AvailableResponses returns the node's responses whose conditions currently evaluate to true.
func (d Definition) AvailableResponses(nodeID string, ctx EvalContext) ([]Response, bool) {
	node, ok := d.Nodes[nodeID]
	if !ok {
		return nil, false
	}
	out := make([]Response, 0, len(node.Responses))
	for _, resp := range node.Responses {
		if resp.Condition.Evaluate(ctx) {
			out = append(out, resp)
		}
	}
	return out, true
}

// FindResponse returns the matching response on nodeID iff its condition currently evaluates to true.
func (d Definition) FindResponse(nodeID, responseID string, ctx EvalContext) (Response, bool) {
	node, ok := d.Nodes[nodeID]
	if !ok {
		return Response{}, false
	}
	for _, resp := range node.Responses {
		if resp.ID == responseID && resp.Condition.Evaluate(ctx) {
			return resp, true
		}
	}
	return Response{}, false
}
