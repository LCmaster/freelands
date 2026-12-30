package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/quest"
)

type CharacterQuestStore struct {
	db *sql.DB
	d  dialect
}

var _ character.QuestStore = (*CharacterQuestStore)(nil)

func formatQuestTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func formatOptionalQuestTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatQuestTime(*t)
}

func parseQuestTime(raw string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, raw)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *CharacterQuestStore) LoadCharacterQuests(ctx context.Context, characterID character.CharacterID) ([]character.QuestRecord, error) {
	if characterID.IsNil() {
		return nil, character.ErrInvalidCharacterId
	}

	var exists int
	err := s.db.QueryRowContext(ctx, s.d.rebind(`SELECT 1 FROM characters WHERE id = ?`), characterID.String()).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, character.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check character existence: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, s.d.rebind(`
		SELECT quest_id, status, reward_granted, accepted_at, updated_at, completed_at, abandoned_at
		FROM character_quests
		WHERE character_id = ?
		ORDER BY quest_id
	`), characterID.String())
	if err != nil {
		return nil, fmt.Errorf("load character quests: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var records []character.QuestRecord
	byID := make(map[quest.QuestID]int)
	for rows.Next() {
		var (
			questID       string
			status        string
			rewardGranted int
			acceptedRaw   string
			updatedRaw    string
			completedRaw  sql.NullString
			abandonedRaw  sql.NullString
		)
		if err := rows.Scan(&questID, &status, &rewardGranted, &acceptedRaw, &updatedRaw, &completedRaw, &abandonedRaw); err != nil {
			return nil, fmt.Errorf("scan character quest: %w", err)
		}
		acceptedAt, err := parseQuestTime(acceptedRaw)
		if err != nil {
			return nil, fmt.Errorf("parse quest %q accepted_at: %w", questID, err)
		}
		updatedAt, err := parseQuestTime(updatedRaw)
		if err != nil {
			return nil, fmt.Errorf("parse quest %q updated_at: %w", questID, err)
		}
		var completedAt *time.Time
		if completedRaw.Valid {
			t, err := parseQuestTime(completedRaw.String)
			if err != nil {
				return nil, fmt.Errorf("parse quest %q completed_at: %w", questID, err)
			}
			completedAt = &t
		}
		var abandonedAt *time.Time
		if abandonedRaw.Valid {
			t, err := parseQuestTime(abandonedRaw.String)
			if err != nil {
				return nil, fmt.Errorf("parse quest %q abandoned_at: %w", questID, err)
			}
			abandonedAt = &t
		}

		qid := quest.QuestID(questID)
		byID[qid] = len(records)
		records = append(records, character.QuestRecord{
			QuestID:       qid,
			Status:        quest.Status(status),
			Objectives:    make(map[quest.ObjectiveID]int32),
			RewardGranted: rewardGranted != 0,
			AcceptedAt:    acceptedAt,
			UpdatedAt:     updatedAt,
			CompletedAt:   completedAt,
			AbandonedAt:   abandonedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate character quests: %w", err)
	}

	if len(records) == 0 {
		return records, nil
	}

	objRows, err := s.db.QueryContext(ctx, s.d.rebind(`
		SELECT quest_id, objective_id, progress
		FROM character_quest_objectives
		WHERE character_id = ?
		ORDER BY quest_id, objective_id
	`), characterID.String())
	if err != nil {
		return nil, fmt.Errorf("load character quest objectives: %w", err)
	}
	defer func() { _ = objRows.Close() }()

	for objRows.Next() {
		var (
			questID  string
			objID    string
			progress int32
		)
		if err := objRows.Scan(&questID, &objID, &progress); err != nil {
			return nil, fmt.Errorf("scan character quest objective: %w", err)
		}
		if idx, ok := byID[quest.QuestID(questID)]; ok {
			records[idx].Objectives[quest.ObjectiveID(objID)] = progress
		}
	}
	if err := objRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate character quest objectives: %w", err)
	}

	return records, nil
}

func replaceQuestObjectivesTx(ctx context.Context, tx *sql.Tx, d dialect, characterID character.CharacterID, record character.QuestRecord) error {
	if _, err := tx.ExecContext(ctx, d.rebind(`
		DELETE FROM character_quest_objectives
		WHERE character_id = ? AND quest_id = ?
	`), characterID.String(), string(record.QuestID)); err != nil {
		return fmt.Errorf("clear quest objectives: %w", err)
	}

	insertObj := d.rebind(`
		INSERT INTO character_quest_objectives (character_id, quest_id, objective_id, progress)
		VALUES (?, ?, ?, ?)
	`)
	for objID, progress := range record.Objectives {
		if _, err := tx.ExecContext(ctx, insertObj,
			characterID.String(),
			string(record.QuestID),
			string(objID),
			progress,
		); err != nil {
			return fmt.Errorf("insert quest objective %q: %w", objID, err)
		}
	}
	return nil
}

func (s *CharacterQuestStore) SaveCharacterQuest(ctx context.Context, characterID character.CharacterID, record character.QuestRecord) error {
	if characterID.IsNil() {
		return character.ErrInvalidCharacterId
	}
	if strings.TrimSpace(string(record.QuestID)) == "" || !quest.IsValidStatus(record.Status) {
		return quest.ErrInvalidQuest
	}
	if record.Status == quest.StatusCompleted && record.CompletedAt == nil {
		return quest.ErrInvalidQuest
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save quest tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var exists int
	err = tx.QueryRowContext(ctx, s.d.rebind(`SELECT 1 FROM characters WHERE id = ?`), characterID.String()).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return character.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("check character existence: %w", err)
	}

	upsertQuery := s.d.rebind(`
		INSERT INTO character_quests (
			character_id, quest_id, status, reward_granted, accepted_at, updated_at, completed_at, abandoned_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (character_id, quest_id) DO UPDATE SET
			status = excluded.status,
			reward_granted = excluded.reward_granted,
			accepted_at = excluded.accepted_at,
			updated_at = excluded.updated_at,
			completed_at = excluded.completed_at,
			abandoned_at = excluded.abandoned_at
	`)
	if _, err := tx.ExecContext(ctx, upsertQuery,
		characterID.String(),
		string(record.QuestID),
		string(record.Status),
		boolToInt(record.RewardGranted),
		formatQuestTime(record.AcceptedAt),
		formatQuestTime(record.UpdatedAt),
		formatOptionalQuestTime(record.CompletedAt),
		formatOptionalQuestTime(record.AbandonedAt),
	); err != nil {
		return fmt.Errorf("upsert character quest: %w", err)
	}

	if err := replaceQuestObjectivesTx(ctx, tx, s.d, characterID, record); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit save quest tx: %w", err)
	}
	return nil
}

func (s *CharacterQuestStore) CompleteQuestTurnIn(ctx context.Context, characterID character.CharacterID, record character.QuestRecord, itemRecords []character.ItemRecord) error {
	if characterID.IsNil() {
		return character.ErrInvalidCharacterId
	}
	if strings.TrimSpace(string(record.QuestID)) == "" {
		return quest.ErrInvalidQuest
	}
	if record.Status != quest.StatusCompleted || !record.RewardGranted || record.CompletedAt == nil {
		return quest.ErrInvalidQuest
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin quest turn-in tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var exists int
	err = tx.QueryRowContext(ctx, s.d.rebind(`SELECT 1 FROM characters WHERE id = ?`), characterID.String()).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return character.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("check character existence: %w", err)
	}

	var (
		currentStatus string
		rewardGranted int
	)
	err = tx.QueryRowContext(ctx, s.d.rebind(`
		SELECT status, reward_granted
		FROM character_quests
		WHERE character_id = ? AND quest_id = ?
	`), characterID.String(), string(record.QuestID)).Scan(&currentStatus, &rewardGranted)
	if errors.Is(err, sql.ErrNoRows) {
		return quest.ErrQuestNotActive
	}
	if err != nil {
		return fmt.Errorf("query quest state: %w", err)
	}
	if quest.Status(currentStatus) == quest.StatusCompleted {
		return quest.ErrQuestAlreadyCompleted
	}
	if rewardGranted != 0 {
		return quest.ErrRewardAlreadyGranted
	}
	if quest.Status(currentStatus) != quest.StatusActive {
		return quest.ErrQuestNotActive
	}

	if err := saveCharacterItemsTx(ctx, tx, s.d, characterID, itemRecords); err != nil {
		return err
	}

	updateQuery := s.d.rebind(`
		UPDATE character_quests
		SET status = ?, reward_granted = 1, updated_at = ?, completed_at = ?, abandoned_at = NULL
		WHERE character_id = ? AND quest_id = ? AND status = 'active' AND reward_granted = 0
	`)
	res, err := tx.ExecContext(ctx, updateQuery,
		string(quest.StatusCompleted),
		formatQuestTime(record.UpdatedAt),
		formatOptionalQuestTime(record.CompletedAt),
		characterID.String(),
		string(record.QuestID),
	)
	if err != nil {
		return fmt.Errorf("update quest completion: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated quest rows: %w", err)
	}
	if affected != 1 {
		return quest.ErrQuestAlreadyCompleted
	}

	if err := replaceQuestObjectivesTx(ctx, tx, s.d, characterID, record); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit quest turn-in tx: %w", err)
	}
	return nil
}
