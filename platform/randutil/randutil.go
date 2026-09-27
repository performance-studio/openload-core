package randutil

import (
	"math/rand"
	"uuid"
)

// GenerateUUID returns a random RFC 9562 UUID via the standard library.
// Values are synthetic test data, not security tokens.
func GenerateUUID() string {
	return uuid.NewV4().String()
}

// RandomAlphaString returns an n-character random alphanumeric string.
func RandomAlphaString(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[rand.Intn(len(charset))]
	}
	return string(b)
}
