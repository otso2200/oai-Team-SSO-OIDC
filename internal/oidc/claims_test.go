package oidc

import "testing"

func TestBuildClaimsProfileStableSubject(t *testing.T) {
	first, err := BuildClaimsProfile(" User.Name@Example.COM ")
	if err != nil {
		t.Fatalf("build profile: %v", err)
	}
	second, err := BuildClaimsProfile("user.name@example.com")
	if err != nil {
		t.Fatalf("build profile: %v", err)
	}

	if first.Subject == "" || first.Subject != second.Subject {
		t.Fatalf("expected stable subject: first=%q second=%q", first.Subject, second.Subject)
	}
	if first.Email != "user.name@example.com" || first.Name != "User Name" {
		t.Fatalf("unexpected profile: %+v", first)
	}
}
