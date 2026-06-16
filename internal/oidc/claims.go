package oidc

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"openaitemsssooidc/internal/profile"
)

type ClaimsProfile struct {
	Subject    string
	Email      string
	Name       string
	GivenName  string
	FamilyName string
}

func BuildClaimsProfile(email string) (ClaimsProfile, error) {
	p, err := profile.Build(email)
	if err != nil {
		return ClaimsProfile{}, err
	}

	subjectHash := sha256.Sum256([]byte(strings.ToLower(p.Email)))
	return ClaimsProfile{
		Subject:    base64.RawURLEncoding.EncodeToString(subjectHash[:]),
		Email:      p.Email,
		Name:       p.Name,
		GivenName:  p.GivenName,
		FamilyName: p.FamilyName,
	}, nil
}
