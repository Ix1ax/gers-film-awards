package identity

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func Clean(s string) string {
	s = norm.NFC.String(s)
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\u200b', '\ufeff', '\u2060':
			return -1
		case '‐', '‑', '‒', '–':
			return '-'
		default:
			return r
		}
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func Normalize(s string) string {
	return strings.ReplaceAll(strings.ToLower(Clean(s)), "ё", "е")
}

func NameWord(s string) bool {
	hasLetter := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case r == '-', r == '\u0027', r == '’':
		default:
			return false
		}
	}
	return hasLetter
}

func LoginName(s string) (string, bool) {
	parts := strings.Fields(Clean(s))
	if len(parts) != 2 || !NameWord(parts[0]) || !NameWord(parts[1]) {
		return "", false
	}
	return Normalize(strings.Join(parts, " ")), true
}

func Table(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 6 {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1 && n <= 9999
}

func GuestLogin(s string) (string, bool) {
	value := Normalize(s)
	if value == "" || len(value) > 256 {
		return "", false
	}
	hasLetter := false
	for _, r := range value {
		if unicode.IsLetter(r) {
			hasLetter = true
			continue
		}
		if unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.' || r == '\'' || r == '\u2019' {
			continue
		}
		return "", false
	}
	return value, hasLetter
}
