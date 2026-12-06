package auth

import (
	"context"
	"strings"
	"sync"
)

type MemoryAccountStore struct {
	mu         sync.RWMutex
	byUsername map[string]Account
}

func NewMemoryAccountStore() *MemoryAccountStore {
	return &MemoryAccountStore{
		byUsername: make(map[string]Account),
	}
}

func (s *MemoryAccountStore) Create(_ context.Context, account Account) error {
	key := normalizeUsername(account.Username)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.byUsername[key]; exists {
		return ErrUsernameTaken
	}
	s.byUsername[key] = account
	return nil
}

func (s *MemoryAccountStore) FindByUsername(_ context.Context, username string) (Account, bool, error) {
	key := normalizeUsername(username)

	s.mu.RLock()
	account, ok := s.byUsername[key]
	s.mu.RUnlock()

	return account, ok, nil
}

type MemoryTokenStore struct {
	mu       sync.RWMutex
	sessions map[string]Session
}

func NewMemoryTokenStore() *MemoryTokenStore {
	return &MemoryTokenStore{
		sessions: make(map[string]Session),
	}
}

func (s *MemoryTokenStore) Save(_ context.Context, session Session) error {
	s.mu.Lock()
	s.sessions[session.Token] = session
	s.mu.Unlock()
	return nil
}

func (s *MemoryTokenStore) Find(_ context.Context, token string) (Session, bool, error) {
	s.mu.RLock()
	session, ok := s.sessions[token]
	s.mu.RUnlock()
	return session, ok, nil
}

func (s *MemoryTokenStore) Delete(_ context.Context, token string) error {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
	return nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}
