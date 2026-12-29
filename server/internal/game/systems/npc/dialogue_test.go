package npc_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/google/uuid"
)

func loadTestDialogueCatalog(t *testing.T) *dialogue.Catalog {
	t.Helper()
	dir := t.TempDir()
	dlgDir := filepath.Join(dir, "dialogues")
	if err := os.MkdirAll(dlgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	merchantRaw := `{
  "id": "merchant_chat",
  "entry_rules": [{ "condition": { "type": "always" }, "node_id": "greet" }],
  "nodes": {
    "greet": {
      "text": "Welcome, traveler.",
      "responses": [
        { "id": "more", "text": "Tell me more.", "next_node_id": "info" },
        { "id": "trade", "text": "Show wares.", "action": "open_merchant" },
        { "id": "bye", "text": "Goodbye.", "ends_conversation": true }
      ]
    },
    "info": {
      "text": "Safe travels ahead."
    }
  }
}`
	terminalRaw := `{
  "id": "terminal_only",
  "entry_rules": [{ "condition": { "type": "always" }, "node_id": "line" }],
  "nodes": {
    "line": { "text": "Stay vigilant." }
  }
}`
	if err := os.WriteFile(filepath.Join(dlgDir, "merchant_chat.json"), []byte(merchantRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dlgDir, "terminal_only.json"), []byte(terminalRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := dialogue.LoadCatalog(dir)
	if err != nil {
		t.Fatalf("dialogue.LoadCatalog: %v", err)
	}
	return cat
}

func setupDialogueTestStage(dlgID string) (*stage.Stage, ecs.EntityID, ecs.EntityID) {
	s := stage.New(stage.NewStageID(), "dlg_test", "Dialogue Test", 20, 20, nil, nil)
	actorID := s.SpawnEntity(uuid.New(), "Player", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 2, Z: 2}))
	npcID := s.SpawnEntity(uuid.New(), "Keeper", stage.EntityNPC, "", spatial.NewTransform(spatial.Vec3{X: 3, Z: 2}))
	ecs.Set(s.ECS, npcID, stage.InteractableComponent{Action: stage.ActionNPCTalk, Label: "Talk", Range: 3.5})
	if dlgID != "" {
		ecs.Set(s.ECS, npcID, stage.DialogueComponent{DialogueID: dlgID})
	}
	return s, actorID, npcID
}

func TestDialogueStartValidateAdvanceAndRefresh(t *testing.T) {
	d := npc.NewDialogue(loadTestDialogueCatalog(t))
	s, actorID, npcID := setupDialogueTestStage("merchant_chat")

	// Start branching dialogue
	active, view, err := d.Start(s, actorID, npcID)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if active == nil || view.IsTerminal || view.NPCName != "Keeper" || len(view.Responses) != 3 {
		t.Fatalf("unexpected start result: active=%+v view=%+v", active, view)
	}

	// ValidateActive succeeds while in range and alive
	if reason, ok := d.ValidateActive(s, actorID, active); !ok || reason != "" {
		t.Fatalf("expected active valid, got (%q, %v)", reason, ok)
	}

	// RefreshView returns current node choices
	refreshed, ok := d.RefreshView(s, actorID, active)
	if !ok || refreshed.NodeID != "greet" || len(refreshed.Responses) != 3 {
		t.Fatalf("unexpected RefreshView: ok=%v view=%+v", ok, refreshed)
	}

	// Session mismatch rejected
	if _, err := d.ValidateChoice(s, actorID, active, "wrong-session", npcID, "greet", "more"); !errors.Is(err, npc.ErrDialogueSessionMismatch) {
		t.Fatalf("expected ErrDialogueSessionMismatch, got %v", err)
	}

	// Unknown response rejected
	if _, err := d.ValidateChoice(s, actorID, active, active.SessionID, npcID, "greet", "missing"); !errors.Is(err, npc.ErrDialogueResponseUnavailable) {
		t.Fatalf("expected ErrDialogueResponseUnavailable, got %v", err)
	}

	// Choosing "more" transitions to terminal "info" node
	res, err := d.Choose(s, actorID, active, active.SessionID, npcID, "greet", "more")
	if err != nil {
		t.Fatalf("Choose(more) failed: %v", err)
	}
	if res.NextSession != nil || res.EndedReason != npc.DialogueEndCompleted || res.View == nil || !res.View.IsTerminal {
		t.Fatalf("expected terminal transition, got %+v", res)
	}

	// Choosing "trade" returns ActionOpenMerchant and ends dialogue
	resTrade, err := d.Choose(s, actorID, active, active.SessionID, npcID, "greet", "trade")
	if err != nil {
		t.Fatalf("Choose(trade) failed: %v", err)
	}
	if resTrade.Action != dialogue.ActionOpenMerchant || resTrade.EndedReason != npc.DialogueEndCompleted {
		t.Fatalf("expected open_merchant completion, got %+v", resTrade)
	}

	// Out-of-range invalidates active dialogue
	actorTr, _ := ecs.Get[spatial.Transform](s.ECS, actorID)
	actorTr.Position = spatial.Vec3{X: 15, Z: 15}
	if reason, ok := d.ValidateActive(s, actorID, active); ok || reason != npc.DialogueEndOutOfRange {
		t.Fatalf("expected DialogueEndOutOfRange, got (%q, %v)", reason, ok)
	}
	if _, _, err := d.Start(s, actorID, npcID); !errors.Is(err, stage.ErrOutOfRange) {
		t.Fatalf("expected ErrOutOfRange on Start, got %v", err)
	}
}

func TestDialogueTerminalOnlyAndErrorCases(t *testing.T) {
	d := npc.NewDialogue(loadTestDialogueCatalog(t))

	s, actorID, npcID := setupDialogueTestStage("terminal_only")
	active, view, err := d.Start(s, actorID, npcID)
	if err != nil {
		t.Fatalf("Start terminal_only failed: %v", err)
	}
	if active != nil || !view.IsTerminal || view.Text != "Stay vigilant." {
		t.Fatalf("expected nil session + terminal view, got active=%+v view=%+v", active, view)
	}

	// Missing DialogueComponent
	sNoDlg, a2, n2 := setupDialogueTestStage("")
	if _, _, err := d.Start(sNoDlg, a2, n2); !errors.Is(err, stage.ErrNotInteractable) {
		t.Fatalf("expected ErrNotInteractable for missing dialogue, got %v", err)
	}

	// Dead target invalidates dialogue
	ecs.Set(s.ECS, npcID, stage.DeathComponent{})
	if _, _, err := d.Start(s, actorID, npcID); !errors.Is(err, stage.ErrNotInteractable) {
		t.Fatalf("expected ErrNotInteractable for dead NPC, got %v", err)
	}

	// Nil active session
	if _, err := d.ValidateChoice(s, actorID, nil, "s1", npcID, "n1", "r1"); !errors.Is(err, npc.ErrNoActiveDialogue) {
		t.Fatalf("expected ErrNoActiveDialogue, got %v", err)
	}
}
