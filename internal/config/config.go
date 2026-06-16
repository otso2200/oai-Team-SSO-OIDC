package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultAccessTokenTTL = time.Hour
	defaultAuthCodeTTL    = 5 * time.Minute
	defaultIDTokenTTL     = time.Hour
	defaultKeyID          = "openai-tems-sso-oidc"
	defaultPort           = "8080"
)

type LookupFunc func(string) (string, bool)

type Config struct {
	Port                       string
	PublicIssuer               string
	OIDCClientID               string
	OIDCClientSecret           string
	AllowedRedirectURIs        []string
	AllowedEmailDomains        []string
	RequireLoginCode           bool
	LoginCode                  string
	LockEmailFromLoginHint     bool
	EnableTurnstile            bool
	TurnstileSiteKey           string
	TurnstileSecretKey         string
	OIDCSigningKeyPath         string
	OIDCKeyID                  string
	OIDCAutoGenerateSigningKey bool
	OIDCAuthCodeTTL            time.Duration
	OIDCAccessTokenTTL         time.Duration
	OIDCIDTokenTTL             time.Duration
}

func LoadFromEnv() (Config, error) {
	return Load(os.LookupEnv)
}

func Load(lookup LookupFunc) (Config, error) {
	if configFile := optionalValue(lookup, "CONFIG_FILE", ""); configFile != "" {
		runtime, err := LoadRuntimeFile(configFile, lookup)
		if err != nil {
			return Config{}, err
		}
		return runtime.Tenants[0].Config, nil
	}

	var missing []string

	rawIssuer := requiredValue(lookup, "PUBLIC_ISSUER", &missing)
	rawRedirectURIs := requiredValue(lookup, "OIDC_ALLOWED_REDIRECT_URIS", &missing)
	rawDomains := requiredValue(lookup, "ALLOWED_EMAIL_DOMAINS", &missing)

	cfg := Config{
		Port:               optionalValue(lookup, "PORT", defaultPort),
		OIDCClientID:       requiredValue(lookup, "OIDC_CLIENT_ID", &missing),
		OIDCClientSecret:   requiredValue(lookup, "OIDC_CLIENT_SECRET", &missing),
		OIDCSigningKeyPath: requiredValue(lookup, "OIDC_SIGNING_KEY_PATH", &missing),
		OIDCKeyID:          optionalValue(lookup, "OIDC_KEY_ID", defaultKeyID),
		LoginCode:          loginCodeValue(lookup),
		TurnstileSiteKey:   optionalValue(lookup, "TURNSTILE_SITE_KEY", ""),
		TurnstileSecretKey: optionalValue(lookup, "TURNSTILE_SECRET_KEY", ""),
	}

	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	if err := populateParsedValues(lookup, rawIssuer, rawRedirectURIs, rawDomains, &cfg); err != nil {
		return Config{}, err
	}

	if cfg.RequireLoginCode && cfg.LoginCode == "" {
		return Config{}, fmt.Errorf("LOGIN_CODE is required when REQUIRE_LOGIN_CODE is true")
	}
	if err := validateTurnstileConfig(cfg.EnableTurnstile, cfg.TurnstileSiteKey, cfg.TurnstileSecretKey); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func populateParsedValues(
	lookup LookupFunc,
	rawIssuer string,
	rawRedirectURIs string,
	rawDomains string,
	cfg *Config,
) error {
	var err error

	if cfg.PublicIssuer, err = parseAbsoluteURL("PUBLIC_ISSUER", rawIssuer); err != nil {
		return err
	}
	if cfg.AllowedRedirectURIs, err = parseURLList("OIDC_ALLOWED_REDIRECT_URIS", rawRedirectURIs); err != nil {
		return err
	}
	if cfg.AllowedEmailDomains, err = parseDomainList("ALLOWED_EMAIL_DOMAINS", rawDomains); err != nil {
		return err
	}
	if cfg.RequireLoginCode, err = parseBool(lookup, "REQUIRE_LOGIN_CODE", false); err != nil {
		return err
	}
	if cfg.LockEmailFromLoginHint, err = parseBool(lookup, "LOCK_EMAIL_FROM_LOGIN_HINT", true); err != nil {
		return err
	}
	if cfg.EnableTurnstile, err = parseBool(lookup, "ENABLE_TURNSTILE", false); err != nil {
		return err
	}
	if cfg.OIDCAutoGenerateSigningKey, err = parseBool(lookup, "OIDC_AUTO_GENERATE_SIGNING_KEY", true); err != nil {
		return err
	}
	if cfg.OIDCAuthCodeTTL, err = parseDuration(lookup, "OIDC_AUTH_CODE_TTL", defaultAuthCodeTTL); err != nil {
		return err
	}
	if cfg.OIDCAccessTokenTTL, err = parseDuration(lookup, "OIDC_ACCESS_TOKEN_TTL", defaultAccessTokenTTL); err != nil {
		return err
	}
	if cfg.OIDCIDTokenTTL, err = parseDuration(lookup, "OIDC_ID_TOKEN_TTL", defaultIDTokenTTL); err != nil {
		return err
	}

	return nil
}

func loginCodeValue(lookup LookupFunc) string {
	value := optionalValue(lookup, "LOGIN_CODE", "")
	if value != "" {
		return value
	}

	return optionalValue(lookup, "LOGIN_CODE_BCRYPT_HASH", "")
}

func requiredValue(lookup LookupFunc, name string, missing *[]string) string {
	value, ok := lookup(name)
	value = strings.TrimSpace(value)
	if !ok || value == "" {
		*missing = append(*missing, name)
	}

	return value
}

func optionalValue(lookup LookupFunc, name string, fallback string) string {
	value, ok := lookup(name)
	value = strings.TrimSpace(value)
	if !ok || value == "" {
		return fallback
	}

	return value
}

func parseAbsoluteURL(name string, value string) (string, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("%s must be an absolute URL with scheme and host", name)
	}

	return strings.TrimRight(value, "/"), nil
}

