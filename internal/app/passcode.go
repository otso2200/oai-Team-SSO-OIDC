package app

import (
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	passcodePrefixPlain  = "plain:"
	passcodePrefixBcrypt = "bcrypt:"
	passcodePrefixSHA256 = "sha256:"
	passcodePrefixSHA512 = "sha512:"
)

func verifyLoginCode(configured string, submitted string) bool {
	value := strings.TrimSpace(configured)
	if value == "" {
		return false
	}
	if isBcryptHash(value) {
		return compareBcrypt(value, submitted)
	}

	lower := strings.ToLower(value)
	switch {
	case strings.HasPrefix(lower, passcodePrefixPlain):
		return constantTimeEqual(value[len(passcodePrefixPlain):], submitted)
	case strings.HasPrefix(lower, passcodePrefixBcrypt):
		return compareBcrypt(value[len(passcodePrefixBcrypt):], submitted)
	case strings.HasPrefix(lower, passcodePrefixSHA256):
		sum := sha256.Sum256([]byte(submitted))
		return compareHexHash(value[len(passcodePrefixSHA256):], sum[:])
	case strings.HasPrefix(lower, passcodePrefixSHA512):
		sum := sha512.Sum512([]byte(submitted))
		return compareHexHash(value[len(passcodePrefixSHA512):], sum[:])
	default:
		return constantTimeEqual(value, submitted)
	}
}

func isBcryptHash(value string) bool {
	return strings.HasPrefix(value, "$2a$") ||
		strings.HasPrefix(value, "$2b$") ||
		strings.HasPrefix(value, "$2x$") ||
		strings.HasPrefix(value, "$2y$")
}

func compareBcrypt(hash string, submitted string) bool {
	return bcrypt.CompareHashAndPassword([]byte(strings.TrimSpace(hash)), []byte(submitted)) == nil
}

func compareHexHash(expectedHex string, actual []byte) bool {
	expected, err := hex.DecodeString(strings.TrimSpace(expectedHex))
	if err != nil || len(expected) != len(actual) {
		return false
	}

	return subtle.ConstantTimeCompare(expected, actual) == 1
}

func constantTimeEqual(expected string, actual string) bool {
	if len(expected) != len(actual) {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) == 1
}
