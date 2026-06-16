package profile

import (
	"strings"
	"testing"
)

func TestBuildNormalizesWhitespaceAndDomain(t *testing.T) {
	got, err := Build("  Alice.Smith@Example.COM  ")
	if err != nil {
		t.Fatalf("expected profile to build: %v", err)
	}

	if got.Email != "alice.smith@example.com" {
		t.Fatalf("unexpected email: %q", got.Email)
	}
	if got.Name != "Alice Smith" {
		t.Fatalf("unexpected display name: %q", got.Name)
	}
	if got.GivenName != "Alice" {
		t.Fatalf("unexpected given_name: %q", got.GivenName)
	}
	if got.FamilyName != "" {
		t.Fatalf("expected empty family_name, got %q", got.FamilyName)
	}
}

func TestBuildUsesStablePrefixNormalization(t *testing.T) {
	got, err := Build("  JOHN_doe-dev@Team.Example.Org ")
	if err != nil {
		t.Fatalf("expected profile to build: %v", err)
	}

	if got.Email != "john_doe-dev@team.example.org" {
		t.Fatalf("unexpected email: %q", got.Email)
	}
	if got.Name != "John Doe Dev" || got.GivenName != "John" {
		t.Fatalf("unexpected names: name=%q given=%q", got.Name, got.GivenName)
	}
}

func TestBuildRejectsInvalidEmailShape(t *testing.T) {
	cases := []string{
		"",
		"alice",
		"@example.com",
		"alice@",
		"alice@example.com@extra",
		"ali ce@example.com",
		"alice@example .com",
	}

	for _, input := range cases {
		_, err := Build(input)
		if err == nil {
			t.Fatalf("expected %q to be rejected", input)
		}
		if !strings.Contains(err.Error(), "email") {
			t.Fatalf("expected clear email error for %q, got %q", input, err.Error())
		}
	}
}
