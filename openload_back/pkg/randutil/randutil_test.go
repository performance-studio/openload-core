package randutil

import (
	"regexp"
	"strings"
	"testing"
)

// -- GenerateUUID -------------------------------------------------------------

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func TestGenerateUUID_Format(t *testing.T) {
	t.Parallel()
	uuid := GenerateUUID()
	if !uuidPattern.MatchString(uuid) {
		t.Errorf("GenerateUUID() %q does not match UUID format xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx", uuid)
	}
}

func TestGenerateUUID_Length(t *testing.T) {
	t.Parallel()
	uuid := GenerateUUID()
	if len(uuid) != 36 {
		t.Errorf("GenerateUUID() length: want 36, got %d (%q)", len(uuid), uuid)
	}
}

func TestGenerateUUID_HyphensAtCorrectPositions(t *testing.T) {
	t.Parallel()
	uuid := GenerateUUID()
	for _, pos := range []int{8, 13, 18, 23} {
		if uuid[pos] != '-' {
			t.Errorf("GenerateUUID(): want '-' at index %d, got %q in %q", pos, uuid[pos], uuid)
		}
	}
}

func TestGenerateUUID_Uniqueness(t *testing.T) {
	t.Parallel()
	const n = 1000
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		id := GenerateUUID()
		if _, dup := seen[id]; dup {
			t.Fatalf("GenerateUUID() produced duplicate value %q after %d calls", id, i+1)
		}
		seen[id] = struct{}{}
	}
}

func TestGenerateUUID_OnlyHexAndHyphens(t *testing.T) {
	t.Parallel()
	for i := 0; i < 100; i++ {
		uuid := GenerateUUID()
		for _, ch := range uuid {
			if !strings.ContainsRune("0123456789abcdef-", ch) {
				t.Errorf("GenerateUUID() contains unexpected character %q in %q", ch, uuid)
			}
		}
	}
}

// -- RandomAlphaString --------------------------------------------------------

var alphaCharset = regexp.MustCompile(`^[a-z0-9]+$`)

func TestRandomAlphaString_Length(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 5, 10, 32, 100} {
		got := RandomAlphaString(n)
		if len(got) != n {
			t.Errorf("RandomAlphaString(%d): want length %d, got %d (%q)", n, n, len(got), got)
		}
	}
}

func TestRandomAlphaString_Charset(t *testing.T) {
	t.Parallel()
	for i := 0; i < 100; i++ {
		got := RandomAlphaString(20)
		if !alphaCharset.MatchString(got) {
			t.Errorf("RandomAlphaString() contains characters outside [a-z0-9]: %q", got)
		}
	}
}

func TestRandomAlphaString_Zero_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	got := RandomAlphaString(0)
	if got != "" {
		t.Errorf("RandomAlphaString(0): want empty string, got %q", got)
	}
}

func TestRandomAlphaString_Uniqueness(t *testing.T) {
	t.Parallel()
	const n = 500
	seen := make(map[string]struct{}, n)
	for i := 0; i < n; i++ {
		s := RandomAlphaString(12)
		if _, dup := seen[s]; dup {
			// Collision is theoretically possible but astronomically unlikely for 12-char strings.
			t.Logf("RandomAlphaString(12) collision on attempt %d: %q", i+1, s)
		}
		seen[s] = struct{}{}
	}
	if len(seen) < n/2 {
		t.Errorf("RandomAlphaString() appears non-random: only %d unique values in %d calls", len(seen), n)
	}
}

func TestRandomAlphaString_DistributionNotAllSameChar(t *testing.T) {
	t.Parallel()
	// Very long string should contain more than 1 unique character.
	got := RandomAlphaString(200)
	unique := make(map[rune]struct{})
	for _, ch := range got {
		unique[ch] = struct{}{}
	}
	if len(unique) < 5 {
		t.Errorf("RandomAlphaString(200) has suspiciously few unique chars (%d): %q", len(unique), got)
	}
}
