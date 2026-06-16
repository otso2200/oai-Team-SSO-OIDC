package jwks

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"openaitemsssooidc/internal/config"
)

func TestLoadUsesExistingSigningKey(t *testing.T) {
	path := writeTestKey(t)

	store, err := Load(config.Config{
		OIDCSigningKeyPath: path,
		OIDCKeyID:          "kid-1",
	})
	if err != nil {
		t.Fatalf("expected signing key to load: %v", err)
	}

	if store.KeyID != "kid-1" {
		t.Fatalf("unexpected kid: %q", store.KeyID)
	}
	if store.PrivateKey == nil {
		t.Fatal("expected private key")
	}
}

func TestLoadAutoGeneratesSigningKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "oidc.pem")

	store, err := Load(config.Config{
		OIDCSigningKeyPath:         path,
		OIDCKeyID:                  "kid-2",
		OIDCAutoGenerateSigningKey: true,
	})
	if err != nil {
		t.Fatalf("expected generated signing key: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected generated key to be persisted: %v", err)
	}
	if got := store.PublicKey(); got.Kid != "kid-2" || got.Kty != "RSA" {
		t.Fatalf("unexpected public key: %+v", got)
	}
}

func TestServeHTTPReturnsSingleRSAKey(t *testing.T) {
	store := mustStore(t)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil)

	store.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}

	var doc Document
	if err := json.NewDecoder(recorder.Body).Decode(&doc); err != nil {
		t.Fatalf("expected jwks json: %v", err)
	}
	if len(doc.Keys) != 1 {
		t.Fatalf("expected one key, got %d", len(doc.Keys))
	}
	key := doc.Keys[0]
	if key.Kty != "RSA" || key.Kid != "kid-3" || key.Alg != "RS256" {
		t.Fatalf("unexpected jwk: %+v", key)
	}
	if strings.Contains(recorder.Body.String(), "private") {
		t.Fatalf("jwks response must not expose private material: %s", recorder.Body.String())
	}
}

func mustStore(t *testing.T) *Store {
	t.Helper()
	store, err := Load(config.Config{
		OIDCSigningKeyPath: writeTestKey(t),
		OIDCKeyID:          "kid-3",
	})
	if err != nil {
		t.Fatalf("expected store: %v", err)
	}
	return store
}

func writeTestKey(t *testing.T) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	path := filepath.Join(t.TempDir(), "oidc.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}

	return path
}
