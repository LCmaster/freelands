package dialogue

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LCmaster/freelands/server/internal/progression"
)

func TestLoadCatalogFromDataDir(t *testing.T) {
	cat, err := LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	for _, id := range []string{"town_guard", "town_informant", "archive_keeper", "innkeeper", "shopkeeper"} {
		if _, ok := cat.Get(id); !ok {
			t.Fatalf("expected dialogue %q in catalog", id)
		}
	}
}

func TestEntryRulesAndResponseFiltering(t *testing.T) {
	def := Definition{
		ID: "trainer",
		EntryRules: []EntryRule{
			{
				Condition: Condition{
					Type:           ConditionDisciplineAtLeast,
					DisciplineID:   progression.DisciplineBlades,
					MinProficiency: 10,
				},
				NodeID: "veteran_greeting",
			},
			{
				Condition: Condition{Type: ConditionAlways},
				NodeID:    "greeting",
			},
		},
		Nodes: map[string]Node{
			"greeting": {
				Text: "Pick up a sword.",
				Responses: []Response{
					{
						ID:         "ask_tip",
						Text:       "Any blade tips?",
						Condition:  &Condition{Type: ConditionDisciplineAtLeast, DisciplineID: progression.DisciplineBlades, MinProficiency: 5},
						NextNodeID: "tip",
					},
					{
						ID:               "leave",
						Text:             "Farewell.",
						EndsConversation: true,
					},
				},
			},
			"veteran_greeting": {
				Text:      "You handle a blade well.",
				Responses: []Response{},
			},
			"tip": {
				Text:      "Keep your guard high.",
				Responses: []Response{},
			},
		},
	}
	if err := def.Validate(); err != nil {
		t.Fatalf("Validate failed: %v", err)
	}

	// Novice picks fallback greeting and filters out ask_tip.
	nodeID, _, ok := def.SelectEntryNode(EvalContext{Disciplines: progression.Disciplines{Blades: 2}})
	if !ok || nodeID != "greeting" {
		t.Fatalf("expected fallback greeting, got (%q, %v)", nodeID, ok)
	}
	avail, ok := def.AvailableResponses("greeting", EvalContext{Disciplines: progression.Disciplines{Blades: 2}})
	if !ok || len(avail) != 1 || avail[0].ID != "leave" {
		t.Fatalf("expected only leave response, got %+v", avail)
	}
	if _, ok := def.FindResponse("greeting", "ask_tip", EvalContext{Disciplines: progression.Disciplines{Blades: 2}}); ok {
		t.Fatal("expected ask_tip to be unavailable at Blades 2")
	}

	// Blades 5 unlocks ask_tip while still entering greeting.
	avail, _ = def.AvailableResponses("greeting", EvalContext{Disciplines: progression.Disciplines{Blades: 5}})
	if len(avail) != 2 || avail[0].ID != "ask_tip" || avail[1].ID != "leave" {
		t.Fatalf("expected [ask_tip, leave] at Blades 5, got %+v", avail)
	}
	if _, ok := def.FindResponse("greeting", "ask_tip", EvalContext{Disciplines: progression.Disciplines{Blades: 5}}); !ok {
		t.Fatal("expected ask_tip to be available at Blades 5")
	}

	// Blades 10 matches first conditional entry rule.
	nodeID, _, ok = def.SelectEntryNode(EvalContext{Disciplines: progression.Disciplines{Blades: 10}})
	if !ok || nodeID != "veteran_greeting" {
		t.Fatalf("expected veteran_greeting at Blades 10, got (%q, %v)", nodeID, ok)
	}
}

