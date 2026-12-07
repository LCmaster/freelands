package auth

import (
	"context"
	"testing"

	"github.com/LCmaster/freelands/server/internal/logger"
	"golang.org/x/crypto/bcrypt"
)

func TestNewInMemoryAndNewNilHasherUseBcryptDefaultCost(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		svc  *Service
	}{
		{
			name: "NewInMemory",
			svc:  NewInMemory(Options{Logger: logger.Nop()}),
		},
		{
			name: "New with nil hasher",
			svc:  New(Options{Logger: logger.Nop()}, NewMemoryAccountStore(), NewMemoryTokenStore(), nil),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const password = "correct-horse-battery"
			if _, err := tc.svc.Register(ctx, "Aldric", password); err != nil {
				t.Fatalf("Register failed: %v", err)
			}
			acc, ok, err := tc.svc.accounts.FindByUsername(ctx, "Aldric")
			if err != nil || !ok {
				t.Fatalf("FindByUsername failed: ok=%v err=%v", ok, err)
			}

			cost, err := bcrypt.Cost([]byte(acc.PasswordHash))
			if err != nil {
				t.Fatalf("expected bcrypt hash, got %q (err=%v)", acc.PasswordHash, err)
			}
			if cost != bcrypt.DefaultCost {
				t.Fatalf("expected bcrypt cost %d, got %d", bcrypt.DefaultCost, cost)
			}
			if !NewBcryptHasher(0).Verify(acc.PasswordHash, password) {
				t.Fatal("expected stored hash to verify under BcryptHasher")
			}
		})
	}
}
