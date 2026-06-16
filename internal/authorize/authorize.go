package authorize

import (
	"html/template"
	"net/http"
	"strings"

	"openaitemsssooidc/internal/config"
)

const AuthorizePath = "/oauth2/authorize"

type Request struct {
	ClientID     string
	RedirectURI  string
	ResponseType string
	Scope        string
	State        string
	Nonce        string
	LoginHint    string
}

type LoginView struct {
	Message          string
	Request          Request
	AllowedDomains   []string
	EmailPrefix      string
	EmailDomain      string
	EmailLocked      bool
	RequireLoginCode bool
	EnableTurnstile  bool
	TurnstileSiteKey string
}

type validationError string

func (e validationError) Error() string { return string(e) }

func Handler(cfg config.Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := Parse(r, cfg)
		if err != nil {
			renderError(w, err.Error())
			return
		}

		renderLogin(w, NewLoginView(req, cfg, ""))
	})
}

func Parse(r *http.Request, cfg config.Config) (Request, error) {
	if r.Method != http.MethodGet {
		return Request{}, validationError("authorize endpoint only accepts GET")
	}

	q := r.URL.Query()
	req := Request{
		ClientID:     strings.TrimSpace(q.Get("client_id")),
		RedirectURI:  strings.TrimSpace(q.Get("redirect_uri")),
		ResponseType: strings.TrimSpace(q.Get("response_type")),
		Scope:        strings.TrimSpace(q.Get("scope")),
		State:        q.Get("state"),
		Nonce:        q.Get("nonce"),
		LoginHint:    firstNonEmpty(q.Get("login_hint"), q.Get("email"), q.Get("username")),
	}

	return validate(req, cfg)
}

func ValidateFromForm(r *http.Request, cfg config.Config) (Request, error) {
	req := Request{
		ClientID:     strings.TrimSpace(r.FormValue("client_id")),
		RedirectURI:  strings.TrimSpace(r.FormValue("redirect_uri")),
		ResponseType: strings.TrimSpace(r.FormValue("response_type")),
		Scope:        strings.TrimSpace(r.FormValue("scope")),
		State:        r.FormValue("state"),
		Nonce:        r.FormValue("nonce"),
		LoginHint:    firstNonEmpty(r.FormValue("login_hint"), r.FormValue("email"), r.FormValue("username")),
	}

	return validate(req, cfg)
}

func NewLoginView(req Request, cfg config.Config, message string) LoginView {
	prefix, domain, locked := lockedHint(req.LoginHint, cfg)
	if domain == "" && len(cfg.AllowedEmailDomains) > 0 {
		domain = cfg.AllowedEmailDomains[0]
	}

	return LoginView{
		Message:          message,
		Request:          req,
		AllowedDomains:   cfg.AllowedEmailDomains,
		EmailPrefix:      prefix,
		EmailDomain:      domain,
		EmailLocked:      locked,
		RequireLoginCode: cfg.RequireLoginCode,
		EnableTurnstile:  cfg.EnableTurnstile,
		TurnstileSiteKey: cfg.TurnstileSiteKey,
	}
}

func RenderLogin(w http.ResponseWriter, view LoginView, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = loginTemplate.Execute(w, view)
}

func validate(req Request, cfg config.Config) (Request, error) {
	if req.ResponseType != "code" {
		return Request{}, validationError("unsupported response_type: only code is supported")
	}
	if req.ClientID == "" || req.ClientID != cfg.OIDCClientID {
		return Request{}, validationError("unknown client_id")
	}
	if !allowedRedirectURI(req.RedirectURI, cfg.AllowedRedirectURIs) {
		return Request{}, validationError("redirect_uri is not allowed")
	}

	return req, nil
}

func renderError(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_ = errorTemplate.Execute(w, struct{ Message string }{Message: message})
}

func renderLogin(w http.ResponseWriter, view LoginView) {
	RenderLogin(w, view, http.StatusOK)
}

func lockedHint(hint string, cfg config.Config) (string, string, bool) {
	prefix, domain, ok := splitEmail(hint)
	if !ok || !cfg.LockEmailFromLoginHint || !allowedDomain(domain, cfg.AllowedEmailDomains) {
		return prefix, "", false
	}

	return prefix, domain, true
}

func splitEmail(email string) (string, string, bool) {
	trimmed := strings.TrimSpace(email)
	parts := strings.Split(trimmed, "@")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return strings.TrimSpace(trimmed), "", false
	}

	return strings.TrimSpace(parts[0]), strings.ToLower(strings.TrimSpace(parts[1])), true
}

func allowedRedirectURI(value string, allowed []string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

func allowedDomain(value string, allowed []string) bool {
	for _, candidate := range allowed {
		if strings.EqualFold(value, candidate) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	return ""
}

var _ = template.HTMLEscapeString
