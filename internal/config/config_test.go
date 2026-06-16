package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadRejectsMissingRequiredSettings(t *testing.T) {
	_, err := Load(mapLookup(map[string]string{}))
	if err == nil {
		t.Fatal("expected missing settings error")
	}

	message := err.Error()
	for _, name := range []string{
		"PUBLIC_ISSUER",
		"OIDC_CLIENT_ID",
		"OIDC_CLIENT_SECRET",
		"OIDC_ALLOWED_REDIRECT_URIS",
		"ALLOWED_EMAIL_DOMAINS",
		"OIDC_SIGNING_KEY_PATH",
	} {
		if !strings.Contains(message, name) {
			t.Fatalf("expected error to mention %s, got %q", name, message)
		}
	}
}

func TestLoadParsesConfiguredValues(t *testing.T) {
	cfg, err := Load(mapLookup(map[string]string{
		"PUBLIC_ISSUER":                  " https://issuer.example.com/ ",
		"OIDC_CLIENT_ID":                 " openai-client ",
		"OIDC_CLIENT_SECRET":             " secret-value ",
		"OIDC_ALLOWED_REDIRECT_URIS":     " https://app.example.com/callback, http://localhost:3000/oidc ",
		"ALLOWED_EMAIL_DOMAINS":          " Example.COM, team.example.org ",
		"OIDC_SIGNING_KEY_PATH":          " ./secrets/key.pem ",
		"REQUIRE_LOGIN_CODE":             "yes",
		"LOGIN_CODE":                     " plain:correct-pass ",
		"LOCK_EMAIL_FROM_LOGIN_HINT":     "false",
		"OIDC_AUTO_GENERATE_SIGNING_KEY": "false",
		"OIDC_AUTH_CODE_TTL":             "10m",
		"OIDC_ACCESS_TOKEN_TTL":          "2h",
		"OIDC_ID_TOKEN_TTL":              "30m",
		"OIDC_KEY_ID":                    " key-1 ",
		"PORT":                           " 18080 ",
		"ENABLE_TURNSTILE":               "true",
		"TURNSTILE_SITE_KEY":             " site-key ",
		"TURNSTILE_SECRET_KEY":           " secret-key ",
	}))
	if err != nil {
		t.Fatalf("expected config to load: %v", err)
	}

	if cfg.PublicIssuer != "https://issuer.example.com" {
		t.Fatalf("unexpected issuer: %q", cfg.PublicIssuer)
	}
	if cfg.Port != "18080" || cfg.OIDCKeyID != "key-1" {
		t.Fatalf("unexpected optional values: port=%q kid=%q", cfg.Port, cfg.OIDCKeyID)
	}
	if cfg.OIDCClientSecret != "secret-value" {
		t.Fatalf("unexpected client secret trimming: %q", cfg.OIDCClientSecret)
	}
	if cfg.TurnstileSiteKey != "site-key" || cfg.TurnstileSecretKey != "secret-key" {
		t.Fatalf("unexpected turnstile keys: site=%q secret=%q", cfg.TurnstileSiteKey, cfg.TurnstileSecretKey)
	}
	if got := strings.Join(cfg.AllowedEmailDomains, ","); got != "example.com,team.example.org" {
		t.Fatalf("unexpected domains: %q", got)
	}
	if got := strings.Join(cfg.AllowedRedirectURIs, ","); got != "https://app.example.com/callback,http://localhost:3000/oidc" {
		t.Fatalf("unexpected redirect uris: %q", got)
	}
	if !cfg.RequireLoginCode || cfg.LockEmailFromLoginHint || !cfg.EnableTurnstile || cfg.OIDCAutoGenerateSigningKey {
		t.Fatalf("unexpected booleans: require=%t lock=%t turnstile=%t auto=%t",
			cfg.RequireLoginCode,
			cfg.LockEmailFromLoginHint,
			cfg.EnableTurnstile,
			cfg.OIDCAutoGenerateSigningKey,
		)
	}
	if cfg.OIDCAuthCodeTTL != 10*time.Minute || cfg.OIDCAccessTokenTTL != 2*time.Hour || cfg.OIDCIDTokenTTL != 30*time.Minute {
		t.Fatalf("unexpected ttl values: code=%s access=%s id=%s",
			cfg.OIDCAuthCodeTTL,
			cfg.OIDCAccessTokenTTL,
			cfg.OIDCIDTokenTTL,
		)
	}
}