func parseURLList(name string, value string) ([]string, error) {
	entries, err := parseList(name, value)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if _, err := parseAbsoluteURL(name, entry); err != nil {
			return nil, err
		}
	}

	return entries, nil
}

func parseDomainList(name string, value string) ([]string, error) {
	entries, err := parseList(name, value)
	if err != nil {
		return nil, err
	}

	domains := make([]string, 0, len(entries))
	for _, entry := range entries {
		domain := strings.ToLower(entry)
		if strings.Contains(domain, "://") || strings.ContainsAny(domain, "/@") {
			return nil, fmt.Errorf("%s entries must be bare email domains", name)
		}
		domains = append(domains, domain)
	}

	return domains, nil
}

func parseList(name string, value string) ([]string, error) {
	parts := strings.Split(value, ",")
	entries := make([]string, 0, len(parts))

	for _, part := range parts {
		entry := strings.TrimSpace(part)
		if entry == "" {
			return nil, fmt.Errorf("%s must be a comma-separated list without empty entries", name)
		}
		entries = append(entries, entry)
	}

	return entries, nil
}

func parseBool(lookup LookupFunc, name string, fallback bool) (bool, error) {
	value, ok := lookup(name)
	value = strings.ToLower(strings.TrimSpace(value))
	if !ok || value == "" {
		return fallback, nil
	}

	switch value {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be a boolean: true, false, 1, 0, yes, or no", name)
	}
}

func parseDuration(lookup LookupFunc, name string, fallback time.Duration) (time.Duration, error) {
	value, ok := lookup(name)
	value = strings.TrimSpace(value)
	if !ok || value == "" {
		return fallback, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 5m or 1h", name)
	}

	return parsed, nil
}

func validateTurnstileConfig(enabled bool, siteKey string, secretKey string) error {
	if !enabled {
		return nil
	}
	if siteKey == "" || secretKey == "" {
		return fmt.Errorf("TURNSTILE_SITE_KEY and TURNSTILE_SECRET_KEY are required when ENABLE_TURNSTILE is true")
	}

	return nil
}
