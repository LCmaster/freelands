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
				"a.json": `{"id":"a","entry_rules":[{"condition":{"type":"quest_completed"},"node_id":"n"}],"nodes":{"n":{"text":"hi","responses":[]}}}`,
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
