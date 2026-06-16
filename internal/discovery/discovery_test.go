package discovery

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"openaitemsssooidc/internal/config"
)

func TestNewDocumentBuildsEndpointURLsFromPublicIssuer(t *testing.T) {
	doc := NewDocument(config.Config{
		PublicIssuer: "https://issuer.example.com/oidc",
	})

	if doc.Issuer != "https://issuer.example.com/oidc" {
		t.Fatalf("unexpected issuer: %q", doc.Issuer)
	}

	wantEndpoints := map[string]string{
		"authorization": "https://issuer.example.com/oidc/oauth2/authorize",
		"token":         "https://issuer.example.com/oidc/oauth2/token",
		"userinfo":      "https://issuer.example.com/oidc/oauth2/userinfo",
		"jwks":          "https://issuer.example.com/oidc/.well-known/jwks.json",
	}
	gotEndpoints := map[string]string{
		"authorization": doc.AuthorizationEndpoint,
		"token":         doc.TokenEndpoint,
		"userinfo":      doc.UserinfoEndpoint,
		"jwks":          doc.JWKSURI,
	}

	for name, want := range wantEndpoints {
		if gotEndpoints[name] != want {
			t.Fatalf("unexpected %s endpoint: got %q want %q",
				name,
				gotEndpoints[name],
				want,
			)
		}
	}
}

func TestHandlerReturnsOpenIDConfigurationJSON(t *testing.T) {
	handler := Handler(config.Config{
		PublicIssuer: "http://localhost:18080",
	})
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, OpenIDConfigurationPath, nil)

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("unexpected content type: %q", contentType)
	}

	var doc Document
	if err := json.NewDecoder(response.Body).Decode(&doc); err != nil {
		t.Fatalf("expected valid discovery json: %v", err)
	}

	if doc.Issuer != "http://localhost:18080" {
		t.Fatalf("unexpected issuer: %q", doc.Issuer)
	}
	if !contains(doc.ScopesSupported, "openid") || !contains(doc.ClaimsSupported, "email") {
		t.Fatalf("missing expected OIDC metadata: %+v", doc)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}

	return false
}
