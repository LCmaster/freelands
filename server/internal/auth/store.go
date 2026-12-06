package auth

import "context"

type AccountStore interface {
	Create(ctx context.Context, account Account) error
	FindByUsername(ctx context.Context, username string) (Account, bool, error)
}

type TokenStore interface {
	Save(ctx context.Context, session Session) error
	Find(ctx context.Context, token string) (Session, bool, error)
	Delete(ctx context.Context, token string) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) bool
}
