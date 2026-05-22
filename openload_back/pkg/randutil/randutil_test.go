package randutil

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func TestGenerateUUID_Format(t *testing.T) {
	t.Parallel()
	assert.Regexp(t, uuidPattern, GenerateUUID())
}

func TestGenerateUUID_Length(t *testing.T) {
	t.Parallel()
	assert.Len(t, GenerateUUID(), 36)
}

func TestGenerateUUID_HyphensAtCorrectPositions(t *testing.T) {
	t.Parallel()
	uuid := GenerateUUID()
	for _, pos := range []int{8, 13, 18, 23} {
		assert.Equal(t, byte('-'), uuid[pos], "want '-' at index %d in %q", pos, uuid)
	}
}

func TestGenerateUUID_Uniqueness(t *testing.T) {
	t.Parallel()
	const n = 1000
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		id := GenerateUUID()
		_, dup := seen[id]
		require.False(t, dup, "GenerateUUID() produced duplicate value %q after %d calls", id, i+1)
		seen[id] = struct{}{}
	}
}

func TestGenerateUUID_OnlyHexAndHyphens(t *testing.T) {
	t.Parallel()
	for i := 0; i < 100; i++ {
		uuid := GenerateUUID()
		for _, ch := range uuid {
			assert.True(t, strings.ContainsRune("0123456789abcdef-", ch),
				"GenerateUUID() contains unexpected character %q in %q", ch, uuid)
		}
	}
}

var alphaCharset = regexp.MustCompile(`^[a-z0-9]+$`)

func TestRandomAlphaString_Length(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 5, 10, 32, 100} {
		assert.Len(t, RandomAlphaString(n), n, "RandomAlphaString(%d)", n)
	}
}

func TestRandomAlphaString_Charset(t *testing.T) {
	t.Parallel()
	for i := 0; i < 100; i++ {
		assert.Regexp(t, alphaCharset, RandomAlphaString(20))
	}
}

func TestRandomAlphaString_Zero_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	assert.Empty(t, RandomAlphaString(0))
}

func TestRandomAlphaString_Uniqueness(t *testing.T) {
	t.Parallel()
	const n = 500
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		s := RandomAlphaString(12)
		if _, dup := seen[s]; dup {
			t.Logf("RandomAlphaString(12) collision on attempt %d: %q", i+1, s)
		}
		seen[s] = struct{}{}
	}
	assert.GreaterOrEqual(t, len(seen), n/2,
		"RandomAlphaString() appears non-random: only %d unique values in %d calls", len(seen), n)
}

func TestRandomAlphaString_DistributionNotAllSameChar(t *testing.T) {
	t.Parallel()
	got := RandomAlphaString(200)
	unique := make(map[rune]struct{})
	for _, ch := range got {
		unique[ch] = struct{}{}
	}
	assert.GreaterOrEqual(t, len(unique), 5,
		"RandomAlphaString(200) has suspiciously few unique chars (%d): %q", len(unique), got)
}
