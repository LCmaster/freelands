package character

import (
	"context"
)

type CharacterRepository interface {
	Create(ctx context.Context, character Character) error
	GetByIDAndAccount(ctx context.Context, id CharacterID, accountID AccountID) (Character, bool, error)
	ListByAccount(ctx context.Context, accountID AccountID) ([]Character, error)
	DeleteByIDAndAccount(ctx context.Context, id CharacterID, accountID AccountID) error
}
