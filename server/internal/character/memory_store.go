package character

import (
	"context"
	"strings"
	"sync"

	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
)

type MemoryCharacterStore struct {
	mu                sync.RWMutex
	byID              map[CharacterID]Character
	names             map[string]CharacterID
	nextAt            []CharacterID
	appearanceCatalog *AppearanceCatalog
}

var _ CharacterRepository = (*MemoryCharacterStore)(nil)

func NewMemoryCharacterStore() *MemoryCharacterStore {
	return NewMemoryCharacterStoreWithCatalog(nil)
}

func NewMemoryCharacterStoreWithCatalog(cat *AppearanceCatalog) *MemoryCharacterStore {
	if cat == nil {
		cat = defaultAppearanceCatalog
	}
	return &MemoryCharacterStore{
		byID:              make(map[CharacterID]Character),
		names:             make(map[string]CharacterID),
		appearanceCatalog: cat,
	}
}

func (s *MemoryCharacterStore) catalog() *AppearanceCatalog {
	if s.appearanceCatalog == nil {
		return defaultAppearanceCatalog
	}
	return s.appearanceCatalog
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func (s *MemoryCharacterStore) Create(_ context.Context, ch Character) error {
	cat := s.catalog()
	if ch.Appearance == (CharacterAppearance{}) {
		ch.Appearance = cat.Default
	} else if !cat.IsValid(ch.Appearance) {
		return ErrInvalidAppearance
	}
	ch.Appearance = cat.Normalize(ch.Appearance)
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
	count := 0
	for _, existing := range s.byID {
		if existing.OwnerID == ch.OwnerID {
			count++
		}
	}
	if count >= MaxCharactersPerAccount {
		return ErrTooManyCharacters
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
		return ErrNotFound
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

func validateItemRecordsLocked(items map[CharacterID][]ItemRecord, characterID CharacterID, records []ItemRecord) error {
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
	for otherCharID, otherRecs := range items {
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
	return nil
}

func (s *MemoryItemStore) SaveCharacterState(_ context.Context, characterID CharacterID, records []ItemRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := validateItemRecordsLocked(s.items, characterID, records); err != nil {
		return err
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
	mu         sync.RWMutex
	techniques map[CharacterID]map[progression.TechniqueID]bool
	loadouts   map[CharacterID][]progression.TechniqueID
}

var _ ProgressionStore = (*MemoryProgressionStore)(nil)

func NewMemoryProgressionStore() *MemoryProgressionStore {
	return &MemoryProgressionStore{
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
	for id := range s.techniques[characterID] {
		rec.DiscoveredTechniques = append(rec.DiscoveredTechniques, id)
	}
	if lo := s.loadouts[characterID]; len(lo) > 0 {
		rec.Loadout = append([]progression.TechniqueID(nil), lo...)
	}
	return rec, nil
}

func (s *MemoryProgressionStore) AddDiscoveredTechnique(_ context.Context, characterID CharacterID, techniqueID progression.TechniqueID) error {
	if characterID.IsNil() {
		return ErrInvalidCharacterId
	}
	if techniqueID == "" {
		return progression.ErrTechniqueNotFound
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
		if id == "" {
			return progression.ErrTechniqueNotFound
		}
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

type MemoryQuestStore struct {
	mu        sync.RWMutex
	quests    map[CharacterID]map[quest.QuestID]QuestRecord
	itemStore *MemoryItemStore
}

var _ QuestStore = (*MemoryQuestStore)(nil)

func NewMemoryQuestStore(itemStore *MemoryItemStore) *MemoryQuestStore {
	return &MemoryQuestStore{
		quests:    make(map[CharacterID]map[quest.QuestID]QuestRecord),
		itemStore: itemStore,
	}
}

func (s *MemoryQuestStore) LoadCharacterQuests(_ context.Context, characterID CharacterID) ([]QuestRecord, error) {
	if characterID.IsNil() {
		return nil, ErrInvalidCharacterId
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	byQuest := s.quests[characterID]
	if len(byQuest) == 0 {
		return nil, nil
	}
	out := make([]QuestRecord, 0, len(byQuest))
	for _, rec := range byQuest {
		out = append(out, rec.Clone())
	}
	return out, nil
}

func (s *MemoryQuestStore) SaveCharacterQuest(_ context.Context, characterID CharacterID, record QuestRecord) error {
	if characterID.IsNil() {
		return ErrInvalidCharacterId
	}
	if strings.TrimSpace(string(record.QuestID)) == "" || !quest.IsValidStatus(record.Status) {
		return quest.ErrInvalidQuest
	}
	if record.Status == quest.StatusCompleted && record.CompletedAt == nil {
		return quest.ErrInvalidQuest
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.quests[characterID] == nil {
		s.quests[characterID] = make(map[quest.QuestID]QuestRecord)
	}
	s.quests[characterID][record.QuestID] = record.Clone()
	return nil
}

func (s *MemoryQuestStore) CompleteQuestTurnIn(_ context.Context, characterID CharacterID, record QuestRecord, itemRecords []ItemRecord) error {
	if characterID.IsNil() {
		return ErrInvalidCharacterId
	}
	if strings.TrimSpace(string(record.QuestID)) == "" {
		return quest.ErrInvalidQuest
	}
	if record.Status != quest.StatusCompleted || !record.RewardGranted || record.CompletedAt == nil {
		return quest.ErrInvalidQuest
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.itemStore != nil {
		s.itemStore.mu.Lock()
		defer s.itemStore.mu.Unlock()
	}

	existing, ok := s.quests[characterID][record.QuestID]
	if !ok {
		return quest.ErrQuestNotActive
	}
	if existing.Status == quest.StatusCompleted {
		return quest.ErrQuestAlreadyCompleted
	}
	if existing.RewardGranted {
		return quest.ErrRewardAlreadyGranted
	}
	if existing.Status != quest.StatusActive {
		return quest.ErrQuestNotActive
	}

	if s.itemStore != nil {
		if err := validateItemRecordsLocked(s.itemStore.items, characterID, itemRecords); err != nil {
			return err
		}
		cp := make([]ItemRecord, len(itemRecords))
		copy(cp, itemRecords)
		s.itemStore.items[characterID] = cp
	}

	if s.quests[characterID] == nil {
		s.quests[characterID] = make(map[quest.QuestID]QuestRecord)
	}
	s.quests[characterID][record.QuestID] = record.Clone()
	return nil
}
