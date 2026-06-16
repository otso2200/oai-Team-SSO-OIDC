package app

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openaitemsssooidc/internal/config"
	"openaitemsssooidc/internal/jwks"

	"golang.org/x/crypto/bcrypt"
)

type fakeTurnstileVerifier struct {
	err    error
	tokens []string
}

func (v *fakeTurnstileVerifier) Verify(_ context.Context, token string, _ string) error {
	v.tokens = append(v.tokens, token)
	return v.err
}

func TestLoginRejectsUnsupportedDomain(t *testing.T) {
	app := newTestApp(t, false)
	recorder := postLogin(app, map[string]string{
		"email_prefix": "user",
		"email_domain": "evil.example",
	})

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "not allowed") || strings.Contains(body, "code=") {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestPasscodeModes(t *testing.T) {
	withoutCode := newTestApp(t, false)
	if got := postLogin(withoutCode, map[string]string{"email_prefix": "user", "email_domain": "example.com"}); got.Code != http.StatusFound {
		t.Fatalf("expected no-passcode login to redirect, got %d", got.Code)
	}

	withCode := newTestApp(t, true)
	if got := postLogin(withCode, map[string]string{"email_prefix": "user", "email_domain": "example.com", "passcode": "wrong"}); got.Code != http.StatusBadRequest {
		t.Fatalf("expected wrong passcode to fail, got %d", got.Code)
	}
	if got := postLogin(withCode, map[string]string{"email_prefix": "user", "email_domain": "example.com", "passcode": "correct-pass"}); got.Code != http.StatusFound {
		t.Fatalf("expected correct passcode to redirect, got %d", got.Code)
	}
}

func TestLoginSkipsTurnstileWhenDisabled(t *testing.T) {
	app := newTestApp(t, false)
	verifier := &fakeTurnstileVerifier{err: context.Canceled}
	app.Config.TurnstileSecretKey = "secret-key"
	app.Turnstile = verifier

	got := postLogin(app, map[string]string{"email_prefix": "user", "email_domain": "example.com"})

	if got.Code != http.StatusFound {
		t.Fatalf("expected disabled turnstile login to redirect, got %d body=%s", got.Code, got.Body.String())
	}
	if len(verifier.tokens) != 0 {
		t.Fatalf("expected verifier to be skipped, got calls: %+v", verifier.tokens)
	}
}

func TestLoginRequiresTurnstileWhenConfigured(t *testing.T) {
	app := newTestApp(t, false)
	app.Config.EnableTurnstile = true
	app.Config.TurnstileSecretKey = "secret-key"
	app.Turnstile = &fakeTurnstileVerifier{}

	got := postLogin(app, map[string]string{"email_prefix": "user", "email_domain": "example.com"})

	if got.Code != http.StatusBadRequest {
		t.Fatalf("expected missing turnstile to fail, got %d", got.Code)
	}
	if body := got.Body.String(); !strings.Contains(body, "Turnstile verification is required") {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestLoginRejectsFailedTurnstile(t *testing.T) {
	app := newTestApp(t, false)
	app.Config.EnableTurnstile = true
	app.Config.TurnstileSecretKey = "secret-key"
	app.Turnstile = &fakeTurnstileVerifier{err: context.Canceled}

	got := postLogin(app, map[string]string{
		"email_prefix":          "user",
		"email_domain":          "example.com",
		"cf-turnstile-response": "bad-token",
	})

	if got.Code != http.StatusBadRequest {
		t.Fatalf("expected failed turnstile to fail, got %d", got.Code)
	}
	if body := got.Body.String(); !strings.Contains(body, "Turnstile verification failed") {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestLoginAcceptsSuccessfulTurnstile(t *testing.T) {
	app := newTestApp(t, false)
	app.Config.EnableTurnstile = true
	app.Config.TurnstileSecretKey = "secret-key"
	verifier := &fakeTurnstileVerifier{}
	app.Turnstile = verifier

	got := postLogin(app, map[string]string{
		"email_prefix":          "user",
		"email_domain":          "example.com",
		"cf-turnstile-response": "ok-token",
	})

	if got.Code != http.StatusFound {
		t.Fatalf("expected successful turnstile login to redirect, got %d body=%s", got.Code, got.Body.String())
	}
	if len(verifier.tokens) != 1 || verifier.tokens[0] != "ok-token" {
		t.Fatalf("unexpected verifier calls: %+v", verifier.tokens)
	}
}

func TestCodeRedeemReplayAndUserinfo(t *testing.T) {
	app := newTestApp(t, true)
	login := postLogin(app, map[string]string{"email_prefix": "user", "email_domain": "example.com", "passcode": "correct-pass"})
	code := login.Result().Header.Get("Location")
	parsed, err := url.Parse(code)
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	codeValue := parsed.Query().Get("code")
	if codeValue == "" || parsed.Query().Get("state") != "state-1" {
		t.Fatalf("missing code/state in redirect: %s", code)
	}

	invalidClient := postToken(app, codeValue, "wrong")
	if invalidClient.Code != http.StatusUnauthorized {
		t.Fatalf("expected invalid client rejection, got %d", invalidClient.Code)
	}

	tokenResponse := postToken(app, codeValue, "client-secret")
	if tokenResponse.Code != http.StatusOK {
		t.Fatalf("unexpected token status: %d body=%s", tokenResponse.Code, tokenResponse.Body.String())
	}
	var tokenBody map[string]any
	if err := json.NewDecoder(tokenResponse.Body).Decode(&tokenBody); err != nil {
		t.Fatalf("decode token body: %v", err)
	}
	if tokenBody["token_type"] != "Bearer" || tokenBody["id_token"] == "" {
		t.Fatalf("unexpected token body: %+v", tokenBody)
	}

	replay := postToken(app, codeValue, "client-secret")
	if replay.Code != http.StatusBadRequest || !strings.Contains(replay.Body.String(), "invalid_grant") {
		t.Fatalf("expected replay rejection, got %d %s", replay.Code, replay.Body.String())
	}

	userinfo := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/oauth2/userinfo", nil)
	request.Header.Set("Authorization", "Bearer "+tokenBody["access_token"].(string))
	app.handleUserinfo(userinfo, request)
	if userinfo.Code != http.StatusOK {
		t.Fatalf("unexpected userinfo status: %d body=%s", userinfo.Code, userinfo.Body.String())
	}
	if !strings.Contains(userinfo.Body.String(), "user@example.com") {
		t.Fatalf("userinfo does not contain email: %s", userinfo.Body.String())
	}
}

func newTestApp(t *testing.T, requireCode bool) *App {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-pass"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash passcode: %v", err)
	}
	store, err := jwks.Load(config.Config{OIDCSigningKeyPath: writeAppTestKey(t), OIDCKeyID: "kid-test"})
	if err != nil {
		t.Fatalf("jwks store: %v", err)
	}
	return New(config.Config{
		PublicIssuer:        "http://localhost:18080",
		OIDCClientID:        "openai-client",
		OIDCClientSecret:    "client-secret",
		AllowedRedirectURIs: []string{"http://localhost:3000/callback"},
		AllowedEmailDomains: []string{"example.com"},
		RequireLoginCode:    requireCode,
		LoginCode:           "bcrypt:" + string(hash),
		OIDCAuthCodeTTL:     time.Minute,
		OIDCAccessTokenTTL:  time.Hour,
		OIDCIDTokenTTL:      time.Hour,
	}, store)
}

func postLogin(app *App, overrides map[string]string) *httptest.ResponseRecorder {
	values := authorizeForm()
	for key, value := range overrides {
		values.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	app.handleLogin(recorder, request)
	return recorder
}

func postToken(app *App, code string, secret string) *httptest.ResponseRecorder {
	values := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {"http://localhost:3000/callback"},
		"client_id":     {"openai-client"},
		"client_secret": {secret},
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/oauth2/token", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	app.handleToken(recorder, request)
	return recorder
}

func authorizeForm() url.Values {
	return url.Values{
		"client_id":     {"openai-client"},
		"redirect_uri":  {"http://localhost:3000/callback"},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {"state-1"},
		"nonce":         {"nonce-1"},
	}
}

func writeAppTestKey(t *testing.T) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	path := filepath.Join(t.TempDir(), "oidc.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return path
}
