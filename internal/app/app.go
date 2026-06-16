package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"openaitemsssooidc/internal/authorize"
	"openaitemsssooidc/internal/config"
	"openaitemsssooidc/internal/discovery"
	"openaitemsssooidc/internal/jwks"
	"openaitemsssooidc/internal/oidc"
	"openaitemsssooidc/internal/session"
)

const LoginPath = "/login"

type App struct {
	Config       config.Config
	JWKS         *jwks.Store
	Codes        *session.AuthorizationCodes
	AccessTokens *session.AccessTokens
	Now          func() time.Time
	Turnstile    TurnstileVerifier
	Tenants      *TenantRegistry
}

func New(cfg config.Config, jwksStore *jwks.Store) *App {
	now := time.Now
	codes := session.NewAuthorizationCodes(now)
	accessTokens := session.NewAccessTokens(now)
	turnstile := NewTurnstileVerifier(cfg)
	app := &App{
		Config:       cfg,
		JWKS:         jwksStore,
		Codes:        codes,
		AccessTokens: accessTokens,
		Now:          now,
		Turnstile:    turnstile,
	}
	app.Tenants = app.singleTenantRegistry(cfg, jwksStore, codes, accessTokens, turnstile)
	return app
}

func NewFromRuntime(runtime config.RuntimeConfig) (*App, error) {
	now := time.Now
	registry, err := NewTenantRegistry(runtime, now)
	if err != nil {
		return nil, err
	}
	defaultTenant := registry.MustDefault()
	return &App{
		Config:       defaultTenant.Config,
		JWKS:         defaultTenant.JWKS,
		Codes:        defaultTenant.Codes,
		AccessTokens: defaultTenant.AccessTokens,
		Now:          now,
		Turnstile:    defaultTenant.Turnstile,
		Tenants:      registry,
	}, nil
}

func (a *App) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+discovery.OpenIDConfigurationPath, a.handleDiscovery)
	mux.HandleFunc("GET "+discovery.JWKSPath, a.handleJWKS)
	mux.HandleFunc("GET "+authorize.AuthorizePath, a.handleAuthorize)
	mux.HandleFunc("POST "+LoginPath, a.handleLogin)
	mux.HandleFunc("POST "+discovery.TokenPath, a.handleToken)
	mux.HandleFunc("GET "+discovery.UserinfoPath, a.handleUserinfo)
}

func (a *App) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	tenant, ok := a.tenantForAPI(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, discovery.NewDocument(tenant.Config))
}

func (a *App) handleJWKS(w http.ResponseWriter, r *http.Request) {
	tenant, ok := a.tenantForAPI(w, r)
	if !ok {
		return
	}
	tenant.JWKS.ServeHTTP(w, r)
}

func (a *App) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	tenant, ok := a.tenantForRequest(w, r)
	if !ok {
		return
	}
	req, err := authorize.Parse(r, tenant.Config)
	if err != nil {
		renderAuthorizeError(w, err.Error())
		return
	}
	authorize.RenderLogin(w, authorize.NewLoginView(req, tenant.Config, ""), http.StatusOK)
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	tenant, ok := a.tenantForRequest(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		a.renderLoginError(w, r, tenant.Config, "Unable to read the submitted login form.")
		return
	}
	authReq, err := authorize.ValidateFromForm(r, tenant.Config)
	if err != nil {
		writeBrowserError(w, http.StatusBadRequest, err.Error())
		return
	}
	email, err := submittedEmail(r, tenant.Config)
	if err != nil {
		a.renderLoginError(w, r, tenant.Config, err.Error())
		return
	}
	if err := validatePasscode(r.FormValue("passcode"), tenant.Config); err != nil {
		a.renderLoginError(w, r, tenant.Config, err.Error())
		return
	}
	if err := validateTurnstile(r, tenant); err != nil {
		a.renderLoginError(w, r, tenant.Config, err.Error())
		return
	}
	code, err := createAuthorizationCode(tenant, authReq, email)
	if err != nil {
		writeBrowserError(w, http.StatusInternalServerError, "Unable to create authorization code.")
		return
	}
	redirectWithCode(w, r, authReq, code)
}

func createAuthorizationCode(tenant *TenantRuntime, authReq authorize.Request, email string) (string, error) {
	return tenant.Codes.Create(session.AuthorizationCode{
		ClientID:    authReq.ClientID,
		RedirectURI: authReq.RedirectURI,
		Email:       email,
		Nonce:       authReq.Nonce,
		Scope:       authReq.Scope,
	}, tenant.Config.OIDCAuthCodeTTL)
}

func redirectWithCode(w http.ResponseWriter, r *http.Request, authReq authorize.Request, code string) {
	redirectTo, err := url.Parse(authReq.RedirectURI)
	if err != nil {
		writeBrowserError(w, http.StatusBadRequest, "redirect_uri is invalid")
		return
	}
	query := redirectTo.Query()
	query.Set("code", code)
	if authReq.State != "" {
		query.Set("state", authReq.State)
	}
	redirectTo.RawQuery = query.Encode()
	http.Redirect(w, r, redirectTo.String(), http.StatusFound)
}

func validateTurnstile(r *http.Request, tenant *TenantRuntime) error {
	if !tenant.Config.EnableTurnstile {
		return nil
	}
	token := strings.TrimSpace(r.FormValue("cf-turnstile-response"))
	if token == "" {
		return errors.New("Turnstile verification is required.")
	}
	remoteIP := clientIP(r.RemoteAddr)
	if err := tenant.Turnstile.Verify(r.Context(), token, remoteIP); err != nil {
		return fmt.Errorf("Turnstile verification failed: %w", err)
	}
	return nil
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return strings.TrimSpace(remoteAddr)
	}
	return host
}

