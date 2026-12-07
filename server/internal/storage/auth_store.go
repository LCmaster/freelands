package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/google/uuid"
)

var (
	_ auth.AccountStore = (*AccountStore)(nil)
	_ auth.TokenStore   = (*TokenStore)(nil)
)

type AccountStore struct {
	db *sql.DB
	d  dialect
}

func (s *AccountStore) Create(ctx context.Context, account auth.Account) error {
	query := s.d.rebind(`INSERT INTO accounts (id, username, username_normalized, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`)
	_, err := s.db.ExecContext(ctx, query,
		account.ID.String(),
		account.Username,
		normalizeUsername(account.Username),
		account.PasswordHash,
		account.CreatedAt.UTC().UnixNano(),
	)
	if err != nil {
		if s.d.isUniqueViolation(err) {
			return auth.ErrUsernameTaken
		}
		return fmt.Errorf("insert account: %w", err)
	}
	return nil
}

func (s *AccountStore) FindByUsername(ctx context.Context, username string) (auth.Account, bool, error) {
	query := s.d.rebind(`SELECT id, username, password_hash, created_at FROM accounts WHERE username_normalized = ?`)
	var (
		idStr       string
		storedUser  string
		passHash    string
		createdAtNs int64
	)
	err := s.db.QueryRowContext(ctx, query, normalizeUsername(username)).Scan(&idStr, &storedUser, &passHash, &createdAtNs)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Account{}, false, nil
	}
	if err != nil {
		return auth.Account{}, false, fmt.Errorf("query account by username: %w", err)
	}

	parsedID, err := uuid.Parse(idStr)
	if err != nil {
		return auth.Account{}, false, fmt.Errorf("parse account ID %q: %w", idStr, err)
	}

	return auth.Account{
		ID:           auth.AccountID(parsedID),
		Username:     storedUser,
		PasswordHash: passHash,
		CreatedAt:    time.Unix(0, createdAtNs).UTC(),
	}, true, nil
}

type TokenStore struct {
	db  *sql.DB
	d   dialect
	now func() time.Time
}

func (s *TokenStore) Save(ctx context.Context, session auth.Session) error {
	query := s.d.rebind(`
		INSERT INTO auth_sessions (token_hash, account_id, expires_at, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (token_hash) DO UPDATE SET
			account_id = excluded.account_id,
			expires_at = excluded.expires_at,
			created_at = excluded.created_at
	`)
	_, err := s.db.ExecContext(ctx, query,
		hashToken(session.Token),
		session.Identity.AccountID.String(),
		session.ExpiresAt.UTC().UnixNano(),
		s.now().UTC().UnixNano(),
	)
	if err != nil {
		return fmt.Errorf("save auth session: %w", err)
	}
	return nil
}

func (s *TokenStore) Find(ctx context.Context, token string) (auth.Session, bool, error) {
	query := s.d.rebind(`
		SELECT s.account_id, a.username, s.expires_at
		FROM auth_sessions s
		JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = ?
	`)
	var (
		accountIDStr string
		username     string
		expiresAtNs  int64
	)
	err := s.db.QueryRowContext(ctx, query, hashToken(token)).Scan(&accountIDStr, &username, &expiresAtNs)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Session{}, false, nil
	}
	if err != nil {
		return auth.Session{}, false, fmt.Errorf("query auth session: %w", err)
	}

	parsedID, err := uuid.Parse(accountIDStr)
	if err != nil {
		return auth.Session{}, false, fmt.Errorf("parse session account ID %q: %w", accountIDStr, err)
	}

	return auth.Session{
		Token: token,
		Identity: auth.Identity{
			AccountID: auth.AccountID(parsedID),
			Username:  username,
		},
		ExpiresAt: time.Unix(0, expiresAtNs).UTC(),
	}, true, nil
}

func (s *TokenStore) Delete(ctx context.Context, token string) error {
	query := s.d.rebind(`DELETE FROM auth_sessions WHERE token_hash = ?`)
	if _, err := s.db.ExecContext(ctx, query, hashToken(token)); err != nil {
		return fmt.Errorf("delete auth session: %w", err)
	}
	return nil
}

func (s *TokenStore) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	query := s.d.rebind(`DELETE FROM auth_sessions WHERE expires_at <= ?`)
	res, err := s.db.ExecContext(ctx, query, now.UTC().UnixNano())
	if err != nil {
		return 0, fmt.Errorf("delete expired auth sessions: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return affected, nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
