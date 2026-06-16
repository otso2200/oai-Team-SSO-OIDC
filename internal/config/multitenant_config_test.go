package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadRuntimeConfigFileParsesTenantSecretsDirectly(t *testing.T) {
	path := writeTenantConfig(t, `
server:
  port: "18080"
  default_host: "sso-a.example.test"
tenants:
  - name: "team-a"
    hosts:
      - "sso-a.example.test"
    public_issuer: "https://sso-a.example.test"
    oidc_client_id: "client-a"
    oidc_client_secret: "secret-from-yaml"
    oidc_allowed_redirect_uris:
      - "https://client.example.test/a/callback"
    allowed_email_domains:
      - "a.example.test"
    require_login_code: true
    login_code: "plain:login-from-yaml"
    lock_email_from_login_hint: false
    oidc_signing_key_path: "/app/secrets/team-a.pem"
    oidc_key_id: "kid-a"
    oidc_auth_code_ttl: "7m"
    oidc_access_token_ttl: "45m"
    oidc_id_token_ttl: "20m"
`)

	runtime, err := LoadRuntime(mapLookup(map[string]string{"CONFIG_FILE": path}))
	if err != nil {
		t.Fatalf("expected tenant config file to load without env expansion: %v", err)
	}
	if !runtime.MultiTenant || len(runtime.Tenants) != 1 {
		t.Fatalf("expected one multi-tenant runtime, got %+v", runtime)
	}
	cfg := runtime.Tenants[0].Config
	if cfg.OIDCClientSecret != "secret-from-yaml" || cfg.LoginCode != "plain:login-from-yaml" {
		t.Fatalf("expected YAML secrets to be parsed directly, got secret=%q code=%q", cfg.OIDCClientSecret, cfg.LoginCode)
	}
	if !cfg.RequireLoginCode || cfg.LockEmailFromLoginHint {
		t.Fatalf("unexpected login flags: require=%t lock=%t", cfg.RequireLoginCode, cfg.LockEmailFromLoginHint)
	}
	if cfg.OIDCAuthCodeTTL != 7*time.Minute || cfg.OIDCAccessTokenTTL != 45*time.Minute || cfg.OIDCIDTokenTTL != 20*time.Minute {
		t.Fatalf("unexpected tenant TTLs: code=%s access=%s id=%s", cfg.OIDCAuthCodeTTL, cfg.OIDCAccessTokenTTL, cfg.OIDCIDTokenTTL)
	}
}

func TestLoadRuntimeFileRejectsDuplicateNormalizedHosts(t *testing.T) {
	path := writeTenantConfig(t, `
tenants:
  - name: "team-a"
    hosts:
      - "SSO-A.Example.Test:8443"
    public_issuer: "https://sso-a.example.test"
    oidc_client_id: "client-a"
    oidc_client_secret: "secret-a"
    oidc_allowed_redirect_uris:
      - "https://client.example.test/a/callback"
    allowed_email_domains:
      - "a.example.test"
    oidc_signing_key_path: "/app/secrets/team-a.pem"
  - name: "team-b"
    hosts:
      - "sso-a.example.test"
    public_issuer: "https://sso-b.example.test"
    oidc_client_id: "client-b"
    oidc_client_secret: "secret-b"
    oidc_allowed_redirect_uris:
      - "https://client.example.test/b/callback"
    allowed_email_domains:
      - "b.example.test"
    oidc_signing_key_path: "/app/secrets/team-b.pem"
`)

	_, err := LoadRuntimeFile(path, mapLookup(map[string]string{}))
	if err == nil {
		t.Fatal("expected duplicate normalized tenant host to be rejected")
	}
	if message := strings.ToLower(err.Error()); !strings.Contains(message, "sso-a.example.test") || !strings.Contains(message, "both") {
		t.Fatalf("expected duplicate host error, got %q", err.Error())
	}
}

func TestNormalizeHostHandlesCaseSchemeAndPort(t *testing.T) {
	for input, want := range map[string]string{
		"SSO-A.Example.Test:8443":      "sso-a.example.test",
		"https://Sso-B.Example.Test/x": "sso-b.example.test",
		" sso-c.example.test ":         "sso-c.example.test",
	} {
		if got := NormalizeHost(input); got != want {
			t.Fatalf("NormalizeHost(%q)=%q want %q", input, got, want)
		}
	}
}

func writeTenantConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tenants.yaml")
	if err := os.WriteFile(path, []byte(strings.TrimSpace(body)+"\n"), 0o600); err != nil {
		t.Fatalf("write tenant config: %v", err)
	}
	return path
}
