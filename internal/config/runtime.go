package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

const defaultTenantName = "default"

type RuntimeConfig struct {
	Port        string
	DefaultHost string
	MultiTenant bool
	Tenants     []TenantConfig
}

type TenantConfig struct {
	Name  string
	Hosts []string
	Config
}

type rawRuntimeConfig struct {
	Server  rawServerConfig   `json:"server"`
	Tenants []rawTenantConfig `json:"tenants"`
}

type rawServerConfig struct {
	Port        string `json:"port"`
	DefaultHost string `json:"default_host"`
}

type rawTenantConfig struct {
	Name                       string   `json:"name"`
	Hosts                      []string `json:"hosts"`
	PublicIssuer               string   `json:"public_issuer"`
	OIDCClientID               string   `json:"oidc_client_id"`
	OIDCClientSecret           string   `json:"oidc_client_secret"`
	AllowedRedirectURIs        []string `json:"oidc_allowed_redirect_uris"`
	AllowedEmailDomains        []string `json:"allowed_email_domains"`
	RequireLoginCode           string   `json:"require_login_code"`
	LoginCode                  string   `json:"login_code"`
	LockEmailFromLoginHint     string   `json:"lock_email_from_login_hint"`
	EnableTurnstile            string   `json:"enable_turnstile"`
	TurnstileSiteKey           string   `json:"turnstile_site_key"`
	TurnstileSecretKey         string   `json:"turnstile_secret_key"`
	OIDCSigningKeyPath         string   `json:"oidc_signing_key_path"`
	OIDCKeyID                  string   `json:"oidc_key_id"`
	OIDCAutoGenerateSigningKey string   `json:"oidc_auto_generate_signing_key"`
	OIDCAuthCodeTTL            string   `json:"oidc_auth_code_ttl"`
	OIDCAccessTokenTTL         string   `json:"oidc_access_token_ttl"`
	OIDCIDTokenTTL             string   `json:"oidc_id_token_ttl"`
}

func LoadRuntimeFromEnv() (RuntimeConfig, error) {
	return LoadRuntime(os.LookupEnv)
}

func LoadRuntime(lookup LookupFunc) (RuntimeConfig, error) {
	configFile := optionalValue(lookup, "CONFIG_FILE", "")
	if configFile == "" {
		return loadSingleTenantRuntime(lookup)
	}

	return LoadRuntimeFile(configFile, lookup)
}

func LoadRuntimeFile(path string, lookup LookupFunc) (RuntimeConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return RuntimeConfig{}, fmt.Errorf("read CONFIG_FILE %q: %w", path, err)
	}

	raw, err := parseRuntimeConfigData(data)
	if err != nil {
		return RuntimeConfig{}, fmt.Errorf("parse CONFIG_FILE %q: %w", path, err)
	}

	return buildRuntimeConfig(raw, lookup)
}

func NormalizeHost(value string) string {
	host := strings.TrimSpace(strings.ToLower(value))
	if host == "" {
		return ""
	}
	if parsed, err := url.Parse(host); err == nil && parsed.Host != "" {
		host = parsed.Host
	}
	if split, _, err := net.SplitHostPort(host); err == nil {
		host = split
	} else if strings.Count(host, ":") == 1 {
		host = strings.Split(host, ":")[0]
	}
	return strings.Trim(host, "[]")
}

func loadSingleTenantRuntime(lookup LookupFunc) (RuntimeConfig, error) {
	cfg, err := Load(lookup)
	if err != nil {
		return RuntimeConfig{}, err
	}

	host, err := issuerHost(cfg.PublicIssuer)
	if err != nil {
		return RuntimeConfig{}, err
	}
	return RuntimeConfig{
		Port:        cfg.Port,
		DefaultHost: host,
		Tenants: []TenantConfig{{
			Name:   defaultTenantName,
			Hosts:  []string{host},
			Config: cfg,
		}},
	}, nil
}

