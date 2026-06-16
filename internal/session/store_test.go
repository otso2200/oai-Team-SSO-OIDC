package session

import (
	"errors"
	"testing"
	"time"
)

func TestAuthorizationCodeIsSingleUse(t *testing.T) {
	now := time.Now()
	store := NewAuthorizationCodes(func() time.Time { return now })
	code, err := store.Create(AuthorizationCode{Email: "user@example.com"}, time.Minute)
	if err != nil {
		t.Fatalf("create code: %v", err)
	}

	if _, err := store.Redeem(code); err != nil {
		t.Fatalf("first redeem should succeed: %v", err)
	}
	if _, err := store.Redeem(code); !errors.Is(err, ErrUsed) {
		t.Fatalf("expected used error, got %v", err)
	}
}

func TestAuthorizationCodeExpires(t *testing.T) {
	now := time.Now()
	store := NewAuthorizationCodes(func() time.Time { return now })
	code, err := store.Create(AuthorizationCode{}, time.Second)
	if err != nil {
		t.Fatalf("create code: %v", err)
	}
	now = now.Add(2 * time.Second)

	if _, err := store.Redeem(code); !errors.Is(err, ErrExpired) {
		t.Fatalf("expected expired error, got %v", err)
	}
}

func TestAccessTokenExpires(t *testing.T) {
	now := time.Now()
	store := NewAccessTokens(func() time.Time { return now })
	token, err := store.Create(AccessToken{Email: "user@example.com"}, time.Second)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	now = now.Add(2 * time.Second)

	if _, err := store.Get(token); !errors.Is(err, ErrExpired) {
		t.Fatalf("expected expired token, got %v", err)
	}
}
