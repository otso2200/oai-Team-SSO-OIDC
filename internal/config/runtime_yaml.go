package config

import (
	"fmt"
	"strings"
)

func parseSimpleRuntimeYAML(data string) (rawRuntimeConfig, error) {
	parser := simpleRuntimeYAMLParser{}
	for lineNo, line := range strings.Split(data, "\n") {
		if err := parser.parseLine(lineNo+1, line); err != nil {
			return rawRuntimeConfig{}, err
		}
	}
	return parser.raw, nil
}

type simpleRuntimeYAMLParser struct {
	raw     rawRuntimeConfig
	section string
	listKey string
	current *rawTenantConfig
}

func (p *simpleRuntimeYAMLParser) parseLine(lineNo int, line string) error {
	if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
		return nil
	}
	indent := len(line) - len(strings.TrimLeft(line, " "))
	text := strings.TrimSpace(line)
	switch {
	case indent == 0 && strings.HasSuffix(text, ":"):
		return p.setSection(strings.TrimSuffix(text, ":"))
	case p.section == "server" && indent == 2:
		return p.setServerValue(lineNo, text)
	case p.section == "tenants":
		return p.setTenantValue(lineNo, indent, text)
	default:
		return fmt.Errorf("line %d has unsupported YAML structure", lineNo)
	}
}

func (p *simpleRuntimeYAMLParser) setSection(section string) error {
	if section != "server" && section != "tenants" {
		return fmt.Errorf("unsupported top-level section %q", section)
	}
	p.section = section
	p.listKey = ""
	return nil
}

func (p *simpleRuntimeYAMLParser) setServerValue(lineNo int, text string) error {
	key, value, err := splitYAMLKeyValue(lineNo, text)
	if err != nil {
		return err
	}
	switch key {
	case "port":
		p.raw.Server.Port = value
	case "default_host":
		p.raw.Server.DefaultHost = value
	default:
		return fmt.Errorf("line %d has unsupported server key %q", lineNo, key)
	}
	return nil
}

func (p *simpleRuntimeYAMLParser) setTenantValue(lineNo int, indent int, text string) error {
	if indent == 2 && strings.HasPrefix(text, "- ") {
		return p.startTenant(lineNo, strings.TrimSpace(strings.TrimPrefix(text, "- ")))
	}
	if p.current == nil {
		return fmt.Errorf("line %d defines tenant data before a tenant item", lineNo)
	}
	if indent == 4 {
		return p.setTenantScalar(lineNo, text)
	}
	if indent == 6 && strings.HasPrefix(text, "- ") {
		return p.appendTenantList(lineNo, strings.TrimSpace(strings.TrimPrefix(text, "- ")))
	}
	return fmt.Errorf("line %d has unsupported tenant YAML structure", lineNo)
}

func (p *simpleRuntimeYAMLParser) startTenant(lineNo int, text string) error {
	p.raw.Tenants = append(p.raw.Tenants, rawTenantConfig{})
	p.current = &p.raw.Tenants[len(p.raw.Tenants)-1]
	p.listKey = ""
	if text == "" {
		return nil
	}
	key, value, err := splitYAMLKeyValue(lineNo, text)
	if err != nil {
		return err
	}
	return setRawTenantField(p.current, lineNo, key, value)
}

func (p *simpleRuntimeYAMLParser) setTenantScalar(lineNo int, text string) error {
	key, value, err := splitYAMLKeyValueAllowEmpty(lineNo, text)
	if err != nil {
		return err
	}
	if value == "" && tenantKeyIsList(key) {
		p.listKey = key
		return nil
	}
	p.listKey = ""
	return setRawTenantField(p.current, lineNo, key, value)
}

func (p *simpleRuntimeYAMLParser) appendTenantList(lineNo int, value string) error {
	if !tenantKeyIsList(p.listKey) {
		return fmt.Errorf("line %d has list item without supported list key", lineNo)
	}
	return appendRawTenantList(p.current, lineNo, p.listKey, unquoteYAMLValue(value))
}

func tenantKeyIsList(key string) bool {
	return key == "hosts" || key == "oidc_allowed_redirect_uris" || key == "allowed_email_domains"
}

func splitYAMLKeyValue(lineNo int, text string) (string, string, error) {
	key, value, err := splitYAMLKeyValueAllowEmpty(lineNo, text)
	if err != nil {
		return "", "", err
	}
	if value == "" {
		return "", "", fmt.Errorf("line %d key %q requires a value", lineNo, key)
	}
	return key, value, nil
}

func splitYAMLKeyValueAllowEmpty(lineNo int, text string) (string, string, error) {
	key, value, ok := strings.Cut(text, ":")
	if !ok || strings.TrimSpace(key) == "" {
		return "", "", fmt.Errorf("line %d must be a key-value pair", lineNo)
	}
	return strings.TrimSpace(key), unquoteYAMLValue(value), nil
}

func unquoteYAMLValue(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		return strings.ReplaceAll(trimmed[1:len(trimmed)-1], `\"`, `"`)
	}
	if len(trimmed) >= 2 && trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'' {
		return trimmed[1 : len(trimmed)-1]
	}
	return trimmed
}

func setRawTenantField(raw *rawTenantConfig, lineNo int, key string, value string) error {
	switch key {
	case "name":
		raw.Name = value
	case "public_issuer":
		raw.PublicIssuer = value
	case "oidc_client_id":
		raw.OIDCClientID = value
	case "oidc_client_secret":
		raw.OIDCClientSecret = value
	case "require_login_code":
		raw.RequireLoginCode = value
	case "login_code":
		raw.LoginCode = value
	case "lock_email_from_login_hint":
		raw.LockEmailFromLoginHint = value
	case "enable_turnstile":
		raw.EnableTurnstile = value
	case "turnstile_site_key":
		raw.TurnstileSiteKey = value
	case "turnstile_secret_key":
		raw.TurnstileSecretKey = value
	case "oidc_signing_key_path":
		raw.OIDCSigningKeyPath = value
	case "oidc_key_id":
		raw.OIDCKeyID = value
	case "oidc_auto_generate_signing_key":
		raw.OIDCAutoGenerateSigningKey = value
	case "oidc_auth_code_ttl":
		raw.OIDCAuthCodeTTL = value
	case "oidc_access_token_ttl":
		raw.OIDCAccessTokenTTL = value
	case "oidc_id_token_ttl":
		raw.OIDCIDTokenTTL = value
	default:
		return fmt.Errorf("line %d has unsupported tenant key %q", lineNo, key)
	}
	return nil
}

func appendRawTenantList(raw *rawTenantConfig, lineNo int, key string, value string) error {
	switch key {
	case "hosts":
		raw.Hosts = append(raw.Hosts, value)
	case "oidc_allowed_redirect_uris":
		raw.AllowedRedirectURIs = append(raw.AllowedRedirectURIs, value)
	case "allowed_email_domains":
		raw.AllowedEmailDomains = append(raw.AllowedEmailDomains, value)
	default:
		return fmt.Errorf("line %d has unsupported tenant list key %q", lineNo, key)
	}
	return nil
}
