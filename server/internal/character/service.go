package character

import (
	"context"

	"github.com/LCmaster/freelands/server/internal/progression"
)

type Service struct {
	repository        CharacterRepository
	appearanceCatalog *AppearanceCatalog
}

func New(repository CharacterRepository) *Service {
	return &Service{
		repository:        repository,
		appearanceCatalog: DefaultAppearanceCatalog(),
	}
}

func NewWithAppearanceCatalog(repository CharacterRepository, cat *AppearanceCatalog) *Service {
	if cat == nil {
		cat = DefaultAppearanceCatalog()
	}
	return &Service{
		repository:        repository,
		appearanceCatalog: cat,
	}
}

func (s *Service) AppearanceCatalog() *AppearanceCatalog {
	if s.appearanceCatalog == nil {
		return DefaultAppearanceCatalog()
	}
	return s.appearanceCatalog
}

func (s *Service) Create(ctx context.Context, accountID AccountID, name string, attr CharacterAttributes) (Character, error) {
	return s.CreateWithAppearance(ctx, accountID, name, attr, s.AppearanceCatalog().Default)
}

func (s *Service) CreateWithAppearance(ctx context.Context, accountID AccountID, name string, attr CharacterAttributes, appearance CharacterAppearance) (Character, error) {
	cat := s.AppearanceCatalog()
	if !cat.IsValid(appearance) {
		return Character{}, ErrInvalidAppearance
	}
	ch, err := NewCharacterWithCatalog(
		accountID,
		name,
		attr,
		appearance,
		cat,
	)
	if err != nil {
		return Character{}, err
	}
	if err := s.repository.Create(ctx, ch); err != nil {
		return Character{}, err
	}
	return ch, nil
}

func (s *Service) GetByIDAndAccount(ctx context.Context, id CharacterID, accountID AccountID) (Character, error) {
	character, ok, err := s.repository.GetByIDAndAccount(ctx, id, accountID)
	if err != nil {
		return Character{}, err
	}

	if !ok {
		return Character{}, ErrNotFound
	}

	return character, nil
}

func (s *Service) ListByAccount(ctx context.Context, accountID AccountID) ([]Character, error) {
	return s.repository.ListByAccount(ctx, accountID)
}

func (s *Service) UpdateDisciplines(ctx context.Context, id CharacterID, disciplines progression.Disciplines) error {
	if id.IsNil() {
		return ErrInvalidCharacterId
	}
	if !disciplines.IsValid() {
		return ErrInvalidDisciplines
	}
	return s.repository.UpdateDisciplines(ctx, id, disciplines)
}

func (s *Service) DeleteByIDAndAccount(ctx context.Context, id CharacterID, accountID AccountID) error {
	return s.repository.DeleteByIDAndAccount(ctx, id, accountID)
}
