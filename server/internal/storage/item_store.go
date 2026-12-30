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

func (s *CharacterItemStore) LoadCharacterItems(ctx context.Context, characterID character.CharacterID) ([]character.ItemRecord, error) {
	if characterID.IsNil() {
		return nil, character.ErrInvalidCharacterId
	}

	var exists int
	existsQuery := s.d.rebind(`SELECT 1 FROM characters WHERE id = ?`)
	err := s.db.QueryRowContext(ctx, existsQuery, characterID.String()).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, character.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check character existence: %w", err)
	}

	itemsQuery := s.d.rebind(`
		SELECT container, slot, definition_id, instance_id, quantity
		FROM character_items
		WHERE character_id = ?
		ORDER BY container, slot
	`)
	rows, err := s.db.QueryContext(ctx, itemsQuery, characterID.String())
	if err != nil {
		return nil, fmt.Errorf("load character items: %w", err)
	}
	defer func() { _ = rows.Close() }()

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
			return nil, fmt.Errorf("scan character item: %w", err)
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
		return nil, fmt.Errorf("iterate character items: %w", err)
	}
	return records, nil
}

func saveCharacterItemsTx(ctx context.Context, tx *sql.Tx, d dialect, characterID character.CharacterID, records []character.ItemRecord) error {
	if _, err := tx.ExecContext(ctx, d.rebind(`DELETE FROM character_items WHERE character_id = ?`), characterID.String()); err != nil {
		return fmt.Errorf("clear character items: %w", err)
	}

	insertQuery := d.rebind(`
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
			if d.isUniqueViolation(err) {
				return character.ErrDuplicateItemInstance
			}
			return fmt.Errorf("insert character item: %w", err)
		}
	}
	return nil
}

func (s *CharacterItemStore) SaveCharacterState(ctx context.Context, characterID character.CharacterID, records []character.ItemRecord) error {
	if characterID.IsNil() {
		return character.ErrInvalidCharacterId
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin character state tx: %w", err)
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

	if err := saveCharacterItemsTx(ctx, tx, s.d, characterID, records); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit character state tx: %w", err)
	}
	return nil
}
