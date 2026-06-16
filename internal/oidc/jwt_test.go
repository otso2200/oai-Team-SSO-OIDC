package oidc

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestSignIDTokenSignatureVerifies(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	token, err := SignIDToken(IDTokenInput{
		Issuer:    "http://issuer.example",
		Audience:  "openai-client",
		Nonce:     "nonce-1",
		Email:     "User@Example.com",
		IssuedAt:  time.Unix(1000, 0),
		ExpiresAt: time.Unix(2000, 0),
		KeyID:     "kid-1",
		Key:       key,
	})
	if err != nil {
		t.Fatalf("sign id token: %v", err)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected three jwt parts, got %d", len(parts))
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
		t.Fatalf("verify signature: %v", err)
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	for _, want := range []string{`"email":"user@example.com"`, `"nonce":"nonce-1"`, `"aud":"openai-client"`} {
		if !strings.Contains(string(payload), want) {
			t.Fatalf("expected %s in payload %s", want, payload)
		}
	}
}
