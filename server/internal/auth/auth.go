package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidUsername    = errors.New("auth: username must be between 3 and 32 characters")
	ErrInvalidPassword    = errors.New("auth: password must be between 8 characters and 72 bytes")
	ErrUsernameTaken      = errors.New("auth: username is already taken")
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrInvalidToken       = errors.New("auth: invalid token")
	ErrTokenExpired       = errors.New("auth: token expired")
)

type AccountID uuid.UUID

func NewAccountID() AccountID {
	return AccountID(uuid.New())
}

func (id AccountID) String() string {
	return uuid.UUID(id).String()
}

func (id AccountID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

type Account struct {
	ID           AccountID
	Username     string
	PasswordHash string
	CreatedAt    time.Time
}

type Identity struct {
	AccountID AccountID
	Username  string
}

type Session struct {
	Token     string
	Identity  Identity
	ExpiresAt time.Time
}
