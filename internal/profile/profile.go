package profile

import (
	"fmt"
	"strings"
	"unicode"
)

type Profile struct {
	Email      string
	Name       string
	GivenName  string
	FamilyName string
}

func Build(email string) (Profile, error) {
	local, domain, err := normalizeEmailParts(email)
	if err != nil {
		return Profile{}, err
	}

	name := displayNameFromLocal(local)
	givenName := firstNamePart(name)

	return Profile{
		Email:      local + "@" + domain,
		Name:       name,
		GivenName:  givenName,
		FamilyName: "",
	}, nil
}

func normalizeEmailParts(email string) (string, string, error) {
	trimmed := strings.TrimSpace(email)
	if strings.Count(trimmed, "@") != 1 {
		return "", "", fmt.Errorf("email must contain exactly one @")
	}

	parts := strings.Split(trimmed, "@")
	local := strings.ToLower(strings.TrimSpace(parts[0]))
	domain := strings.ToLower(strings.TrimSpace(parts[1]))
	if local == "" || domain == "" {
		return "", "", fmt.Errorf("email must include both local part and domain")
	}
	if containsWhitespace(local) || containsWhitespace(domain) {
		return "", "", fmt.Errorf("email local part and domain must not contain whitespace")
	}

	return local, domain, nil
}

func displayNameFromLocal(local string) string {
	words := strings.FieldsFunc(local, isNameSeparator)
	if len(words) == 0 {
		return local
	}

	for index, word := range words {
		words[index] = titleWord(word)
	}

	return strings.Join(words, " ")
}

func firstNamePart(name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return name
	}

	return words[0]
}

func titleWord(word string) string {
	runes := []rune(strings.ToLower(word))
	if len(runes) == 0 {
		return word
	}

	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func isNameSeparator(char rune) bool {
	return char == '.' || char == '_' || char == '-'
}

func containsWhitespace(value string) bool {
	return strings.IndexFunc(value, unicode.IsSpace) >= 0
}
