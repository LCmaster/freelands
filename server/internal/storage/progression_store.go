package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/progression"
)

type CharacterProgressionStore struct {
	db *sql.DB
	d  dialect
}

var _ character.ProgressionStore = (*CharacterProgressionStore)(nil)

func (s *CharacterProgressionStore) LoadCharacterProgression(ctx context.Context, characterID character.CharacterID) (character.ProgressionRecord, error) {
	if characterID.IsNil() {
		return character.ProgressionRecord{}, character.ErrInvalidCharacterId
	}

	var exists int
	err := s.db.QueryRowContext(ctx, s.d.rebind(`SELECT 1 FROM characters WHERE id = ?`), characterID.String()).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return character.ProgressionRecord{}, character.ErrNotFound
	}
	if err != nil {
		return character.ProgressionRecord{}, fmt.Errorf("check character existence: %w", err)
	}

	var rec character.ProgressionRecord

	nodeRows, err := s.db.QueryContext(ctx, s.d.rebind(`SELECT node_id FROM character_discovered_nodes WHERE character_id = ? ORDER BY node_id`), characterID.String())
	if err != nil {
		return character.ProgressionRecord{}, fmt.Errorf("load discovered nodes: %w", err)
	}
	defer nodeRows.Close()
	for nodeRows.Next() {
		var id string
		if err := nodeRows.Scan(&id); err != nil {
			return character.ProgressionRecord{}, fmt.Errorf("scan discovered node: %w", err)
		}
		rec.DiscoveredNodes = append(rec.DiscoveredNodes, progression.NodeID(id))
	}
	if err := nodeRows.Err(); err != nil {
		return character.ProgressionRecord{}, fmt.Errorf("iterate discovered nodes: %w", err)
	}

	techRows, err := s.db.QueryContext(ctx, s.d.rebind(`SELECT technique_id FROM character_discovered_techniques WHERE character_id = ? ORDER BY technique_id`), characterID.String())
	if err != nil {
		return character.ProgressionRecord{}, fmt.Errorf("load discovered techniques: %w", err)
	}
	defer techRows.Close()
	for techRows.Next() {
		var id string
		if err := techRows.Scan(&id); err != nil {
			return character.ProgressionRecord{}, fmt.Errorf("scan discovered technique: %w", err)
		}
		rec.DiscoveredTechniques = append(rec.DiscoveredTechniques, progression.TechniqueID(id))
	}
	if err := techRows.Err(); err != nil {
		return character.ProgressionRecord{}, fmt.Errorf("iterate discovered techniques: %w", err)
	}

	loadoutRows, err := s.db.QueryContext(ctx, s.d.rebind(`SELECT technique_id FROM character_loadout WHERE character_id = ? ORDER BY slot`), characterID.String())
	if err != nil {
		return character.ProgressionRecord{}, fmt.Errorf("load character loadout: %w", err)
	}
	defer loadoutRows.Close()
	for loadoutRows.Next() {
		var id string
		if err := loadoutRows.Scan(&id); err != nil {
			return character.ProgressionRecord{}, fmt.Errorf("scan loadout entry: %w", err)
		}
		rec.Loadout = append(rec.Loadout, progression.TechniqueID(id))
	}
	if err := loadoutRows.Err(); err != nil {
		return character.ProgressionRecord{}, fmt.Errorf("iterate character loadout: %w", err)
	}

	return rec, nil
}

func (s *CharacterProgressionStore) AddDiscoveredNode(ctx context.Context, characterID character.CharacterID, nodeID progression.NodeID) error {
	if characterID.IsNil() {
		return character.ErrInvalidCharacterId
	}
	query := s.d.rebind(`
		INSERT INTO character_discovered_nodes (character_id, node_id)
		VALUES (?, ?)
		ON CONFLICT (character_id, node_id) DO NOTHING
	`)
	if _, err := s.db.ExecContext(ctx, query, characterID.String(), string(nodeID)); err != nil {
		return fmt.Errorf("insert discovered node: %w", err)
	}
	return nil
}

func (s *CharacterProgressionStore) AddDiscoveredTechnique(ctx context.Context, characterID character.CharacterID, techniqueID progression.TechniqueID) error {
	if characterID.IsNil() {
		return character.ErrInvalidCharacterId
	}
	query := s.d.rebind(`
		INSERT INTO character_discovered_techniques (character_id, technique_id)
		VALUES (?, ?)
		ON CONFLICT (character_id, technique_id) DO NOTHING
	`)
	if _, err := s.db.ExecContext(ctx, query, characterID.String(), string(techniqueID)); err != nil {
		return fmt.Errorf("insert discovered technique: %w", err)
	}
	return nil
}

func (s *CharacterProgressionStore) SaveLoadout(ctx context.Context, characterID character.CharacterID, loadout []progression.TechniqueID) error {
	if characterID.IsNil() {
		return character.ErrInvalidCharacterId
	}
	if len(loadout) > progression.MaxEquippedTechniques {
		return progression.ErrTooManyTechniques
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save loadout tx: %w", err)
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

	if _, err := tx.ExecContext(ctx, s.d.rebind(`DELETE FROM character_loadout WHERE character_id = ?`), characterID.String()); err != nil {
		return fmt.Errorf("clear character loadout: %w", err)
	}

	insertQuery := s.d.rebind(`
		INSERT INTO character_loadout (character_id, slot, technique_id)
		VALUES (?, ?, ?)
	`)
	for i, techID := range loadout {
		if _, err := tx.ExecContext(ctx, insertQuery, characterID.String(), i, string(techID)); err != nil {
			if s.d.isUniqueViolation(err) {
				return progression.ErrDuplicateTechnique
			}
			return fmt.Errorf("insert loadout slot %d: %w", i, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit save loadout tx: %w", err)
	}
	return nil
}
