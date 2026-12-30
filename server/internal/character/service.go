package character

import (
	"context"

	"github.com/LCmaster/freelands/server/internal/progression"
)

type Service struct {
	repository CharacterRepository
}

func New(repository CharacterRepository) *Service {
	return &Service{
		repository: repository,
	}
}

func (s *Service) Create(ctx context.Context, accountID AccountID, name string, attr CharacterAttributes) (Character, error) {
	return s.CreateWithAppearance(ctx, accountID, name, attr, DefaultAppearance())
}

func (s *Service) CreateWithAppearance(ctx context.Context, accountID AccountID, name string, attr CharacterAttributes, appearance CharacterAppearance) (Character, error) {
	existing, err := s.repository.ListByAccount(ctx, accountID)
	if err != nil {
		return Character{}, err
	}
	if len(existing) >= MaxCharactersPerAccount {
		return Character{}, ErrTooManyCharacters
	}
	character, err := NewCharacterWithAppearance(
		accountID,
		name,
		attr,
		appearance,
	)
	if err != nil {
		return Character{}, err
	}
	err = s.repository.Create(ctx, character)
	if err != nil {
		return Character{}, err
	}
	return character, nil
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
