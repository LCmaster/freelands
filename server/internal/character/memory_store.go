package character

import (
	"context"
	"strings"
	"sync"

	"github.com/LCmaster/freelands/server/internal/progression"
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
	if !ch.Disciplines.IsValid() {
		return ErrInvalidDisciplines
	}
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

func (s *MemoryCharacterStore) UpdateDisciplines(_ context.Context, id CharacterID, disciplines progression.Disciplines) error {
	if id.IsNil() {
		return ErrInvalidCharacterId
	}
	if !disciplines.IsValid() {
		return ErrInvalidDisciplines
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	ch, ok := s.byID[id]
	if !ok {
		return ErrNotFound
	}
	ch.Disciplines = disciplines
	s.byID[id] = ch
	return nil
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
}

var _ ItemStore = (*MemoryItemStore)(nil)

func NewMemoryItemStore() *MemoryItemStore {
	return &MemoryItemStore{
		items: make(map[CharacterID][]ItemRecord),
	}
}

func (s *MemoryItemStore) LoadCharacterItems(_ context.Context, characterID CharacterID) ([]ItemRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	src := s.items[characterID]
	out := make([]ItemRecord, len(src))
	copy(out, src)
	return out, nil
}

func (s *MemoryItemStore) SaveCharacterState(_ context.Context, characterID CharacterID, records []ItemRecord) error {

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
	return nil
}

func (s *MemoryItemStore) DeleteCharacterItems(_ context.Context, characterID CharacterID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, characterID)
}

type MemoryProgressionStore struct {
	mu          sync.RWMutex
	nodes       map[CharacterID]map[progression.NodeID]bool
	techniques  map[CharacterID]map[progression.TechniqueID]bool
	loadouts    map[CharacterID][]progression.TechniqueID
}

var _ ProgressionStore = (*MemoryProgressionStore)(nil)

func NewMemoryProgressionStore() *MemoryProgressionStore {
	return &MemoryProgressionStore{
		nodes:      make(map[CharacterID]map[progression.NodeID]bool),
		techniques: make(map[CharacterID]map[progression.TechniqueID]bool),
		loadouts:   make(map[CharacterID][]progression.TechniqueID),
	}
}

func (s *MemoryProgressionStore) LoadCharacterProgression(_ context.Context, characterID CharacterID) (ProgressionRecord, error) {
	if characterID.IsNil() {
		return ProgressionRecord{}, ErrInvalidCharacterId
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	var rec ProgressionRecord
	for id := range s.nodes[characterID] {
		rec.DiscoveredNodes = append(rec.DiscoveredNodes, id)
	}
	for id := range s.techniques[characterID] {
		rec.DiscoveredTechniques = append(rec.DiscoveredTechniques, id)
	}
	if lo := s.loadouts[characterID]; len(lo) > 0 {
		rec.Loadout = append([]progression.TechniqueID(nil), lo...)
	}
	return rec, nil
}

func (s *MemoryProgressionStore) AddDiscoveredNode(_ context.Context, characterID CharacterID, nodeID progression.NodeID) error {
	if characterID.IsNil() {
		return ErrInvalidCharacterId
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nodes[characterID] == nil {
		s.nodes[characterID] = make(map[progression.NodeID]bool)
	}
	s.nodes[characterID][nodeID] = true
	return nil
}

func (s *MemoryProgressionStore) AddDiscoveredTechnique(_ context.Context, characterID CharacterID, techniqueID progression.TechniqueID) error {
	if characterID.IsNil() {
		return ErrInvalidCharacterId
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.techniques[characterID] == nil {
		s.techniques[characterID] = make(map[progression.TechniqueID]bool)
	}
	s.techniques[characterID][techniqueID] = true
	return nil
}

func (s *MemoryProgressionStore) SaveLoadout(_ context.Context, characterID CharacterID, loadout []progression.TechniqueID) error {
	if characterID.IsNil() {
		return ErrInvalidCharacterId
	}
	if len(loadout) > progression.MaxEquippedTechniques {
		return progression.ErrTooManyTechniques
	}
	seen := make(map[progression.TechniqueID]bool, len(loadout))
	for _, id := range loadout {
		if seen[id] {
			return progression.ErrDuplicateTechnique
		}
		seen[id] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadouts[characterID] = append([]progression.TechniqueID(nil), loadout...)
	return nil
}
