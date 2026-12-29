package npc_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

func loadQuestTestFixture(t *testing.T) (*item.Catalog, *quest.Catalog, *stage.Stage, *stage.Player) {
	t.Helper()
	const dataDir = "../../../../../data"
	itemCat, err := item.LoadCatalog(dataDir)
	if err != nil {
		t.Fatalf("item.LoadCatalog: %v", err)
	}

	qDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(qDir, "quests"), 0o755); err != nil {
		t.Fatal(err)
	}
	slayRaw := `{
  "id": "slay_wolves",
  "title": "Wolf Bounty",
  "description": "Clear wolves near the woods.",
  "turn_in_target_id": "/characters/humanoids/guards/town_guard",
  "repeatable": false,
  "objectives": [
    {
      "id": "kill_wolf",
      "type": "kill",
      "description": "Slay 1 wolf",
      "target_archetype_id": "/creatures/wildlife/wolf",
      "required_count": 1
    }
  ],
  "rewards": [
    {
      "item_def_id": "/consumables/minor_healing_potion",
      "quantity": 1
    }
  ]
}`
	patrolRaw := `{
  "id": "repeatable_patrol",
  "title": "Guard Check-In",
  "description": "Speak with the guard.",
  "repeatable": true,
  "objectives": [
    {
      "id": "talk_guard",
      "type": "interact",
      "description": "Talk to guard",
      "target_id": "/characters/humanoids/guards/town_guard",
      "required_count": 1
    }
  ],
  "rewards": []
}`
	if err := os.WriteFile(filepath.Join(qDir, "quests", "slay_wolves.json"), []byte(slayRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qDir, "quests", "repeatable_patrol.json"), []byte(patrolRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	questCat, err := quest.LoadCatalog(qDir, itemCat, func(string) bool { return true })
	if err != nil {
		t.Fatalf("quest.LoadCatalog: %v", err)
	}

	s := stage.New(stage.NewStageID(), "quest_test", "Quest Test", 20, 20, nil, nil)
	s.ItemCatalog = itemCat
	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Adventurer",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatal(err)
	}
	p := &stage.Player{Character: ch}
	s.SetSpawnPoint(stage.DefaultSpawnPoint, s.ResolveSpawnPoint(stage.DefaultSpawnPoint))
	s.AddPlayer(p, stage.DefaultSpawnPoint)
	return itemCat, questCat, s, p
}

func TestQuestAcceptTrackCompleteAndAbandon(t *testing.T) {
	_, questCat, s, p := loadQuestTestFixture(t)
	qsys := npc.NewQuest(questCat)
	now := time.Unix(1000, 0).UTC()

	// Accept unknown quest fails
	if _, err := qsys.Accept(s, p, "nonexistent", now); !errors.Is(err, quest.ErrQuestNotFound) {
		t.Fatalf("expected ErrQuestNotFound, got %v", err)
	}

	// Accept slay_wolves
	if !qsys.IsAvailable(s, p, "slay_wolves") {
		t.Fatal("expected slay_wolves to be available")
	}
	prog, err := qsys.Accept(s, p, "slay_wolves", now)
	if err != nil {
		t.Fatalf("Accept failed: %v", err)
	}
	qsys.CommitProgress(s, p, prog)
	if !qsys.IsActive(s, p, "slay_wolves") {
		t.Fatal("expected slay_wolves to be active")
	}
	if _, err := qsys.Accept(s, p, "slay_wolves", now); !errors.Is(err, quest.ErrQuestAlreadyActive) {
		t.Fatalf("expected ErrQuestAlreadyActive, got %v", err)
	}

	// Cannot complete before objectives done
	if _, err := qsys.PrepareTurnIn(s, p, "slay_wolves", npc.TurnInContext{TargetArchetypeID: "/characters/humanoids/guards/town_guard"}, now); !errors.Is(err, quest.ErrObjectivesIncomplete) {
		t.Fatalf("expected ErrObjectivesIncomplete, got %v", err)
	}

	// Kill objective progresses
	updates := qsys.OnCreatureKilled(s, p, "/creatures/wildlife/wolf", now)
	if len(updates) != 1 {
		t.Fatalf("expected 1 quest update on wolf kill, got %d", len(updates))
	}
	qsys.CommitProgress(s, p, updates[0])
	if !qsys.IsReadyToTurnIn(s, p, "slay_wolves") {
		t.Fatal("expected slay_wolves ready to turn in")
	}

	// Wrong turn-in target rejected
	if _, err := qsys.PrepareTurnIn(s, p, "slay_wolves", npc.TurnInContext{TargetArchetypeID: "/wrong/npc"}, now); !errors.Is(err, quest.ErrTurnInTargetRequired) {
		t.Fatalf("expected ErrTurnInTargetRequired, got %v", err)
	}

	// Turn in succeeds and grants reward
	plan, err := qsys.PrepareTurnIn(s, p, "slay_wolves", npc.TurnInContext{TargetArchetypeID: "/characters/humanoids/guards/town_guard"}, now)
	if err != nil {
		t.Fatalf("PrepareTurnIn failed: %v", err)
	}
	qsys.ApplyTurnIn(s, p, plan)
	if !qsys.IsCompleted(s, p, "slay_wolves") {
		t.Fatal("expected slay_wolves completed")
	}
	inv, _ := ecs.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if inv.TotalQuantity("/consumables/minor_healing_potion") != 1 {
		t.Fatalf("expected 1 minor_healing_potion reward in inventory")
	}

	// Non-repeatable cannot be re-accepted
	if _, err := qsys.Accept(s, p, "slay_wolves", now); !errors.Is(err, quest.ErrQuestAlreadyCompleted) {
		t.Fatalf("expected ErrQuestAlreadyCompleted, got %v", err)
	}

	// Abandon on inactive fails
	if _, err := qsys.Abandon(s, p, "repeatable_patrol", now); !errors.Is(err, quest.ErrQuestNotActive) {
		t.Fatalf("expected ErrQuestNotActive, got %v", err)
	}

	// Repeatable quest: accept -> abandon -> re-accept -> interact -> complete -> re-accept
	rp, err := qsys.Accept(s, p, "repeatable_patrol", now)
	if err != nil {
		t.Fatalf("Accept repeatable failed: %v", err)
	}
	qsys.CommitProgress(s, p, rp)
	ab, err := qsys.Abandon(s, p, "repeatable_patrol", now)
	if err != nil {
		t.Fatalf("Abandon failed: %v", err)
	}
	qsys.CommitProgress(s, p, ab)
	if qsys.IsActive(s, p, "repeatable_patrol") {
		t.Fatal("expected repeatable_patrol inactive after abandon")
	}

	rp2, err := qsys.Accept(s, p, "repeatable_patrol", now)
	if err != nil {
		t.Fatalf("re-Accept after abandon failed: %v", err)
	}
	qsys.CommitProgress(s, p, rp2)
	iu := qsys.OnEntityInteracted(s, p, "/characters/humanoids/guards/town_guard", now)
	if len(iu) != 1 {
		t.Fatalf("expected 1 interact update, got %d", len(iu))
	}
	qsys.CommitProgress(s, p, iu[0])
	plan2, err := qsys.PrepareTurnIn(s, p, "repeatable_patrol", npc.TurnInContext{}, now)
	if err != nil {
		t.Fatalf("PrepareTurnIn repeatable failed: %v", err)
	}
	qsys.ApplyTurnIn(s, p, plan2)
	if !qsys.IsAvailable(s, p, "repeatable_patrol") {
		t.Fatal("expected completed repeatable quest to remain available")
	}
}
