package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"openaitemsssooidc/internal/config"
	"openaitemsssooidc/internal/discovery"
	"openaitemsssooidc/internal/jwks"
)

func TestRuntimeHTTPDiscoveryAndJWKSDifferByHost(t *testing.T) {
	handler := newRuntimeHTTPHandler(t)

	docA := requestDiscovery(t, handler, "SSO-A.Example.Test:443")
	docB := requestDiscovery(t, handler, "sso-b.example.test")
	if docA.Issuer != "https://sso-a.example.test" || docB.Issuer != "https://sso-b.example.test" {
		t.Fatalf("unexpected tenant issuers: A=%q B=%q", docA.Issuer, docB.Issuer)
	}

	jwksA := requestJWKS(t, handler, "sso-a.example.test")
	jwksB := requestJWKS(t, handler, "sso-b.example.test")
	if jwksA.Keys[0].Kid != "kid-a" || jwksB.Keys[0].Kid != "kid-b" {
		t.Fatalf("unexpected tenant JWKS kids: A=%+v B=%+v", jwksA.Keys, jwksB.Keys)
	}

	unknown := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, discovery.OpenIDConfigurationPath, nil)
	request.Host = "unknown.example.test"
	handler.ServeHTTP(unknown, request)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("expected unknown tenant host to be rejected, got %d %s", unknown.Code, unknown.Body.String())
	}
}

func newRuntimeHTTPHandler(t *testing.T) http.Handler {
	t.Helper()
	runtime := config.RuntimeConfig{
		Port:        "18080",
		DefaultHost: "sso-a.example.test",
		MultiTenant: true,
		Tenants: []config.TenantConfig{
			{Name: "team-a", Hosts: []string{"sso-a.example.test"}, Config: workerTenantRuntimeConfig(t, workerTenantConfig{issuer: "https://sso-a.example.test", clientID: "client-a", secret: "secret-a", redirect: "https://client.example.test/a/callback", domain: "a.example.test", passcode: "a-pass", kid: "kid-a"})},
			{Name: "team-b", Hosts: []string{"sso-b.example.test"}, Config: workerTenantRuntimeConfig(t, workerTenantConfig{issuer: "https://sso-b.example.test", clientID: "client-b", secret: "secret-b", redirect: "https://client.example.test/b/callback", domain: "b.example.test", passcode: "b-pass", kid: "kid-b"})},
		},
	}
	app, err := NewFromRuntime(runtime)
	if err != nil {
		t.Fatalf("new runtime app: %v", err)
	}
	mux := http.NewServeMux()
	app.Register(mux)
	return mux
}

func requestDiscovery(t *testing.T, handler http.Handler, host string) discovery.Document {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, discovery.OpenIDConfigurationPath, nil)
	request.Host = host
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected discovery status for %s: %d %s", host, recorder.Code, recorder.Body.String())
	}
	var doc discovery.Document
	if err := json.NewDecoder(recorder.Body).Decode(&doc); err != nil {
		t.Fatalf("decode discovery for %s: %v", host, err)
	}
	return doc
}

func requestJWKS(t *testing.T, handler http.Handler, host string) jwks.Document {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, discovery.JWKSPath, nil)
	request.Host = host
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected JWKS status for %s: %d %s", host, recorder.Code, recorder.Body.String())
	}
	var doc jwks.Document
	if err := json.NewDecoder(recorder.Body).Decode(&doc); err != nil {
		t.Fatalf("decode JWKS for %s: %v", host, err)
	}
	if len(doc.Keys) != 1 {
		t.Fatalf("expected one JWKS key for %s, got %+v", host, doc.Keys)
	}
	return doc
}
