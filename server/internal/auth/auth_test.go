package auth_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/auth"
	"github.com/LCmaster/freelands/server/internal/logger"
	"golang.org/x/crypto/bcrypt"
)

func TestRegisterValidationAndDuplicates(t *testing.T) {
	ctx := context.Background()
	svc := auth.NewInMemory(auth.Options{Logger: logger.Nop()})

	if _, err := svc.Register(ctx, "ab", "validpass123"); !errors.Is(err, auth.ErrInvalidUsername) {
		t.Fatalf("expected ErrInvalidUsername for short username, got %v", err)
	}
	if _, err := svc.Register(ctx, "aldric", "short"); !errors.Is(err, auth.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword for short password, got %v", err)
	}

	id, err := svc.Register(ctx, "  Aldric ", "secretpass1")
	if err != nil {
		t.Fatalf("unexpected Register error: %v", err)
	}
	if id.AccountID.IsNil() || id.Username != "Aldric" {
		t.Fatalf("unexpected registered identity: %+v", id)
	}

	if _, err := svc.Register(ctx, "aldric", "secretpass2"); !errors.Is(err, auth.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken for case-insensitive duplicate, got %v", err)
	}
}

func TestLoginValidateAndLogoutLifecycle(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	svc := auth.NewInMemory(auth.Options{
		TokenTTL: time.Hour,
		Logger:   logger.Nop(),
		Now:      func() time.Time { return now },
	})

	regID, err := svc.Register(ctx, "Aldric", "secretpass1")
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	if _, err := svc.Login(ctx, "Aldric", "wrongpass"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for wrong password, got %v", err)
	}
	if _, err := svc.Login(ctx, "Unknown", "secretpass1"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for unknown user, got %v", err)
	}

	sess, err := svc.Login(ctx, "aldric", "secretpass1")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if sess.Token == "" || sess.Identity != regID {
		t.Fatalf("unexpected login session: %+v", sess)
	}

	gotID, err := svc.ValidateToken(ctx, sess.Token)
	if err != nil || gotID != regID {
		t.Fatalf("ValidateToken failed: id=%+v err=%v", gotID, err)
	}

	if _, err := svc.ValidateToken(ctx, "nonexistent"); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}

	// Logout revokes token and returns identity; second logout fails.
	loggedOutID, err := svc.Logout(ctx, sess.Token)
	if err != nil || loggedOutID != regID {
		t.Fatalf("Logout failed: id=%+v err=%v", loggedOutID, err)
	}
	if _, err := svc.ValidateToken(ctx, sess.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken after logout, got %v", err)
	}
	if _, err := svc.Logout(ctx, sess.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken on double logout, got %v", err)
	}
}

func TestTokenExpirationAndLazyEviction(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	svc := auth.NewInMemory(auth.Options{
		TokenTTL: 30 * time.Minute,
		Logger:   logger.Nop(),
		Now:      func() time.Time { return now },
	})

	if _, err := svc.Register(ctx, "Lyra", "secretpass1"); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	sess, err := svc.Login(ctx, "Lyra", "secretpass1")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	now = now.Add(30 * time.Minute)
	if _, err := svc.ValidateToken(ctx, sess.Token); !errors.Is(err, auth.ErrTokenExpired) {
		t.Fatalf("expected ErrTokenExpired at expiry boundary, got %v", err)
	}

	// Evicted on expiration, so a subsequent lookup yields ErrInvalidToken.
	if _, err := svc.ValidateToken(ctx, sess.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken after lazy eviction, got %v", err)
	}
}

