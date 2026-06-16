package app

import (
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestVerifyLoginCodeSupportsPlainAndHashFormats(t *testing.T) {
	bcryptHash, err := bcrypt.GenerateFromPassword([]byte("correct-pass"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash passcode: %v", err)
	}

	sha256Hash := sha256.Sum256([]byte("correct-pass"))
	sha512Hash := sha512.Sum512([]byte("correct-pass"))

	cases := []struct {
		name       string
		configured string
	}{
		{name: "implicit plain", configured: "correct-pass"},
		{name: "explicit plain", configured: "plain:correct-pass"},
		{name: "prefixed bcrypt", configured: "bcrypt:" + string(bcryptHash)},
		{name: "legacy raw bcrypt", configured: string(bcryptHash)},
		{name: "sha256", configured: fmt.Sprintf("sha256:%x", sha256Hash)},
		{name: "sha512", configured: fmt.Sprintf("sha512:%x", sha512Hash)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !verifyLoginCode(tc.configured, "correct-pass") {
				t.Fatalf("expected %s to accept correct passcode", tc.name)
			}
			if verifyLoginCode(tc.configured, "wrong-pass") {
				t.Fatalf("expected %s to reject wrong passcode", tc.name)
			}
		})
	}
}

func TestVerifyLoginCodeRejectsInvalidHashValues(t *testing.T) {
	for _, configured := range []string{"", "sha256:not-hex", "sha512:abcd", "bcrypt:not-a-bcrypt-hash"} {
		if verifyLoginCode(configured, "correct-pass") {
			t.Fatalf("expected invalid configured value %q to fail", configured)
		}
	}
}
