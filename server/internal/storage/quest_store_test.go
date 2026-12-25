package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

func TestCharacterQuestStorePersistenceAndAtomicTurnIn(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "quests.db")
	db, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("Open sqlite failed: %v", err)
	}

	accID, chID := seedTestAccountAndCharacter(t, db, "QuestHero")
	now := time.Unix(1700000000, 0).UTC()

	// Seed initial carried inventory (3 wolf pelts).
	initialItems := []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/materials/wolf_pelt",
			Quantity:     3,
		},
	}
	if err := db.CharacterItems().SaveCharacterState(ctx, chID, initialItems); err != nil {
		t.Fatalf("SaveCharacterState failed: %v", err)
	}

	// Save active quest with partial progress.
	activeRec := character.QuestRecord{
		QuestID:       "pelt_shipment",
		Status:        quest.StatusActive,
		Objectives:    map[quest.ObjectiveID]int32{"deliver_pelts": 3},
		RewardGranted: false,
		AcceptedAt:    now,
		UpdatedAt:     now,
	}
	if err := db.CharacterQuests().SaveCharacterQuest(ctx, chID, activeRec); err != nil {
		t.Fatalf("SaveCharacterQuest failed: %v", err)
	}

	// Atomic turn-in failure on invalid item record (CHECK violation) rolls back quest AND keeps old items.
	completedAt := now.Add(time.Minute)
	completedRec := character.QuestRecord{
		QuestID:       "pelt_shipment",
		Status:        quest.StatusCompleted,
		Objectives:    map[quest.ObjectiveID]int32{"deliver_pelts": 3},
		RewardGranted: true,
		AcceptedAt:    now,
		UpdatedAt:     completedAt,
		CompletedAt:   &completedAt,
	}
	badItems := []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/weapons/worn_shortsword",
			InstanceID:   uuid.NewString(),
			Quantity:     2, // violates CHECK (instance_id IS NOT NULL AND quantity = 1)
		},
	}
	if err := db.CharacterQuests().CompleteQuestTurnIn(ctx, chID, completedRec, badItems); err == nil {
		t.Fatal("expected CompleteQuestTurnIn failure on CHECK constraint violation")
	}

	// Verify rollback left quest active and pelts untouched.
	afterFailQuests, err := db.CharacterQuests().LoadCharacterQuests(ctx, chID)
	if err != nil || len(afterFailQuests) != 1 || afterFailQuests[0].Status != quest.StatusActive || afterFailQuests[0].RewardGranted {
		t.Fatalf("expected quest to remain active after failed turn-in, got %+v err=%v", afterFailQuests, err)
	}
	afterFailItems, err := db.CharacterItems().LoadCharacterItems(ctx, chID)
	if err != nil || len(afterFailItems) != 1 || afterFailItems[0].DefinitionID != "/materials/wolf_pelt" || afterFailItems[0].Quantity != 3 {
		t.Fatalf("expected pelts untouched after failed turn-in, got %+v err=%v", afterFailItems, err)
	}

	// Successful atomic turn-in consumes pelts, grants rewards, and marks completed in one transaction.
	rewardItems := []character.ItemRecord{
		{
			Container:    character.ContainerInventory,
			Slot:         "0",
			DefinitionID: "/consumables/travelers_tonic",
			Quantity:     1,
		},
		{
			Container:    character.ContainerInventory,
			Slot:         "1",
			DefinitionID: "/currency/gold_coin",
			Quantity:     30,
		},
	}
	if err := db.CharacterQuests().CompleteQuestTurnIn(ctx, chID, completedRec, rewardItems); err != nil {
		t.Fatalf("CompleteQuestTurnIn failed: %v", err)
	}

	// Duplicate turn-in must fail with ErrQuestAlreadyCompleted.
	if err := db.CharacterQuests().CompleteQuestTurnIn(ctx, chID, completedRec, rewardItems); !errors.Is(err, quest.ErrQuestAlreadyCompleted) {
		t.Fatalf("expected ErrQuestAlreadyCompleted on duplicate turn-in, got %v", err)
	}

	// Re-open database from disk to verify persistence across restart.
	if err := db.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	db2, err := Open(ctx, Options{Driver: DriverSQLite, DSN: dsn, Logger: logger.Nop()})
	if err != nil {
		t.Fatalf("re-Open sqlite failed: %v", err)
	}
	defer db2.Close()

	loadedQuests, err := db2.CharacterQuests().LoadCharacterQuests(ctx, chID)
	if err != nil || len(loadedQuests) != 1 || loadedQuests[0].Status != quest.StatusCompleted || !loadedQuests[0].RewardGranted || loadedQuests[0].CompletedAt == nil {
		t.Fatalf("expected persisted completed quest, got %+v err=%v", loadedQuests, err)
	}
	loadedItems, err := db2.CharacterItems().LoadCharacterItems(ctx, chID)
	if err != nil || len(loadedItems) != 2 {
		t.Fatalf("expected 2 persisted reward items, got %+v err=%v", loadedItems, err)
	}

	// Deleting character cascades to character_quests and character_quest_objectives.
	if err := db2.Characters().DeleteByIDAndAccount(ctx, chID, accID); err != nil {
		t.Fatalf("DeleteByIDAndAccount failed: %v", err)
	}
	var qCount, oCount int
	if err := db2.sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM character_quests WHERE character_id = ?", chID.String()).Scan(&qCount); err != nil {
		t.Fatal(err)
	}
	if err := db2.sqlDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM character_quest_objectives WHERE character_id = ?", chID.String()).Scan(&oCount); err != nil {
		t.Fatal(err)
	}
	if qCount != 0 || oCount != 0 {
		t.Fatalf("expected cascaded deletion of quests and objectives, got q=%d o=%d", qCount, oCount)
	}
}
