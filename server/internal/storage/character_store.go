package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/progression"
)

var ErrMissingCharacterDisciplines = errors.New("storage: missing character disciplines")

type CharacterStore struct {
	db                *sql.DB
	d                 dialect
	appearanceCatalog *character.AppearanceCatalog
}

func (s *CharacterStore) catalog() *character.AppearanceCatalog {
	if s.appearanceCatalog == nil {
		return character.DefaultAppearanceCatalog()
	}
	return s.appearanceCatalog
}

var _ character.CharacterRepository = (*CharacterStore)(nil)

func scanDisciplines(charID string, discCharID sql.NullString, cols [9]sql.NullInt64) (progression.Disciplines, error) {
	if !discCharID.Valid {
		return progression.Disciplines{}, fmt.Errorf("%w: character %s", ErrMissingCharacterDisciplines, charID)
	}
	for _, col := range cols {
		if !col.Valid {
			return progression.Disciplines{}, fmt.Errorf("%w: character %s", ErrMissingCharacterDisciplines, charID)
		}
		if col.Int64 < 0 || col.Int64 > int64(progression.MaxProficiency) {
			return progression.Disciplines{}, fmt.Errorf("%w: character %s", character.ErrInvalidDisciplines, charID)
		}
	}
	return progression.Disciplines{
		HeavyArms:    uint16(cols[0].Int64),
		Blades:       uint16(cols[1].Int64),
		Stealth:      uint16(cols[2].Int64),
		Marksmanship: uint16(cols[3].Int64),
		Wildcraft:    uint16(cols[4].Int64),
		Artifice:     uint16(cols[5].Int64),
		Arcana:       uint16(cols[6].Int64),
		Restoration:  uint16(cols[7].Int64),
		Unarmed:      uint16(cols[8].Int64),
	}, nil
}

