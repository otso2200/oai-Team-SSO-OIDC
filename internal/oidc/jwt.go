package oidc

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type IDTokenInput struct {
	Issuer    string
	Audience  string
	Nonce     string
	Email     string
	ExpiresAt time.Time
	IssuedAt  time.Time
	KeyID     string
	Key       *rsa.PrivateKey
}

func SignIDToken(input IDTokenInput) (string, error) {
	profile, err := BuildClaimsProfile(input.Email)
	if err != nil {
		return "", err
	}

	header := map[string]string{"alg": "RS256", "typ": "JWT", "kid": input.KeyID}
	claims := map[string]any{
		"iss":            input.Issuer,
		"sub":            profile.Subject,
		"aud":            input.Audience,
		"exp":            input.ExpiresAt.Unix(),
		"iat":            input.IssuedAt.Unix(),
		"nonce":          input.Nonce,
		"email":          profile.Email,
		"email_verified": true,
		"name":           profile.Name,
		"given_name":     profile.GivenName,
		"family_name":    profile.FamilyName,
	}

	signingInput, err := encodeJWTParts(header, claims)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, input.Key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign id token: %w", err)
	}

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func encodeJWTParts(header map[string]string, claims map[string]any) (string, error) {
	headerBytes, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	return strings.Join([]string{
		base64.RawURLEncoding.EncodeToString(headerBytes),
		base64.RawURLEncoding.EncodeToString(claimsBytes),
	}, "."), nil
}