func parseRuntimeConfigData(data []byte) (rawRuntimeConfig, error) {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") {
		var raw rawRuntimeConfig
		if err := json.Unmarshal(data, &raw); err != nil {
			return rawRuntimeConfig{}, err
		}
		return raw, nil
	}
	return parseSimpleRuntimeYAML(trimmed)
}

func buildRuntimeConfig(raw rawRuntimeConfig, lookup LookupFunc) (RuntimeConfig, error) {
	port := strings.TrimSpace(raw.Server.Port)
	if port == "" {
		port = optionalValue(lookup, "PORT", defaultPort)
	}
	runtime := RuntimeConfig{
		Port:        port,
		DefaultHost: NormalizeHost(raw.Server.DefaultHost),
		MultiTenant: true,
	}
	if len(raw.Tenants) == 0 {
		return RuntimeConfig{}, fmt.Errorf("tenants must contain at least one tenant")
	}
	for index, rawTenant := range raw.Tenants {
		tenant, err := buildTenantConfig(index, port, rawTenant)
		if err != nil {
			return RuntimeConfig{}, err
		}
		runtime.Tenants = append(runtime.Tenants, tenant)
	}
	if runtime.DefaultHost == "" {
		runtime.DefaultHost = runtime.Tenants[0].Hosts[0]
	}
	return validateRuntimeHosts(runtime)
}

func buildTenantConfig(index int, port string, raw rawTenantConfig) (TenantConfig, error) {
	name := strings.TrimSpace(raw.Name)
	if name == "" {
		name = fmt.Sprintf("tenant-%d", index+1)
	}
	cfg := Config{Port: port, OIDCKeyID: defaultKeyID}
	cfg.OIDCAutoGenerateSigningKey = true
	cfg.LockEmailFromLoginHint = true
	if err := populateRawTenantConfig(raw, &cfg); err != nil {
		return TenantConfig{}, fmt.Errorf("tenant %q: %w", name, err)
	}
	hosts, err := normalizeTenantHosts(raw.Hosts)
	if err != nil {
		return TenantConfig{}, fmt.Errorf("tenant %q: %w", name, err)
	}
	return TenantConfig{Name: name, Hosts: hosts, Config: cfg}, nil
}

func populateRawTenantConfig(raw rawTenantConfig, cfg *Config) error {
	var err error
	if cfg.PublicIssuer, err = parseAbsoluteURL("public_issuer", raw.PublicIssuer); err != nil {
		return err
	}
	cfg.OIDCClientID = strings.TrimSpace(raw.OIDCClientID)
	cfg.OIDCClientSecret = strings.TrimSpace(raw.OIDCClientSecret)
	cfg.OIDCSigningKeyPath = strings.TrimSpace(raw.OIDCSigningKeyPath)
	cfg.OIDCKeyID = optionalRaw(raw.OIDCKeyID, defaultKeyID)
	cfg.LoginCode = strings.TrimSpace(raw.LoginCode)
	cfg.TurnstileSiteKey = strings.TrimSpace(raw.TurnstileSiteKey)
	cfg.TurnstileSecretKey = strings.TrimSpace(raw.TurnstileSecretKey)
	if err := populateRawLists(raw, cfg); err != nil {
		return err
	}
	if err := populateRawFlags(raw, cfg); err != nil {
		return err
	}
	return validateTenantConfig(*cfg)
}

func populateRawLists(raw rawTenantConfig, cfg *Config) error {
	var err error
	if cfg.AllowedRedirectURIs, err = parseURLSlice("oidc_allowed_redirect_uris", raw.AllowedRedirectURIs); err != nil {
		return err
	}
	if cfg.AllowedEmailDomains, err = parseDomainSlice("allowed_email_domains", raw.AllowedEmailDomains); err != nil {
		return err
	}
	return nil
}

