package discovery

import (
	"encoding/json"
	"net/http"

	"openaitemsssooidc/internal/config"
)

const (
	OpenIDConfigurationPath = "/.well-known/openid-configuration"
	JWKSPath                = "/.well-known/jwks.json"
	AuthorizationPath       = "/oauth2/authorize"
	TokenPath               = "/oauth2/token"
	UserinfoPath            = "/oauth2/userinfo"
)

type Document struct {
	Issuer                           string   `json:"issuer"`
	AuthorizationEndpoint            string   `json:"authorization_endpoint"`
	TokenEndpoint                    string   `json:"token_endpoint"`
	UserinfoEndpoint                 string   `json:"userinfo_endpoint"`
	JWKSURI                          string   `json:"jwks_uri"`
	ResponseTypesSupported           []string `json:"response_types_supported"`
	SubjectTypesSupported            []string `json:"subject_types_supported"`
	IDTokenSigningAlgValuesSupported []string `json:"id_token_signing_alg_values_supported"`
	ScopesSupported                  []string `json:"scopes_supported"`
	ClaimsSupported                  []string `json:"claims_supported"`
}

func NewDocument(cfg config.Config) Document {
	issuer := cfg.PublicIssuer

	return Document{
		Issuer:                issuer,
		AuthorizationEndpoint: endpointURL(issuer, AuthorizationPath),
		TokenEndpoint:         endpointURL(issuer, TokenPath),
		UserinfoEndpoint:      endpointURL(issuer, UserinfoPath),
		JWKSURI:               endpointURL(issuer, JWKSPath),
		ResponseTypesSupported: []string{
			"code",
		},
		SubjectTypesSupported: []string{
			"public",
		},
		IDTokenSigningAlgValuesSupported: []string{
			"RS256",
		},
		ScopesSupported: []string{
			"openid",
			"email",
			"profile",
		},
		ClaimsSupported: []string{
			"sub",
			"iss",
			"aud",
			"exp",
			"iat",
			"nonce",
			"email",
			"email_verified",
			"name",
			"given_name",
			"family_name",
		},
	}
}

func Handler(cfg config.Config) http.Handler {
	document := NewDocument(cfg)

	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)

		_ = json.NewEncoder(w).Encode(document)
	})
}

func endpointURL(issuer string, path string) string {
	return issuer + path
}