func (a *App) handleToken(w http.ResponseWriter, r *http.Request) {
	tenant, ok := a.tenantForAPI(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid form body")
		return
	}
	if r.FormValue("grant_type") != "authorization_code" {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "only authorization_code is supported")
		return
	}
	if !validClientAuth(r, tenant.Config) {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "invalid client credentials")
		return
	}
	codeValue, err := tenant.Codes.Redeem(strings.TrimSpace(r.FormValue("code")))
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "authorization code is invalid, expired, or already used")
		return
	}
	clientID, _ := clientCredentials(r)
	if r.FormValue("redirect_uri") != codeValue.RedirectURI || clientID != codeValue.ClientID {
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "authorization code does not match this request")
		return
	}
	a.writeTokenResponse(w, tenant, codeValue)
}

func (a *App) writeTokenResponse(w http.ResponseWriter, tenant *TenantRuntime, codeValue session.AuthorizationCode) {
	accessToken, err := tenant.AccessTokens.Create(session.AccessToken{Email: codeValue.Email, Scope: codeValue.Scope}, tenant.Config.OIDCAccessTokenTTL)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "unable to issue access token")
		return
	}
	issuedAt := a.Now()
	idToken, err := oidc.SignIDToken(oidc.IDTokenInput{
		Issuer:    tenant.Config.PublicIssuer,
		Audience:  tenant.Config.OIDCClientID,
		Nonce:     codeValue.Nonce,
		Email:     codeValue.Email,
		IssuedAt:  issuedAt,
		ExpiresAt: issuedAt.Add(tenant.Config.OIDCIDTokenTTL),
		KeyID:     tenant.JWKS.KeyID,
		Key:       tenant.JWKS.PrivateKey,
	})
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "unable to issue id token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": accessToken,
		"id_token":     idToken,
		"token_type":   "Bearer",
		"expires_in":   int(tenant.Config.OIDCAccessTokenTTL.Seconds()),
		"scope":        codeValue.Scope,
	})
}

func (a *App) handleUserinfo(w http.ResponseWriter, r *http.Request) {
	tenant, ok := a.tenantForAPI(w, r)
	if !ok {
		return
	}
	tokenValue := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if tokenValue == "" || tokenValue == r.Header.Get("Authorization") {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_token", "missing bearer token")
		return
	}
	accessToken, err := tenant.AccessTokens.Get(tokenValue)
	if err != nil {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_token", "unknown or expired bearer token")
		return
	}
	profile, err := oidc.BuildClaimsProfile(accessToken.Email)
	if err != nil {
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "unable to build user profile")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sub":            profile.Subject,
		"email":          profile.Email,
		"email_verified": true,
		"name":           profile.Name,
		"given_name":     profile.GivenName,
		"family_name":    profile.FamilyName,
	})
}

func submittedEmail(r *http.Request, cfg config.Config) (string, error) {
	prefix := strings.TrimSpace(r.FormValue("email_prefix"))
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("email_domain")))
	if prefix == "" || domain == "" {
		return "", errors.New("Email account is required.")
	}
	if !domainAllowed(domain, cfg.AllowedEmailDomains) {
		return "", fmt.Errorf("Email domain %s is not allowed.", domain)
	}
	if strings.ContainsAny(prefix, "@ \t\n\r") {
		return "", errors.New("Email account contains invalid characters.")
	}
	return strings.ToLower(prefix) + "@" + domain, nil
}

func validatePasscode(passcode string, cfg config.Config) error {
	if !cfg.RequireLoginCode {
		return nil
	}
	if strings.TrimSpace(passcode) == "" {
		return errors.New("Passcode is required.")
	}
	if verifyLoginCode(cfg.LoginCode, passcode) {
		return nil
	}
	return errors.New("Passcode is invalid.")
}

func validClientAuth(r *http.Request, cfg config.Config) bool {
	clientID, clientSecret := clientCredentials(r)
	return clientID == cfg.OIDCClientID && clientSecret == cfg.OIDCClientSecret
}

func clientCredentials(r *http.Request) (string, string) {
	clientID, clientSecret, ok := r.BasicAuth()
	if ok {
		return clientID, clientSecret
	}
	return r.FormValue("client_id"), r.FormValue("client_secret")
}

func (a *App) renderLoginError(w http.ResponseWriter, r *http.Request, cfg config.Config, message string) {
	authReq, err := authorize.ValidateFromForm(r, cfg)
	if err != nil {
		writeBrowserError(w, http.StatusBadRequest, err.Error())
		return
	}
	authorize.RenderLogin(w, authorize.NewLoginView(authReq, cfg, message), http.StatusBadRequest)
}

func renderAuthorizeError(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = fmt.Fprintf(w, "<!doctype html><title>Authorization error</title><h1>Unable to continue</h1><p>%s</p>", message)
}

func writeBrowserError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<!doctype html><title>Authorization error</title><h1>Unable to continue</h1><p>%s</p>", message)
}

func writeOAuthError(w http.ResponseWriter, status int, code string, description string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": description})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func domainAllowed(domain string, allowed []string) bool {
	for _, candidate := range allowed {
		if strings.EqualFold(domain, candidate) {
			return true
		}
	}
	return false
}
