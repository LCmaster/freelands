package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LCmaster/freelands/server/internal/logger"
)

const (
	defaultTokenTTL   = 24 * time.Hour
	minUsernameLength = 3
	maxUsernameLength = 32
	minPasswordLength = 8
	maxPasswordBytes  = 72
	tokenBytes        = 32
)

type Options struct {
	TokenTTL time.Duration
	Logger   *logger.Logger
	Now      func() time.Time
}

type Service struct {
	accounts AccountStore
	tokens   TokenStore
	hasher   PasswordHasher
	tokenTTL time.Duration
	logger   *logger.Logger
	now      func() time.Time
}

func New(opts Options, accounts AccountStore, tokens TokenStore, hasher PasswordHasher) *Service {
	ttl := opts.TokenTTL
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	log := opts.Logger
	if log == nil {
		log = logger.Nop()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	if hasher == nil {
		hasher = NewBcryptHasher(0)
	}

	return &Service{
		accounts: accounts,
		tokens:   tokens,
		hasher:   hasher,
		tokenTTL: ttl,
		logger:   log,
		now:      nowFn,
	}
}

func NewInMemory(opts Options) *Service {
	return New(opts, NewMemoryAccountStore(), NewMemoryTokenStore(), NewBcryptHasher(0))
}

func (s *Service) Register(ctx context.Context, username, password string) (Identity, error) {
	username = strings.TrimSpace(username)
	unameLen := utf8.RuneCountInString(username)
	if unameLen < minUsernameLength || unameLen > maxUsernameLength {
		return Identity{}, ErrInvalidUsername
	}
	passLen := utf8.RuneCountInString(password)
	if passLen < minPasswordLength || len(password) > maxPasswordBytes {
		return Identity{}, ErrInvalidPassword
	}

	hash, err := s.hasher.Hash(password)
	if err != nil {
		return Identity{}, fmt.Errorf("hash password: %w", err)
	}

	account := Account{
		ID:           NewAccountID(),
		Username:     username,
		PasswordHash: hash,
		CreatedAt:    s.now(),
	}
	if err := s.accounts.Create(ctx, account); err != nil {
		return Identity{}, err
	}

	s.logger.Info("Account registered",
		logger.String("account_id", account.ID.String()),
		logger.String("username", account.Username),
	)
	return Identity{
		AccountID: account.ID,
		Username:  account.Username,
	}, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (Session, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return Session{}, ErrInvalidCredentials
	}

	account, ok, err := s.accounts.FindByUsername(ctx, username)
	if err != nil {
		return Session{}, err
	}
	if !ok || !s.hasher.Verify(account.PasswordHash, password) {
		return Session{}, ErrInvalidCredentials
	}

	token, err := generateToken()
	if err != nil {
		return Session{}, err
	}

	session := Session{
		Token: token,
		Identity: Identity{
			AccountID: account.ID,
			Username:  account.Username,
		},
		ExpiresAt: s.now().Add(s.tokenTTL),
	}
	if err := s.tokens.Save(ctx, session); err != nil {
		return Session{}, err
	}

	s.logger.Info("Account logged in",
		logger.String("account_id", account.ID.String()),
		logger.String("username", account.Username),
	)
	return session, nil
}

func (s *Service) Logout(ctx context.Context, token string) (Identity, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Identity{}, ErrInvalidToken
	}

	session, ok, err := s.tokens.Find(ctx, token)
	if err != nil {
		return Identity{}, err
	}
	if !ok {
		return Identity{}, ErrInvalidToken
	}

	if err := s.tokens.Delete(ctx, token); err != nil {
		return Identity{}, err
	}

	s.logger.Info("Account logged out",
		logger.String("account_id", session.Identity.AccountID.String()),
		logger.String("username", session.Identity.Username),
	)
	return session.Identity, nil
}

func (s *Service) ValidateToken(ctx context.Context, token string) (Identity, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Identity{}, ErrInvalidToken
	}

	session, ok, err := s.tokens.Find(ctx, token)
	if err != nil {
		return Identity{}, err
	}
	if !ok {
		return Identity{}, ErrInvalidToken
	}

	if !s.now().Before(session.ExpiresAt) {
		_ = s.tokens.Delete(ctx, token)
		return Identity{}, ErrTokenExpired
	}
	return session.Identity, nil
}

func generateToken() (string, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