func TestActionOpenMerchantValidation(t *testing.T) {
	makeDef := func(resp Response) Definition {
		return Definition{
			ID: "merchant_dlg",
			EntryRules: []EntryRule{
				{Condition: Condition{Type: ConditionAlways}, NodeID: "greeting"},
			},
			Nodes: map[string]Node{
				"greeting": {
					Text:      "Welcome.",
					Responses: []Response{resp},
				},
				"other": {
					Text:      "Other.",
					Responses: []Response{},
				},
			},
		}
	}

	if err := makeDef(Response{
		ID:               "browse_with_end",
		Text:             "Show wares.",
		Action:           ActionOpenMerchant,
		EndsConversation: true,
	}).Validate(); err != nil {
		t.Fatalf("expected open_merchant with ends_conversation valid, got %v", err)
	}

	if err := makeDef(Response{
		ID:     "browse_no_end",
		Text:   "Show wares.",
		Action: ActionOpenMerchant,
	}).Validate(); err != nil {
		t.Fatalf("expected open_merchant without ends_conversation valid, got %v", err)
	}

	if err := makeDef(Response{
		ID:     "bad_action",
		Text:   "Free gold.",
		Action: ActionType("grant_gold"),
	}).Validate(); !errors.Is(err, ErrInvalidDialogue) {
		t.Fatalf("expected ErrInvalidDialogue for unknown action, got %v", err)
	}

	if err := makeDef(Response{
		ID:         "action_and_next",
		Text:       "Both.",
		Action:     ActionOpenMerchant,
		NextNodeID: "other",
	}).Validate(); !errors.Is(err, ErrInvalidDialogue) {
		t.Fatalf("expected ErrInvalidDialogue when action and next_node_id are both set, got %v", err)
	}
}

