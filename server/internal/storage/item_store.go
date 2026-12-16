package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/LCmaster/freelands/server/internal/character"
)

type CharacterItemStore struct {
	db *sql.DB
	d  dialect
}

var _ character.ItemStore = (*CharacterItemStore)(nil)

func (s *CharacterItemStore) LoadCharacterItems(ctx context.Context, characterID character.CharacterID) ([]character.ItemRecord, int64, error) {
	if characterID.IsNil() {
		return nil, 0, character.ErrInvalidCharacterId
	}

	var gold int64
	goldQuery := s.d.rebind(`SELECT gold FROM characters WHERE id = ?`)
	err := s.db.QueryRowContext(ctx, goldQuery, characterID.String()).Scan(&gold)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, character.ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("load character gold: %w", err)
	}

	itemsQuery := s.d.rebind(`
		SELECT container, slot, definition_id, instance_id, quantity
		FROM character_items
		WHERE character_id = ?
		ORDER BY container, slot
	`)
	rows, err := s.db.QueryContext(ctx, itemsQuery, characterID.String())
	if err != nil {
		return nil, 0, fmt.Errorf("load character items: %w", err)
	}
	defer rows.Close()

	var records []character.ItemRecord
	for rows.Next() {
		var (
			container string
			slot      string
			defID     string
			instID    sql.NullString
			qty       int32
		)
		if err := rows.Scan(&container, &slot, &defID, &instID, &qty); err != nil {
			return nil, 0, fmt.Errorf("scan character item: %w", err)
		}
		rec := character.ItemRecord{
			Container:    character.ItemContainer(container),
			Slot:         slot,
			DefinitionID: defID,
			Quantity:     qty,
		}
		if instID.Valid {
			rec.InstanceID = instID.String
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate character items: %w", err)
	}
	return records, gold, nil
}

func (s *CharacterItemStore) SaveCharacterState(ctx context.Context, characterID character.CharacterID, records []character.ItemRecord, gold int64) error {
	if characterID.IsNil() {
		return character.ErrInvalidCharacterId
	}
	if gold < 0 {
		return character.ErrNegativeGold
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin character state tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	res, err := tx.ExecContext(ctx, s.d.rebind(`UPDATE characters SET gold = ? WHERE id = ?`), gold, characterID.String())
	if err != nil {
		return fmt.Errorf("update character gold: %w", err)
	}
	if rowsAffected, err := res.RowsAffected(); err == nil && rowsAffected == 0 {
		return character.ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM character_items WHERE character_id = ?`), characterID.String()); err != nil {
		return fmt.Errorf("clear character items: %w", err)
	}

	insertQuery := s.d.rebind(`
		INSERT INTO character_items (character_id, container, slot, definition_id, instance_id, quantity)
		VALUES (?, ?, ?, ?, ?, ?)
	`)
	for _, rec := range records {
		var instVal any
		if rec.InstanceID != "" {
			instVal = rec.InstanceID
		}
		if _, err := tx.ExecContext(ctx, insertQuery,
			characterID.String(),
			string(rec.Container),
			rec.Slot,
			rec.DefinitionID,
			instVal,
			rec.Quantity,
		); err != nil {
			if s.d.isUniqueViolation(err) {
				return character.ErrDuplicateItemInstance
			}
			return fmt.Errorf("insert character item: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit character state tx: %w", err)
	}
	return nil
}
