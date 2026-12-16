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

type MemoryItemStore struct {
	mu    sync.RWMutex
	items map[CharacterID][]ItemRecord
	gold  map[CharacterID]int64
}

var _ ItemStore = (*MemoryItemStore)(nil)

func NewMemoryItemStore() *MemoryItemStore {
	return &MemoryItemStore{
		items: make(map[CharacterID][]ItemRecord),
		gold:  make(map[CharacterID]int64),
	}
}

func (s *MemoryItemStore) LoadCharacterItems(_ context.Context, characterID CharacterID) ([]ItemRecord, int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	src := s.items[characterID]
	out := make([]ItemRecord, len(src))
	copy(out, src)
	return out, s.gold[characterID], nil
}

func (s *MemoryItemStore) SaveCharacterState(_ context.Context, characterID CharacterID, records []ItemRecord, gold int64) error {
	if gold < 0 {
		return ErrNegativeGold
	}

	seenInstances := make(map[string]struct{})
	type slotKey struct {
		container ItemContainer
		slot      string
	}
	seenSlots := make(map[slotKey]struct{}, len(records))
	for _, rec := range records {
		if rec.Container != ContainerInventory && rec.Container != ContainerEquipment {
			return ErrInvalidCharacterId
		}
		if rec.InstanceID == "" && rec.Quantity < 1 {
			return ErrInvalidAttributes
		}
		if rec.InstanceID != "" {
			if rec.Quantity != 1 {
				return ErrInvalidAttributes
			}
			if _, dup := seenInstances[rec.InstanceID]; dup {
				return ErrDuplicateItemInstance
			}
			seenInstances[rec.InstanceID] = struct{}{}
		}
		k := slotKey{container: rec.Container, slot: rec.Slot}
		if _, dup := seenSlots[k]; dup {
			return ErrDuplicateItemInstance
		}
		seenSlots[k] = struct{}{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for otherCharID, otherRecs := range s.items {
		if otherCharID == characterID {
			continue
		}
		for _, rec := range otherRecs {
			if rec.InstanceID != "" {
				if _, dup := seenInstances[rec.InstanceID]; dup {
					return ErrDuplicateItemInstance
				}
			}
		}
	}

	cp := make([]ItemRecord, len(records))
	copy(cp, records)
	s.items[characterID] = cp
	s.gold[characterID] = gold
	return nil
}

func (s *MemoryItemStore) DeleteCharacterItems(_ context.Context, characterID CharacterID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, characterID)
	delete(s.gold, characterID)
}
