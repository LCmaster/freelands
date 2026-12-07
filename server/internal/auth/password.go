package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const passwordSaltBytes = 16

// BcryptHasher hashes and verifies passwords using bcrypt.
type BcryptHasher struct {
	cost int
}

// NewBcryptHasher returns a BcryptHasher using cost, defaulting to bcrypt.DefaultCost if out of range.
func NewBcryptHasher(cost int) BcryptHasher {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = bcrypt.DefaultCost
	}
	return BcryptHasher{cost: cost}
}

func (h BcryptHasher) Hash(password string) (string, error) {
	cost := h.cost
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = bcrypt.DefaultCost
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("hash bcrypt password: %w", err)
	}
	return string(hash), nil
}

func (BcryptHasher) Verify(storedHash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(password)) == nil
}

// SaltedSHA256Hasher is a lightweight stdlib hasher kept for fast in-memory tests.
type SaltedSHA256Hasher struct{}

func (SaltedSHA256Hasher) Hash(password string) (string, error) {
	salt := make([]byte, passwordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	sum := hashWithSalt(salt, password)
	return hex.EncodeToString(salt) + "$" + hex.EncodeToString(sum[:]), nil
}

func (SaltedSHA256Hasher) Verify(storedHash, password string) bool {
	saltHex, sumHex, ok := strings.Cut(storedHash, "$")
	if !ok {
		return false
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil || len(salt) != passwordSaltBytes {
		return false
	}
	expected, err := hex.DecodeString(sumHex)
	if err != nil || len(expected) != sha256.Size {
		return false
	}
	actual := hashWithSalt(salt, password)
	return subtle.ConstantTimeCompare(actual[:], expected) == 1
}

func hashWithSalt(salt []byte, password string) [sha256.Size]byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	var out [sha256.Size]byte
	copy(out[:], h.Sum(nil))
	return out
}