func (s *CharacterStore) Create(ctx context.Context, ch character.Character) error {
	if !ch.Disciplines.IsValid() {
		return character.ErrInvalidDisciplines
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create character tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	cat := s.catalog()
	if ch.Appearance == (character.CharacterAppearance{}) {
		ch.Appearance = cat.Default
	} else if !cat.IsValid(ch.Appearance) {
		return character.ErrInvalidAppearance
	}
	appearanceJSON, err := json.Marshal(cat.Normalize(ch.Appearance))
	if err != nil {
		return fmt.Errorf("marshal character appearance: %w", err)
	}

	var count int
	countQuery := s.d.rebind(`SELECT COUNT(*) FROM characters WHERE account_id = ?`)
	if err := tx.QueryRowContext(ctx, countQuery, ch.OwnerID.String()).Scan(&count); err != nil {
		return fmt.Errorf("count account characters: %w", err)
	}
	if count >= character.MaxCharactersPerAccount {
		return character.ErrTooManyCharacters
	}

	charQuery := s.d.rebind(`INSERT INTO characters (id, account_id, name, name_normalized, vigor, might, quickness, acuity, resolve, wait_period, last_respecialized_at, created_at, appearance) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	_, err = tx.ExecContext(ctx, charQuery,
		ch.ID.String(),
		ch.OwnerID.String(),
		strings.TrimSpace(ch.Name),
		normalizeName(ch.Name),
		ch.Attributes.Vigor,
		ch.Attributes.Might,
		ch.Attributes.Quickness,
		ch.Attributes.Acuity,
		ch.Attributes.Resolve,
		ch.WaitPeriod,
		ch.LastRespecializedAt.UTC().UnixNano(),
		ch.CreatedAt.UTC().UnixNano(),
		string(appearanceJSON),
	)
	if err != nil {
		if s.d.isUniqueViolation(err) {
			return character.ErrNameTaken
		}
		return fmt.Errorf("insert character: %w", err)
	}

	discQuery := s.d.rebind(`
		INSERT INTO character_disciplines (
			character_id,
			heavy_arms, blades, stealth,
			marksmanship, wildcraft, artifice,
			arcana, restoration, unarmed
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if _, err := tx.ExecContext(ctx, discQuery,
		ch.ID.String(),
		ch.Disciplines.HeavyArms,
		ch.Disciplines.Blades,
		ch.Disciplines.Stealth,
		ch.Disciplines.Marksmanship,
		ch.Disciplines.Wildcraft,
		ch.Disciplines.Artifice,
		ch.Disciplines.Arcana,
		ch.Disciplines.Restoration,
		ch.Disciplines.Unarmed,
	); err != nil {
		return fmt.Errorf("insert character disciplines: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create character tx: %w", err)
	}
	return nil
}

func (s *CharacterStore) GetByIDAndAccount(ctx context.Context, id character.CharacterID, accountID character.AccountID) (character.Character, bool, error) {
	query := s.d.rebind(`
		SELECT
			c.name, c.vigor, c.might, c.quickness, c.acuity, c.resolve,
			c.wait_period, c.last_respecialized_at, c.created_at, c.appearance,
			d.character_id,
			d.heavy_arms, d.blades, d.stealth,
			d.marksmanship, d.wildcraft, d.artifice,
			d.arcana, d.restoration, d.unarmed
		FROM characters c
		LEFT JOIN character_disciplines d ON d.character_id = c.id
		WHERE c.id = ? AND c.account_id = ?
	`)
	var (
		name                  string
		vigor                 int32
		might                 int32
		quickness             int32
		acuity                int32
		resolve               int32
		waitPeriod            uint8
		lastRespecializedAtNs int64
		createdAtNs           int64
		appearanceRaw         string
		discCharID            sql.NullString
		discCols              [9]sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, query, id.String(), accountID.String()).Scan(
		&name, &vigor, &might, &quickness, &acuity, &resolve,
		&waitPeriod, &lastRespecializedAtNs, &createdAtNs, &appearanceRaw,
		&discCharID,
		&discCols[0], &discCols[1], &discCols[2],
		&discCols[3], &discCols[4], &discCols[5],
		&discCols[6], &discCols[7], &discCols[8],
	)
	if errors.Is(err, sql.ErrNoRows) {
		return character.Character{}, false, nil
	}
	if err != nil {
		return character.Character{}, false,
			fmt.Errorf("get character: %w", err)
	}

	disc, err := scanDisciplines(id.String(), discCharID, discCols)
	if err != nil {
		return character.Character{}, false, err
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
		Appearance:          s.decodeAppearance(appearanceRaw),
		Disciplines:         disc,
		WaitPeriod:          waitPeriod,
		LastRespecializedAt: time.Unix(0, lastRespecializedAtNs).UTC(),
		CreatedAt:           time.Unix(0, createdAtNs).UTC(),
	}, true, nil
}

func (s *CharacterStore) ListByAccount(ctx context.Context, accountID character.AccountID) ([]character.Character, error) {
	query := s.d.rebind(`
		SELECT
			c.id, c.name, c.vigor, c.might, c.quickness, c.acuity, c.resolve,
			c.wait_period, c.last_respecialized_at, c.created_at, c.appearance,
			d.character_id,
			d.heavy_arms, d.blades, d.stealth,
			d.marksmanship, d.wildcraft, d.artifice,
			d.arcana, d.restoration, d.unarmed
		FROM characters c
		LEFT JOIN character_disciplines d ON d.character_id = c.id
		WHERE c.account_id = ?
	`)
	rows, err := s.db.QueryContext(ctx, query, accountID.String())
	if err != nil {
		return nil, fmt.Errorf("list characters: %w", err)
	}
	var characters []character.Character

	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id                    string
			name                  string
			vigor                 int32
			might                 int32
			quickness             int32
			acuity                int32
			resolve               int32
			waitPeriod            uint8
			lastRespecializedAtNs int64
			createdAtNs           int64
			appearanceRaw         string
			discCharID            sql.NullString
			discCols              [9]sql.NullInt64
		)

		if err := rows.Scan(
			&id, &name, &vigor, &might, &quickness, &acuity, &resolve,
			&waitPeriod, &lastRespecializedAtNs, &createdAtNs, &appearanceRaw,
			&discCharID,
			&discCols[0], &discCols[1], &discCols[2],
			&discCols[3], &discCols[4], &discCols[5],
			&discCols[6], &discCols[7], &discCols[8],
		); err != nil {
			return nil, fmt.Errorf("scan character: %w", err)
		}

		parsedID, err := character.ParseCharacterID(id)
		if err != nil {
			return nil, fmt.Errorf("parse character ID %q: %w", id, err)
		}

		disc, err := scanDisciplines(id, discCharID, discCols)
		if err != nil {
			return nil, err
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
			Appearance:          s.decodeAppearance(appearanceRaw),
			Disciplines:         disc,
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

func (s *CharacterStore) UpdateDisciplines(ctx context.Context, id character.CharacterID, disciplines progression.Disciplines) error {
	if id.IsNil() {
		return character.ErrInvalidCharacterId
	}
	if !disciplines.IsValid() {
		return character.ErrInvalidDisciplines
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update disciplines tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	query := s.d.rebind(`
		UPDATE character_disciplines
		SET
			heavy_arms = ?, blades = ?, stealth = ?,
			marksmanship = ?, wildcraft = ?, artifice = ?,
			arcana = ?, restoration = ?, unarmed = ?
		WHERE character_id = ?
	`)
	res, err := tx.ExecContext(ctx, query,
		disciplines.HeavyArms,
		disciplines.Blades,
		disciplines.Stealth,
		disciplines.Marksmanship,
		disciplines.Wildcraft,
		disciplines.Artifice,
		disciplines.Arcana,
		disciplines.Restoration,
		disciplines.Unarmed,
		id.String(),
	)
	if err != nil {
		return fmt.Errorf("update character disciplines: %w", err)
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update character disciplines rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return character.ErrNotFound
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit update disciplines tx: %w", err)
	}
	return nil
}

func (s *CharacterStore) DeleteByIDAndAccount(ctx context.Context, id character.CharacterID, accountID character.AccountID) error {
	query := s.d.rebind(`
		DELETE FROM characters
		WHERE id = ? AND account_id = ?
	`)

	res, err := s.db.ExecContext(ctx, query,
		id.String(),
		accountID.String(),
	)
	if err != nil {
		return fmt.Errorf("delete character: %w", err)
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete character rows affected: %w", err)
	}
	if rowsAffected == 0 {
		return character.ErrNotFound
	}

	return nil
}

func (s *CharacterStore) decodeAppearance(raw string) character.CharacterAppearance {
	cat := s.catalog()
	if strings.TrimSpace(raw) == "" {
		return cat.Default
	}
	var app character.CharacterAppearance
	if err := json.Unmarshal([]byte(raw), &app); err != nil {
		return cat.Default
	}
	return cat.Normalize(app)
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