func TestConcurrentAuthOperations(t *testing.T) {
	ctx := context.Background()
	svc := auth.New(
		auth.Options{Logger: logger.Nop()},
		auth.NewMemoryAccountStore(),
		auth.NewMemoryTokenStore(),
		auth.NewBcryptHasher(bcrypt.MinCost),
	)

	const workers = 12
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			user := fmt.Sprintf("user-%02d", idx)
			pass := "password123"
			if _, err := svc.Register(ctx, user, pass); err != nil {
				t.Errorf("register %s failed: %v", user, err)
				return
			}
			sess, err := svc.Login(ctx, user, pass)
			if err != nil {
				t.Errorf("login %s failed: %v", user, err)
				return
			}
			if _, err := svc.ValidateToken(ctx, sess.Token); err != nil {
				t.Errorf("validate %s failed: %v", user, err)
				return
			}
			if _, err := svc.Logout(ctx, sess.Token); err != nil {
				t.Errorf("logout %s failed: %v", user, err)
			}
		}(i)
	}
	wg.Wait()
}

func TestBcryptHasherAndPasswordByteLimit(t *testing.T) {
	hasher := auth.NewBcryptHasher(bcrypt.MinCost)
	hash, err := hasher.Hash("correct-horse-battery")
	if err != nil {
		t.Fatalf("Hash failed: %v", err)
	}
	if !hasher.Verify(hash, "correct-horse-battery") {
		t.Fatal("expected Verify to succeed for matching password")
	}
	if hasher.Verify(hash, "wrong-password") {
		t.Fatal("expected Verify to reject wrong password")
	}

	// Zero-value BcryptHasher falls back to bcrypt.DefaultCost safely.
	defaultHasher := auth.BcryptHasher{}
	defaultHash, err := defaultHasher.Hash("secretpass1")
	if err != nil {
		t.Fatalf("zero-value Hash failed: %v", err)
	}
	if !defaultHasher.Verify(defaultHash, "secretpass1") {
		t.Fatal("expected zero-value BcryptHasher Verify to succeed")
	}

	ctx := context.Background()
	svc := auth.New(auth.Options{Logger: logger.Nop()}, auth.NewMemoryAccountStore(), auth.NewMemoryTokenStore(), hasher)

	maxASCII := strings.Repeat("a", 72)
	if _, err := svc.Register(ctx, "exact72", maxASCII); err != nil {
		t.Fatalf("expected 72-byte password to succeed, got %v", err)
	}
	if _, err := svc.Login(ctx, "exact72", maxASCII); err != nil {
		t.Fatalf("expected 72-byte login to succeed, got %v", err)
	}

	overASCII := strings.Repeat("a", 73)
	if _, err := svc.Register(ctx, "over73", overASCII); !errors.Is(err, auth.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword for 73-byte ASCII password, got %v", err)
	}

	// 25 3-byte UTF-8 runes = 25 characters (>= 8) but 75 bytes (> 72).
	overUTF8 := strings.Repeat("\u20ac", 25)
	if _, err := svc.Register(ctx, "overutf8", overUTF8); !errors.Is(err, auth.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword for 75-byte UTF-8 password, got %v", err)
	}
}

type stubPasswordHasher struct {
	hashCalls   int
	verifyCalls int
}

func (s *stubPasswordHasher) Hash(password string) (string, error) {
	s.hashCalls++
	return "stub$" + password, nil
}

func (s *stubPasswordHasher) Verify(storedHash, password string) bool {
	s.verifyCalls++
	return storedHash == "stub$"+password
}

func TestNewWithInjectedCustomPasswordHasher(t *testing.T) {
	ctx := context.Background()
	stub := &stubPasswordHasher{}
	svc := auth.New(
		auth.Options{Logger: logger.Nop()},
		auth.NewMemoryAccountStore(),
		auth.NewMemoryTokenStore(),
		stub,
	)

	if _, err := svc.Register(ctx, "Aldric", "secretpass1"); err != nil {
		t.Fatalf("Register with custom hasher failed: %v", err)
	}
	if _, err := svc.Login(ctx, "Aldric", "secretpass1"); err != nil {
		t.Fatalf("Login with custom hasher failed: %v", err)
	}
	if stub.hashCalls != 1 || stub.verifyCalls != 1 {
		t.Fatalf("expected injected hasher calls hash=1 verify=1, got hash=%d verify=%d", stub.hashCalls, stub.verifyCalls)
	}
}
