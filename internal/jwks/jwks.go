package jwks

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"

	"openaitemsssooidc/internal/config"
)

type Store struct {
	PrivateKey *rsa.PrivateKey
	KeyID      string
}

type Document struct {
	Keys []Key `json:"keys"`
}

type Key struct {
	Kty string `json:"kty"`
	Use string `json:"use,omitempty"`
	Alg string `json:"alg,omitempty"`
	Kid string `json:"kid,omitempty"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func Load(cfg config.Config) (*Store, error) {
	if _, err := os.Stat(cfg.OIDCSigningKeyPath); err != nil {
		if !os.IsNotExist(err) || !cfg.OIDCAutoGenerateSigningKey {
			return nil, fmt.Errorf("stat signing key %q: %w", cfg.OIDCSigningKeyPath, err)
		}

		privateKey, err := generateSigningKey(cfg.OIDCSigningKeyPath)
		if err != nil {
			return nil, err
		}

		return &Store{PrivateKey: privateKey, KeyID: cfg.OIDCKeyID}, nil
	}

	privateKey, err := loadPrivateKey(cfg.OIDCSigningKeyPath)
	if err != nil {
		return nil, err
	}

	return &Store{PrivateKey: privateKey, KeyID: cfg.OIDCKeyID}, nil
}

func (s *Store) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(Document{Keys: []Key{s.PublicKey()}})
}

func (s *Store) PublicKey() Key {
	return publicKey(s.PrivateKey.PublicKey, s.KeyID)
}

func loadPrivateKey(path string) (*rsa.PrivateKey, error) {
	pemBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read signing key %q: %w", path, err)
	}

	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("signing key %q does not contain PEM data", path)
	}

	switch block.Type {
	case "RSA PRIVATE KEY":
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse signing key %q: %w", path, err)
		}

		privateKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("signing key %q is not an RSA private key", path)
		}

		return privateKey, nil
	default:
		return nil, fmt.Errorf("signing key %q must contain an RSA private key", path)
	}
}

func generateSigningKey(path string) (*rsa.PrivateKey, error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate signing key: %w", err)
	}

	if err := persistSigningKey(path, privateKey); err != nil {
		return nil, err
	}

	return privateKey, nil
}

func persistSigningKey(path string, privateKey *rsa.PrivateKey) error {
	encoded, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return fmt.Errorf("marshal signing key: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create signing key directory: %w", err)
	}

	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write signing key %q: %w", path, err)
	}

	return nil
}

func publicKey(publicKey rsa.PublicKey, keyID string) Key {
	return Key{
		Kty: "RSA",
		Use: "sig",
		Alg: "RS256",
		Kid: keyID,
		N:   base64.RawURLEncoding.EncodeToString(publicKey.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(publicKey.E)).Bytes()),
	}
}