func TestLoadCatalogValidationErrors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		isErr bool
	}{
		{
			name: "missing fallback always rule",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"discipline_at_least","discipline_id":"blades","min_proficiency":5},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "fallback always rule not last",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"always"},"node_id":"n"},{"condition":{"type":"discipline_at_least","discipline_id":"blades","min_proficiency":10},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "duplicate fallback always rules",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"always"},"node_id":"n"},{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "entry rule missing node",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"always"},"node_id":"missing"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "response missing next_node_id",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[{"id":"r","text":"go","next_node_id":"missing"}]}}}`,
			},
			isErr: true,
		},
		{
			name: "duplicate response ids in node",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[{"id":"r","text":"one","ends_conversation":true},{"id":"r","text":"two","ends_conversation":true}]}}}`,
			},
			isErr: true,
		},
		{
			name: "duplicate dialogue ids across files",
			files: map[string]string{
				"a.json": `{"id":"dup","entry_rules":[{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
				"b.json": `{"id":"dup","entry_rules":[{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "ends_conversation combined with next_node_id",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[{"id":"r","text":"bye","ends_conversation":true,"next_node_id":"n"}]}}}`,
			},
			isErr: true,
		},
		{
			name: "unknown condition type",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"faction_standing_at_least"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "invalid discipline in condition",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"discipline_at_least","discipline_id":"defense","min_proficiency":10},"node_id":"n"},{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "min_proficiency exceeds 999",
			files: map[string]string{
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"discipline_at_least","discipline_id":"blades","min_proficiency":1000},"node_id":"n"},{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
			isErr: true,
		},
		{
			name: "unknown JSON field rejected",
			files: map[string]string{
				"a.json": `{"id":"a","extra":true,"entry_rules":[{"condition":{"type":"always"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dlgDir := filepath.Join(root, "dialogues")
			if err := os.MkdirAll(dlgDir, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, body := range tc.files {
				if err := os.WriteFile(filepath.Join(dlgDir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, err := LoadCatalog(root)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if tc.isErr && !errors.Is(err, ErrInvalidDialogue) {
				t.Fatalf("expected ErrInvalidDialogue, got %v", err)
			}
		})
	}
}

type stubQuestEval struct {
	available    map[string]bool
	active       map[string]bool
	readyToTurn  map[string]bool
	completed    map[string]bool
}

func (s stubQuestEval) IsQuestAvailable(id string) bool     { return s.available[id] }
func (s stubQuestEval) IsQuestActive(id string) bool        { return s.active[id] }
func (s stubQuestEval) IsQuestReadyToTurnIn(id string) bool { return s.readyToTurn[id] }
func (s stubQuestEval) IsQuestCompleted(id string) bool     { return s.completed[id] }

func TestQuestConditionsEvaluationAndNilSafety(t *testing.T) {
	cases := []struct {
		name string
		cond Condition
		eval stubQuestEval
		want bool
	}{
		{
			name: "quest_available true",
			cond: Condition{Type: ConditionQuestAvailable, QuestID: "q1"},
			eval: stubQuestEval{available: map[string]bool{"q1": true}},
			want: true,
		},
		{
			name: "quest_available false",
			cond: Condition{Type: ConditionQuestAvailable, QuestID: "q1"},
			eval: stubQuestEval{},
			want: false,
		},
		{
			name: "quest_active true",
			cond: Condition{Type: ConditionQuestActive, QuestID: "q1"},
			eval: stubQuestEval{active: map[string]bool{"q1": true}},
			want: true,
		},
		{
			name: "quest_ready_to_turn_in true",
			cond: Condition{Type: ConditionQuestReadyToTurnIn, QuestID: "q1"},
			eval: stubQuestEval{readyToTurn: map[string]bool{"q1": true}},
			want: true,
		},
		{
			name: "quest_completed true",
			cond: Condition{Type: ConditionQuestCompleted, QuestID: "q1"},
			eval: stubQuestEval{completed: map[string]bool{"q1": true}},
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cond.Validate(); err != nil {
				t.Fatalf("Validate failed: %v", err)
			}
			if got := tc.cond.Evaluate(EvalContext{Quests: tc.eval}); got != tc.want {
				t.Fatalf("Evaluate = %v, want %v", got, tc.want)
			}
			if got := tc.cond.Evaluate(EvalContext{Quests: nil}); got {
				t.Fatalf("expected false when Quests evaluator is nil, got true")
			}
		})
	}
}

func TestQuestActionsAndConditionsValidation(t *testing.T) {
	makeDef := func(resp Response) Definition {
		return Definition{
			ID: "quest_npc",
			EntryRules: []EntryRule{
				{Condition: Condition{Type: ConditionAlways}, NodeID: "greeting"},
			},
			Nodes: map[string]Node{
				"greeting": {
					Text:      "Need help?",
					Responses: []Response{resp},
				},
				"ack": {
					Text:      "Good.",
					Responses: []Response{},
				},
			},
		}
	}

	validResponses := []Response{
		{ID: "acc_next", Text: "Accept", Action: ActionQuestAccept, QuestID: "q1", NextNodeID: "ack"},
		{ID: "acc_end", Text: "Accept", Action: ActionQuestAccept, QuestID: "q1", EndsConversation: true},
		{ID: "acc_term", Text: "Accept", Action: ActionQuestAccept, QuestID: "q1"},
		{ID: "turn_next", Text: "Turn in", Action: ActionQuestTurnIn, QuestID: "q1", NextNodeID: "ack"},
		{ID: "turn_end", Text: "Turn in", Action: ActionQuestTurnIn, QuestID: "q1", EndsConversation: true},
		{ID: "turn_term", Text: "Turn in", Action: ActionQuestTurnIn, QuestID: "q1"},
	}
	for _, r := range validResponses {
		if err := makeDef(r).Validate(); err != nil {
			t.Fatalf("expected valid response %q, got %v", r.ID, err)
		}
	}

	invalidResponses := []struct {
		name string
		resp Response
	}{
		{"quest_accept missing quest_id", Response{ID: "r", Text: "Accept", Action: ActionQuestAccept, NextNodeID: "ack"}},
		{"quest_turn_in missing quest_id", Response{ID: "r", Text: "Turn in", Action: ActionQuestTurnIn, EndsConversation: true}},
		{"quest_accept missing next_node_id", Response{ID: "r", Text: "Accept", Action: ActionQuestAccept, QuestID: "q1", NextNodeID: "missing"}},
		{"quest_accept ends_conversation and next_node_id", Response{ID: "r", Text: "Accept", Action: ActionQuestAccept, QuestID: "q1", EndsConversation: true, NextNodeID: "ack"}},
		{"quest_turn_in ends_conversation and next_node_id", Response{ID: "r", Text: "Turn in", Action: ActionQuestTurnIn, QuestID: "q1", EndsConversation: true, NextNodeID: "ack"}},
		{"non-quest response with quest_id", Response{ID: "r", Text: "Go", QuestID: "q1", NextNodeID: "ack"}},
		{"open_merchant with quest_id", Response{ID: "r", Text: "Shop", Action: ActionOpenMerchant, QuestID: "q1", EndsConversation: true}},
		{"quest_abandon not allowed", Response{ID: "r", Text: "Abandon", Action: ActionType("quest_abandon"), QuestID: "q1"}},
	}
	for _, tc := range invalidResponses {
		t.Run(tc.name, func(t *testing.T) {
			if err := makeDef(tc.resp).Validate(); !errors.Is(err, ErrInvalidDialogue) {
				t.Fatalf("expected ErrInvalidDialogue, got %v", err)
			}
		})
	}

	invalidConditions := []struct {
		name string
		cond Condition
	}{
		{"quest_available empty quest_id", Condition{Type: ConditionQuestAvailable}},
		{"quest_active whitespace quest_id", Condition{Type: ConditionQuestActive, QuestID: "   "}},
		{"quest_ready_to_turn_in with discipline", Condition{Type: ConditionQuestReadyToTurnIn, QuestID: "q1", DisciplineID: progression.DisciplineBlades}},
		{"quest_completed with min_proficiency", Condition{Type: ConditionQuestCompleted, QuestID: "q1", MinProficiency: 5}},
		{"always with quest_id", Condition{Type: ConditionAlways, QuestID: "q1"}},
		{"discipline_at_least with quest_id", Condition{Type: ConditionDisciplineAtLeast, DisciplineID: progression.DisciplineBlades, MinProficiency: 5, QuestID: "q1"}},
	}
	for _, tc := range invalidConditions {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cond.Validate(); !errors.Is(err, ErrInvalidDialogue) {
				t.Fatalf("expected ErrInvalidDialogue, got %v", err)
			}
		})
	}
}

func TestCatalogValidateQuestReferences(t *testing.T) {
	validExists := func(id string) bool { return id == "q_exists" }

	okCat := &Catalog{
		Definitions: map[string]Definition{
			"npc": {
				ID: "npc",
				EntryRules: []EntryRule{
					{Condition: Condition{Type: ConditionQuestActive, QuestID: "q_exists"}, NodeID: "n"},
					{Condition: Condition{Type: ConditionAlways}, NodeID: "n"},
				},
				Nodes: map[string]Node{
					"n": {
						Text: "Hi",
						Responses: []Response{
							{
								ID:        "r",
								Text:      "Accept",
								Condition: &Condition{Type: ConditionQuestAvailable, QuestID: "q_exists"},
								Action:    ActionQuestAccept,
								QuestID:   "q_exists",
							},
						},
					},
				},
			},
		},
	}
	if err := okCat.ValidateQuestReferences(validExists); err != nil {
		t.Fatalf("expected valid quest references, got %v", err)
	}

	tests := []struct {
		name string
		def  Definition
	}{
		{
			name: "missing entry rule quest",
			def: Definition{
				ID: "npc",
				EntryRules: []EntryRule{
					{Condition: Condition{Type: ConditionQuestCompleted, QuestID: "q_missing"}, NodeID: "n"},
					{Condition: Condition{Type: ConditionAlways}, NodeID: "n"},
				},
				Nodes: map[string]Node{"n": {Text: "Hi", Responses: []Response{}}},
			},
		},
		{
			name: "missing response condition quest",
			def: Definition{
				ID: "npc",
				EntryRules: []EntryRule{
					{Condition: Condition{Type: ConditionAlways}, NodeID: "n"},
				},
				Nodes: map[string]Node{
					"n": {
						Text: "Hi",
						Responses: []Response{
							{
								ID:               "r",
								Text:             "Ask",
								Condition:        &Condition{Type: ConditionQuestReadyToTurnIn, QuestID: "q_missing"},
								EndsConversation: true,
							},
						},
					},
				},
			},
		},
		{
			name: "missing response action quest",
			def: Definition{
				ID: "npc",
				EntryRules: []EntryRule{
					{Condition: Condition{Type: ConditionAlways}, NodeID: "n"},
				},
				Nodes: map[string]Node{
					"n": {
						Text: "Hi",
						Responses: []Response{
							{
								ID:      "r",
								Text:    "Turn in",
								Action:  ActionQuestTurnIn,
								QuestID: "q_missing",
							},
						},
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cat := &Catalog{Definitions: map[string]Definition{tc.def.ID: tc.def}}
			if err := cat.ValidateQuestReferences(validExists); !errors.Is(err, ErrInvalidDialogue) {
				t.Fatalf("expected ErrInvalidDialogue, got %v", err)
			}
		})
	}
}
