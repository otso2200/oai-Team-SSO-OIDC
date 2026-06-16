package session

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExpired  = errors.New("expired")
	ErrUsed     = errors.New("already used")
)

type AuthorizationCode struct {
	Code        string
	ClientID    string
	RedirectURI string
	Email       string
	Nonce       string
	Scope       string
	ExpiresAt   time.Time
	Used        bool
}

type AuthorizationCodes struct {
	mu    sync.Mutex
	items map[string]AuthorizationCode
	now   func() time.Time
}

type AccessToken struct {
	Token     string
	Email     string
	Scope     string
	ExpiresAt time.Time
}

type AccessTokens struct {
	mu    sync.Mutex
	items map[string]AccessToken
	now   func() time.Time
}

func NewAuthorizationCodes(now func() time.Time) *AuthorizationCodes {
	return &AuthorizationCodes{items: map[string]AuthorizationCode{}, now: now}
}

func NewAccessTokens(now func() time.Time) *AccessTokens {
	return &AccessTokens{items: map[string]AccessToken{}, now: now}
}

func (s *AuthorizationCodes) Create(value AuthorizationCode, ttl time.Duration) (string, error) {
	code, err := randomToken()
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	value.Code = code
	value.ExpiresAt = s.now().Add(ttl)
	s.items[code] = value
	return code, nil
}

func (s *AuthorizationCodes) Redeem(code string) (AuthorizationCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	value, ok := s.items[code]
	if !ok {
		return AuthorizationCode{}, ErrNotFound
	}
	if value.Used {
		return AuthorizationCode{}, ErrUsed
	}
	if !value.ExpiresAt.After(s.now()) {
		delete(s.items, code)
		return AuthorizationCode{}, ErrExpired
	}

	value.Used = true
	s.items[code] = value
	return value, nil
}

func (s *AccessTokens) Create(value AccessToken, ttl time.Duration) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	value.Token = token
	value.ExpiresAt = s.now().Add(ttl)
	s.items[token] = value
	return token, nil
}

func (s *AccessTokens) Get(token string) (AccessToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	value, ok := s.items[token]
	if !ok {
		return AccessToken{}, ErrNotFound
	}
	if !value.ExpiresAt.After(s.now()) {
		delete(s.items, token)
		return AccessToken{}, ErrExpired
	}
	return value, nil
}

func randomToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}