func populateRawFlags(raw rawTenantConfig, cfg *Config) error {
	var err error
	if cfg.RequireLoginCode, err = parseRawBool("require_login_code", raw.RequireLoginCode, false); err != nil {
		return err
	}
	if cfg.LockEmailFromLoginHint, err = parseRawBool("lock_email_from_login_hint", raw.LockEmailFromLoginHint, true); err != nil {
		return err
	}
	if cfg.EnableTurnstile, err = parseRawBool("enable_turnstile", raw.EnableTurnstile, false); err != nil {
		return err
	}
	if cfg.OIDCAutoGenerateSigningKey, err = parseRawBool("oidc_auto_generate_signing_key", raw.OIDCAutoGenerateSigningKey, true); err != nil {
		return err
	}
	return populateRawTTLs(raw, cfg)
}

func populateRawTTLs(raw rawTenantConfig, cfg *Config) error {
	var err error
	if cfg.OIDCAuthCodeTTL, err = parseRawDuration("oidc_auth_code_ttl", raw.OIDCAuthCodeTTL, defaultAuthCodeTTL); err != nil {
		return err
	}
	if cfg.OIDCAccessTokenTTL, err = parseRawDuration("oidc_access_token_ttl", raw.OIDCAccessTokenTTL, defaultAccessTokenTTL); err != nil {
		return err
	}
	if cfg.OIDCIDTokenTTL, err = parseRawDuration("oidc_id_token_ttl", raw.OIDCIDTokenTTL, defaultIDTokenTTL); err != nil {
		return err
	}
	return nil
}

func validateTenantConfig(cfg Config) error {
	var missing []string
	for name, value := range map[string]string{
		"oidc_client_id":        cfg.OIDCClientID,
		"oidc_client_secret":    cfg.OIDCClientSecret,
		"oidc_signing_key_path": cfg.OIDCSigningKeyPath,
	} {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required settings: %s", strings.Join(missing, ", "))
	}
	if cfg.RequireLoginCode && cfg.LoginCode == "" {
		return fmt.Errorf("login_code is required when require_login_code is true")
	}
	return validateTurnstileConfig(cfg.EnableTurnstile, cfg.TurnstileSiteKey, cfg.TurnstileSecretKey)
}

func parseURLSlice(name string, values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("%s must contain at least one entry", name)
	}
	return parseURLList(name, strings.Join(values, ","))
}

func parseDomainSlice(name string, values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("%s must contain at least one entry", name)
	}
	return parseDomainList(name, strings.Join(values, ","))
}

func parseRawBool(name string, value string, fallback bool) (bool, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback, nil
	}
	return parseBool(singleValueLookup(name, trimmed), name, fallback)
}

func parseRawDuration(name string, value string, fallback time.Duration) (time.Duration, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback, nil
	}
	return parseDuration(singleValueLookup(name, trimmed), name, fallback)
}

func optionalRaw(value string, fallback string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}

func normalizeTenantHosts(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("hosts must contain at least one entry")
	}
	hosts := make([]string, 0, len(values))
	for _, value := range values {
		host := NormalizeHost(value)
		if host == "" {
			return nil, fmt.Errorf("hosts must not contain empty entries")
		}
		hosts = append(hosts, host)
	}
	return hosts, nil
}

func validateRuntimeHosts(runtime RuntimeConfig) (RuntimeConfig, error) {
	seen := map[string]string{}
	for _, tenant := range runtime.Tenants {
		for _, host := range tenant.Hosts {
			if owner, ok := seen[host]; ok {
				return RuntimeConfig{}, fmt.Errorf("host %q is used by both %q and %q", host, owner, tenant.Name)
			}
			seen[host] = tenant.Name
		}
	}
	if _, ok := seen[runtime.DefaultHost]; !ok {
		return RuntimeConfig{}, fmt.Errorf("default_host %q does not match any tenant host", runtime.DefaultHost)
	}
	return runtime, nil
}

func issuerHost(issuer string) (string, error) {
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("PUBLIC_ISSUER must contain a host")
	}
	return NormalizeHost(parsed.Host), nil
}

func singleValueLookup(name string, value string) LookupFunc {
	return func(candidate string) (string, bool) {
		if candidate != name {
			return "", false
		}
		return value, true
	}
}
