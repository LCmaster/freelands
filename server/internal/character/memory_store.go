package character

import (
	"context"
	"strings"
	"sync"
)

type MemoryCharacterStore struct {
	mu     sync.RWMutex
	byID   map[CharacterID]Character
	names  map[string]CharacterID
	nextAt []CharacterID
}

var _ CharacterRepository = (*MemoryCharacterStore)(nil)

func NewMemoryCharacterStore() *MemoryCharacterStore {
	return &MemoryCharacterStore{
		byID:  make(map[CharacterID]Character),
		names: make(map[string]CharacterID),
	}
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func (s *MemoryCharacterStore) Create(_ context.Context, ch Character) error {
	key := normalizeName(ch.Name)
	ch.Name = strings.TrimSpace(ch.Name)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, taken := s.names[key]; taken {
		return ErrNameTaken
	}
	if _, exists := s.byID[ch.ID]; exists {
		return ErrInvalidCharacterId
	}
	s.byID[ch.ID] = ch
	s.names[key] = ch.ID
	s.nextAt = append(s.nextAt, ch.ID)
	return nil
}

func (s *MemoryCharacterStore) GetByIDAndAccount(_ context.Context, id CharacterID, accountID AccountID) (Character, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ch, ok := s.byID[id]
	if !ok || ch.OwnerID != accountID {
		return Character{}, false, nil
	}
	return ch, true, nil
}

func (s *MemoryCharacterStore) ListByAccount(_ context.Context, accountID AccountID) ([]Character, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []Character
	for _, id := range s.nextAt {
		if ch := s.byID[id]; ch.OwnerID == accountID {
			out = append(out, ch)
		}
	}
	return out, nil
}

func (s *MemoryCharacterStore) DeleteByIDAndAccount(_ context.Context, id CharacterID, accountID AccountID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ch, ok := s.byID[id]
	if !ok || ch.OwnerID != accountID {
		return nil
	}
	delete(s.byID, id)
	delete(s.names, normalizeName(ch.Name))
	for i, existing := range s.nextAt {
		if existing == id {
			s.nextAt = append(s.nextAt[:i], s.nextAt[i+1:]...)
			break
		}
	}
	return nil
}
