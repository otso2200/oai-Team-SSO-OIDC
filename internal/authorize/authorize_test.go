package authorize

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"openaitemsssooidc/internal/config"
)

func TestParseAcceptsValidRequest(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, AuthorizePath+"?"+url.Values{
		"client_id":     {"openai-client"},
		"redirect_uri":  {"http://localhost:3000/callback"},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {"state-1"},
		"nonce":         {"nonce-1"},
		"login_hint":    {"user@example.com"},
	}.Encode(), nil)

	got, err := Parse(request, testConfig())
	if err != nil {
		t.Fatalf("expected valid request: %v", err)
	}
	if got.ClientID != "openai-client" || got.LoginHint != "user@example.com" {
		t.Fatalf("unexpected request: %+v", got)
	}
}

func TestParseRejectsUnsupportedResponseType(t *testing.T) {
	request := authorizeRequest("response_type", "token")

	_, err := Parse(request, testConfig())
	if err == nil || !strings.Contains(err.Error(), "response_type") {
		t.Fatalf("expected response_type error, got %v", err)
	}
}

func TestParseRejectsUnknownClientID(t *testing.T) {
	request := authorizeRequest("client_id", "wrong-client")

	_, err := Parse(request, testConfig())
	if err == nil || !strings.Contains(err.Error(), "client_id") {
		t.Fatalf("expected client_id error, got %v", err)
	}
}

func TestParseRejectsDisallowedRedirectURI(t *testing.T) {
	request := authorizeRequest("redirect_uri", "http://evil.example/callback")

	_, err := Parse(request, testConfig())
	if err == nil || !strings.Contains(err.Error(), "redirect_uri") {
		t.Fatalf("expected redirect_uri error, got %v", err)
	}
}

func TestHandlerRendersBrowserVisibleError(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := authorizeRequest("response_type", "token")

	Handler(testConfig()).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "Unable to continue") || !strings.Contains(body, "response_type") {
		t.Fatalf("expected visible error page, got %s", body)
	}
	if strings.Contains(body, "code=") {
		t.Fatalf("invalid request must not issue an authorization code: %s", body)
	}
}

func TestHandlerRendersLoginPlaceholderForValidRequest(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := authorizeRequest("", "")

	Handler(testConfig()).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "请使用已获批准的企业邮箱登录以继续。") || strings.Contains(body, "code=") {
		t.Fatalf("unexpected valid request body: %s", body)
	}
}

func TestNewLoginViewLocksSupportedHint(t *testing.T) {
	view := NewLoginView(Request{LoginHint: " User@Example.com "}, config.Config{
		AllowedEmailDomains:    []string{"example.com"},
		LockEmailFromLoginHint: true,
		RequireLoginCode:       true,
	}, "")

	if !view.EmailLocked {
		t.Fatal("expected email to be locked")
	}
	if view.EmailPrefix != "User" || view.EmailDomain != "example.com" {
		t.Fatalf("unexpected locked email parts: %+v", view)
	}
	if !view.RequireLoginCode {
		t.Fatal("expected passcode to be required")
	}
}

func TestNewLoginViewAllowsManualEmailEntry(t *testing.T) {
	view := NewLoginView(Request{}, config.Config{
		AllowedEmailDomains: []string{"example.com", "example.org"},
	}, "")

	if view.EmailLocked {
		t.Fatal("expected editable email state")
	}
	if view.EmailDomain != "example.com" {
		t.Fatalf("expected first allowed domain default, got %q", view.EmailDomain)
	}
}

func TestRenderLoginIncludesPasscodeToggleWhenRequired(t *testing.T) {
	recorder := httptest.NewRecorder()
	RenderLogin(recorder, NewLoginView(Request{}, config.Config{
		AllowedEmailDomains: []string{"example.com"},
		RequireLoginCode:    true,
	}, ""), http.StatusOK)

	body := recorder.Body.String()
	for _, want := range []string{"邮箱账号", "访问口令", "togglePasscode", "授权登录"} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in login body: %s", want, body)
		}
	}
}

func TestRenderLoginIncludesTurnstileWidgetWhenConfigured(t *testing.T) {
	recorder := httptest.NewRecorder()
	RenderLogin(recorder, NewLoginView(Request{}, config.Config{
		AllowedEmailDomains: []string{"example.com"},
		EnableTurnstile:     true,
		TurnstileSiteKey:    "site-key",
	}, ""), http.StatusOK)

	body := recorder.Body.String()
	for _, want := range []string{
		"https://challenges.cloudflare.com/turnstile/v0/api.js",
		"class=\"cf-turnstile\"",
		"data-sitekey=\"site-key\"",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in login body: %s", want, body)
		}
	}
}

func TestRenderLoginOmitsTurnstileWidgetWhenDisabled(t *testing.T) {
	recorder := httptest.NewRecorder()
	RenderLogin(recorder, NewLoginView(Request{}, config.Config{
		AllowedEmailDomains: []string{"example.com"},
		TurnstileSiteKey:    "site-key",
	}, ""), http.StatusOK)

	if body := recorder.Body.String(); strings.Contains(body, "cf-turnstile") {
		t.Fatalf("expected turnstile widget to be omitted: %s", body)
	}
}

func TestRenderLoginRemovesUtilityIconsAndOpenAILinks(t *testing.T) {
	recorder := httptest.NewRecorder()
	RenderLogin(recorder, NewLoginView(Request{}, config.Config{
		AllowedEmailDomains: []string{"example.com"},
	}, ""), http.StatusOK)

	body := recorder.Body.String()
	for _, removed := range []string{"class=\"utils\"", "https://openai.com/business/", "https://help.openai.com/"} {
		if strings.Contains(body, removed) {
			t.Fatalf("expected %q to be removed from login body: %s", removed, body)
		}
	}
}

func authorizeRequest(overrideKey string, overrideValue string) *http.Request {
	values := url.Values{
		"client_id":     {"openai-client"},
		"redirect_uri":  {"http://localhost:3000/callback"},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {"state-1"},
		"nonce":         {"nonce-1"},
	}
	if overrideKey != "" {
		values.Set(overrideKey, overrideValue)
	}

	return httptest.NewRequest(http.MethodGet, AuthorizePath+"?"+values.Encode(), nil)
}

func testConfig() config.Config {
	return config.Config{
		OIDCClientID:        "openai-client",
		AllowedRedirectURIs: []string{"http://localhost:3000/callback"},
	}
}
