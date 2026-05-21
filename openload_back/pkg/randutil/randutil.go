package randutil

import (
	"fmt"
	"math/rand"
)

// GenerateUUID returns a random UUID-shaped identifier.
// Uses math/rand intentionally — these values are synthetic test data, not security tokens.
func GenerateUUID() string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%08x%04x",
		rand.Uint32(),
		rand.Uint32()>>16,
		rand.Uint32()>>16,
		rand.Uint32()>>16,
		rand.Uint32(),
		rand.Uint32()>>16,
	)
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
