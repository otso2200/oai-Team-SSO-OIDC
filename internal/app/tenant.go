package app

import (
	"fmt"
	"net/http"
	"net/url"
	"time"

	"openaitemsssooidc/internal/config"
	"openaitemsssooidc/internal/jwks"
	"openaitemsssooidc/internal/session"
)

type TenantRuntime struct {
	Name         string
	Hosts        []string
	Config       config.Config
	JWKS         *jwks.Store
	Codes        *session.AuthorizationCodes
	AccessTokens *session.AccessTokens
	Turnstile    TurnstileVerifier
}

type TenantRegistry struct {
	defaultHost string
	multiTenant bool
	tenants     map[string]*TenantRuntime
	defaultOne  *TenantRuntime
}

func (a *App) singleTenantRegistry(
	cfg config.Config,
	jwksStore *jwks.Store,
	codes *session.AuthorizationCodes,
	accessTokens *session.AccessTokens,
	turnstile TurnstileVerifier,
) *TenantRegistry {
	host := singleTenantHost(cfg.PublicIssuer)
	tenant := &TenantRuntime{
		Name:         "default",
		Hosts:        []string{host},
		Config:       cfg,
		JWKS:         jwksStore,
		Codes:        codes,
		AccessTokens: accessTokens,
		Turnstile:    turnstile,
	}
	return &TenantRegistry{
		defaultHost: host,
		tenants:     map[string]*TenantRuntime{host: tenant},
		defaultOne:  tenant,
	}
}

func singleTenantHost(issuer string) string {
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return config.NormalizeHost(parsed.Host)
}

func NewTenantRegistry(runtime config.RuntimeConfig, now func() time.Time) (*TenantRegistry, error) {
	registry := &TenantRegistry{
		defaultHost: runtime.DefaultHost,
		multiTenant: runtime.MultiTenant,
		tenants:     map[string]*TenantRuntime{},
	}
	for _, tenantConfig := range runtime.Tenants {
		store, err := jwks.Load(tenantConfig.Config)
		if err != nil {
			return nil, fmt.Errorf("tenant %q jwks: %w", tenantConfig.Name, err)
		}
		tenant := &TenantRuntime{
			Name:         tenantConfig.Name,
			Hosts:        tenantConfig.Hosts,
			Config:       tenantConfig.Config,
			JWKS:         store,
			Codes:        session.NewAuthorizationCodes(now),
			AccessTokens: session.NewAccessTokens(now),
			Turnstile:    NewTurnstileVerifier(tenantConfig.Config),
		}
		for _, host := range tenantConfig.Hosts {
			normalized := config.NormalizeHost(host)
			if _, exists := registry.tenants[normalized]; exists {
				return nil, fmt.Errorf("tenant host %q is registered more than once", normalized)
			}
			registry.tenants[normalized] = tenant
		}
		if tenantHasHost(tenantConfig.Hosts, runtime.DefaultHost) {
			registry.defaultOne = tenant
		}
	}
	if registry.defaultOne == nil {
		return nil, fmt.Errorf("default tenant for host %q was not registered", runtime.DefaultHost)
	}
	return registry, nil
}

func tenantHasHost(hosts []string, target string) bool {
	for _, host := range hosts {
		if config.NormalizeHost(host) == target {
			return true
		}
	}
	return false
}

func (r *TenantRegistry) Resolve(host string) (*TenantRuntime, error) {
	if r == nil {
		return nil, fmt.Errorf("tenant registry is not configured")
	}
	normalized := config.NormalizeHost(host)
	if tenant, ok := r.tenants[normalized]; ok {
		return tenant, nil
	}
	if !r.multiTenant {
		return r.defaultOne, nil
	}
	return nil, fmt.Errorf("unknown host %q", normalized)
}

func (r *TenantRegistry) MustDefault() *TenantRuntime {
	return r.defaultOne
}

func (a *App) syncLegacyDefaultTenant() {
	if a == nil || a.Tenants == nil || a.Tenants.multiTenant || a.Tenants.defaultOne == nil {
		return
	}
	a.Tenants.defaultOne.Config = a.Config
	a.Tenants.defaultOne.JWKS = a.JWKS
	a.Tenants.defaultOne.Codes = a.Codes
	a.Tenants.defaultOne.AccessTokens = a.AccessTokens
	a.Tenants.defaultOne.Turnstile = a.Turnstile
}

func (a *App) tenantForRequest(w http.ResponseWriter, r *http.Request) (*TenantRuntime, bool) {
	a.syncLegacyDefaultTenant()
	tenant, err := a.Tenants.Resolve(r.Host)
	if err != nil {
		writeBrowserError(w, http.StatusNotFound, "Unknown host for this OIDC provider.")
		return nil, false
	}
	return tenant, true
}

func (a *App) tenantForAPI(w http.ResponseWriter, r *http.Request) (*TenantRuntime, bool) {
	a.syncLegacyDefaultTenant()
	tenant, err := a.Tenants.Resolve(r.Host)
	if err != nil {
		writeOAuthError(w, http.StatusNotFound, "invalid_request", "unknown host for this OIDC provider")
		return nil, false
	}
	return tenant, true
}
