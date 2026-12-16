package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
)

type CharacterStore struct {
	db *sql.DB
	d  dialect
}

func (s *CharacterStore) Create(ctx context.Context, ch character.Character) error {
	query := s.d.rebind(`INSERT INTO characters (id, account_id, name, name_normalized, vigor, might, quickness, acuity, resolve, gold, wait_period, last_respecialized_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	_, err := s.db.ExecContext(ctx, query,
		ch.ID.String(),
		ch.OwnerID.String(),
		strings.TrimSpace(ch.Name),
		normalizeName(ch.Name),
		ch.Attributes.Vigor,
		ch.Attributes.Might,
		ch.Attributes.Quickness,
		ch.Attributes.Acuity,
		ch.Attributes.Resolve,
		ch.Gold,
		ch.WaitPeriod,
		ch.LastRespecializedAt.UTC().UnixNano(),
		ch.CreatedAt.UTC().UnixNano(),
	)
	if err != nil {
		if s.d.isUniqueViolation(err) {
			return character.ErrNameTaken
		}
		return fmt.Errorf("insert character: %w", err)
	}
	return nil
}

func (s *CharacterStore) GetByIDAndAccount(ctx context.Context, id character.CharacterID, accountID character.AccountID) (character.Character, bool, error) {
	query := s.d.rebind(`
	SELECT name, vigor, might, quickness, acuity, resolve, gold, wait_period, last_respecialized_at, created_at
	FROM characters
	WHERE id = ? AND account_id = ?
	`)
	var (
		name                  string
		vigor                 int32
		might                 int32
		quickness             int32
		acuity                int32
		resolve               int32
		gold                  int64
		waitPeriod            uint8
		lastRespecializedAtNs int64
		createdAtNs           int64
	)
	err := s.db.QueryRowContext(ctx, query, id.String(), accountID.String()).Scan(&name, &vigor, &might, &quickness, &acuity, &resolve, &gold, &waitPeriod, &lastRespecializedAtNs, &createdAtNs)
	if errors.Is(err, sql.ErrNoRows) {
		return character.Character{}, false, nil
	}
	if err != nil {
		return character.Character{}, false,
			fmt.Errorf("get character: %w", err)
	}

	return character.Character{
		ID:      id,
		OwnerID: accountID,
		Name:    name,
		Attributes: character.CharacterAttributes{
			Vigor:     vigor,
			Might:     might,
			Quickness: quickness,
			Acuity:    acuity,
			Resolve:   resolve,
		},
		Gold:                gold,
		WaitPeriod:          waitPeriod,
		LastRespecializedAt: time.Unix(0, lastRespecializedAtNs).UTC(),
		CreatedAt:           time.Unix(0, createdAtNs).UTC(),
	}, true, nil
}

func (s *CharacterStore) ListByAccount(ctx context.Context, accountID character.AccountID) ([]character.Character, error) {
	query := s.d.rebind(`SELECT id, name, vigor, might, quickness, acuity, resolve, gold, wait_period, last_respecialized_at, created_at FROM characters WHERE account_id=?`)
	rows, err := s.db.QueryContext(ctx, query, accountID.String())
	if err != nil {
		return nil, fmt.Errorf("list characters: %w", err)
	}
	var characters []character.Character

	defer rows.Close()
	for rows.Next() {
		var (
			id                    string
			name                  string
			vigor                 int32
			might                 int32
			quickness             int32
			acuity                int32
			resolve               int32
			gold                  int64
			waitPeriod            uint8
			lastRespecializedAtNs int64
			createdAtNs           int64
		)

		if err := rows.Scan(&id, &name, &vigor, &might, &quickness, &acuity, &resolve, &gold, &waitPeriod, &lastRespecializedAtNs, &createdAtNs); err != nil {
			return nil, fmt.Errorf("scan character: %w", err)
		}

		parsedID, err := character.ParseCharacterID(id)
		if err != nil {
			return nil, fmt.Errorf("parse character ID %q: %w", id, err)
		}

		characters = append(characters, character.Character{
			ID:      character.CharacterID(parsedID),
			OwnerID: accountID,
			Name:    name,
			Attributes: character.CharacterAttributes{
				Vigor:     vigor,
				Might:     might,
				Quickness: quickness,
				Acuity:    acuity,
				Resolve:   resolve,
			},
			Gold:                gold,
			WaitPeriod:          waitPeriod,
			LastRespecializedAt: time.Unix(0, lastRespecializedAtNs).UTC(),
			CreatedAt:           time.Unix(0, createdAtNs).UTC(),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate characters: %w", err)
	}

	return characters, nil
}

func (s *CharacterStore) DeleteByIDAndAccount(ctx context.Context, id character.CharacterID, accountID character.AccountID) error {
	query := s.d.rebind(`
		DELETE FROM characters
		WHERE id = ? AND account_id = ?
	`)

	_, err := s.db.ExecContext(ctx, query,
		id.String(),
		accountID.String(),
	)
	if err != nil {
		return fmt.Errorf("delete character: %w", err)
	}

	return nil
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
