package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"openaitemsssooidc/internal/config"
	"openaitemsssooidc/internal/jwks"
)

func TestTenantAppRejectsCrossTenantLoginAndTokenInputs(t *testing.T) {
	tenantA := newWorkerTenantApp(t, workerTenantConfig{
		issuer:   "https://sso-a.example.test",
		clientID: "client-a",
		secret:   "secret-a",
		redirect: "https://client.example.test/a/callback",
		domain:   "a.example.test",
		passcode: "a-pass",
		kid:      "kid-a",
	})
	tenantB := newWorkerTenantApp(t, workerTenantConfig{
		issuer:   "https://sso-b.example.test",
		clientID: "client-b",
		secret:   "secret-b",
		redirect: "https://client.example.test/b/callback",
		domain:   "b.example.test",
		passcode: "b-pass",
		kid:      "kid-b",
	})

	crossDomain := postWorkerTenantLogin(tenantA, "client-a", "https://client.example.test/a/callback", "user", "b.example.test", "a-pass")
	if crossDomain.Code != http.StatusBadRequest || !strings.Contains(crossDomain.Body.String(), "not allowed") {
		t.Fatalf("expected tenant A to reject tenant B domain, got %d %s", crossDomain.Code, crossDomain.Body.String())
	}

	crossPasscode := postWorkerTenantLogin(tenantA, "client-a", "https://client.example.test/a/callback", "user", "a.example.test", "b-pass")
	if crossPasscode.Code != http.StatusBadRequest || !strings.Contains(crossPasscode.Body.String(), "Passcode is invalid") {
		t.Fatalf("expected tenant A to reject tenant B passcode, got %d %s", crossPasscode.Code, crossPasscode.Body.String())
	}

	codeA := mustWorkerTenantCode(t, tenantA, "client-a", "https://client.example.test/a/callback", "a.example.test", "a-pass")
	wrongSecret := postWorkerTenantToken(tenantA, codeA, "client-a", "secret-b", "https://client.example.test/a/callback")
	if wrongSecret.Code != http.StatusUnauthorized || !strings.Contains(wrongSecret.Body.String(), "invalid_client") {
		t.Fatalf("expected tenant A to reject tenant B client secret, got %d %s", wrongSecret.Code, wrongSecret.Body.String())
	}

	crossRedeem := postWorkerTenantToken(tenantB, codeA, "client-b", "secret-b", "https://client.example.test/b/callback")
	if crossRedeem.Code != http.StatusBadRequest || !strings.Contains(crossRedeem.Body.String(), "invalid_grant") {
		t.Fatalf("expected tenant B to reject tenant A code, got %d %s", crossRedeem.Code, crossRedeem.Body.String())
	}

	tokenA := postWorkerTenantToken(tenantA, codeA, "client-a", "secret-a", "https://client.example.test/a/callback")
	if tokenA.Code != http.StatusOK {
		t.Fatalf("expected tenant A token exchange to succeed, got %d %s", tokenA.Code, tokenA.Body.String())
	}
	var body map[string]any
	if err := json.NewDecoder(tokenA.Body).Decode(&body); err != nil {
		t.Fatalf("decode tenant A token body: %v", err)
	}
	assertJWTHeaderKid(t, body["id_token"].(string), "kid-a")

	crossUserinfo := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/oauth2/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+body["access_token"].(string))
	tenantB.handleUserinfo(crossUserinfo, req)
	if crossUserinfo.Code != http.StatusUnauthorized || !strings.Contains(crossUserinfo.Body.String(), "invalid_token") {
		t.Fatalf("expected tenant B to reject tenant A access token, got %d %s", crossUserinfo.Code, crossUserinfo.Body.String())
	}
}

type workerTenantConfig struct {
	issuer   string
	clientID string
	secret   string
	redirect string
	domain   string
	passcode string
	kid      string
}

func newWorkerTenantApp(t *testing.T, tc workerTenantConfig) *App {
	t.Helper()
	cfg := workerTenantRuntimeConfig(t, tc)
	store, err := jwks.Load(cfg)
	if err != nil {
		t.Fatalf("jwks store: %v", err)
	}
	return New(cfg, store)
}

func workerTenantRuntimeConfig(t *testing.T, tc workerTenantConfig) config.Config {
	t.Helper()
	return config.Config{
		PublicIssuer:               tc.issuer,
		OIDCClientID:               tc.clientID,
		OIDCClientSecret:           tc.secret,
		AllowedRedirectURIs:        []string{tc.redirect},
		AllowedEmailDomains:        []string{tc.domain},
		RequireLoginCode:           true,
		LoginCode:                  "plain:" + tc.passcode,
		OIDCSigningKeyPath:         writeAppTestKey(t),
		OIDCKeyID:                  tc.kid,
		OIDCAutoGenerateSigningKey: true,
		OIDCAuthCodeTTL:            time.Minute,
		OIDCAccessTokenTTL:         time.Hour,
		OIDCIDTokenTTL:             time.Hour,
	}
}

func mustWorkerTenantCode(t *testing.T, app *App, clientID string, redirect string, domain string, passcode string) string {
	t.Helper()

	login := postWorkerTenantLogin(app, clientID, redirect, "user", domain, passcode)
	if login.Code != http.StatusFound {
		t.Fatalf("expected login redirect, got %d %s", login.Code, login.Body.String())
	}
	location := login.Result().Header.Get("Location")
	parsed, err := url.Parse(location)
	if err != nil {
		t.Fatalf("parse redirect location %q: %v", location, err)
	}
	code := parsed.Query().Get("code")
	if code == "" {
		t.Fatalf("missing authorization code in redirect: %s", location)
	}
	return code
}

func postWorkerTenantLogin(app *App, clientID string, redirect string, prefix string, domain string, passcode string) *httptest.ResponseRecorder {
	values := authorizeForm()
	values.Set("client_id", clientID)
	values.Set("redirect_uri", redirect)
	values.Set("email_prefix", prefix)
	values.Set("email_domain", domain)
	values.Set("passcode", passcode)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	app.handleLogin(recorder, request)
	return recorder
}

func postWorkerTenantToken(app *App, code string, clientID string, secret string, redirect string) *httptest.ResponseRecorder {
	values := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirect},
		"client_id":     {clientID},
		"client_secret": {secret},
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/oauth2/token", strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	app.handleToken(recorder, request)
	return recorder
}

func assertJWTHeaderKid(t *testing.T, token string, want string) {
	t.Helper()

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected JWT with three parts, got %q", token)
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode JWT header: %v", err)
	}
	var header map[string]string
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		t.Fatalf("unmarshal JWT header: %v", err)
	}
	if header["kid"] != want {
		t.Fatalf("unexpected JWT kid: got %q want %q header=%s", header["kid"], want, headerJSON)
	}
}