func TestLoadRejectsInvalidBoolean(t *testing.T) {
	values := validConfigValues()
	values["REQUIRE_LOGIN_CODE"] = "sometimes"

	_, err := Load(mapLookup(values))
	if err == nil {
		t.Fatal("expected invalid boolean error")
	}
	if !strings.Contains(err.Error(), "REQUIRE_LOGIN_CODE") {
		t.Fatalf("expected boolean env name in error, got %q", err.Error())
	}
}

func TestLoadRequiresLoginCodeWhenPasscodeEnabled(t *testing.T) {
	values := validConfigValues()
	values["REQUIRE_LOGIN_CODE"] = "true"

	_, err := Load(mapLookup(values))
	if err == nil {
		t.Fatal("expected passcode requirement error")
	}
	if !strings.Contains(err.Error(), "LOGIN_CODE") {
		t.Fatalf("expected login code env name in error, got %q", err.Error())
	}
}

func TestLoadAcceptsLegacyLoginCodeBcryptHash(t *testing.T) {
	values := validConfigValues()
	values["REQUIRE_LOGIN_CODE"] = "true"
	values["LOGIN_CODE_BCRYPT_HASH"] = "$2a$legacy"

	cfg, err := Load(mapLookup(values))
	if err != nil {
		t.Fatalf("expected legacy passcode env to load: %v", err)
	}
	if cfg.LoginCode != "$2a$legacy" {
		t.Fatalf("unexpected legacy login code: %q", cfg.LoginCode)
	}
}

func TestLoadDefaultsToAutoGenerateSigningKey(t *testing.T) {
	cfg, err := Load(mapLookup(validConfigValues()))
	if err != nil {
		t.Fatalf("expected config to load: %v", err)
	}
	if !cfg.OIDCAutoGenerateSigningKey {
		t.Fatal("expected signing key auto-generation to be enabled by default")
	}
}

func TestLoadAllowsTurnstileKeysWhenDisabled(t *testing.T) {
	values := validConfigValues()
	values["TURNSTILE_SITE_KEY"] = "site-key"
	values["TURNSTILE_SECRET_KEY"] = "secret-key"

	cfg, err := Load(mapLookup(values))
	if err != nil {
		t.Fatalf("expected disabled turnstile keys to load: %v", err)
	}
	if cfg.EnableTurnstile {
		t.Fatal("expected turnstile to be disabled by default")
	}
}

func TestLoadRequiresTurnstileKeysWhenEnabled(t *testing.T) {
	for name, values := range map[string]map[string]string{
		"missing secret": withConfigValues(map[string]string{
			"ENABLE_TURNSTILE":   "true",
			"TURNSTILE_SITE_KEY": "site-key",
		}),
		"missing site": withConfigValues(map[string]string{
			"ENABLE_TURNSTILE":     "true",
			"TURNSTILE_SECRET_KEY": "secret-key",
		}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(mapLookup(values))
			if err == nil {
				t.Fatal("expected paired turnstile config error")
			}
			if !strings.Contains(err.Error(), "TURNSTILE_SITE_KEY") {
				t.Fatalf("expected turnstile env names in error, got %q", err.Error())
			}
		})
	}
}

func validConfigValues() map[string]string {
	return map[string]string{
		"PUBLIC_ISSUER":              "http://localhost:8080",
		"OIDC_CLIENT_ID":             "openai-client",
		"OIDC_CLIENT_SECRET":         "client-secret",
		"OIDC_ALLOWED_REDIRECT_URIS": "http://localhost:3000/callback",
		"ALLOWED_EMAIL_DOMAINS":      "example.com",
		"OIDC_SIGNING_KEY_PATH":      "./secrets/key.pem",
	}
}

func withConfigValues(overrides map[string]string) map[string]string {
	values := validConfigValues()
	for name, value := range overrides {
		values[name] = value
	}
	return values
}

func mapLookup(values map[string]string) LookupFunc {
	return func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
}
