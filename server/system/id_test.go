package system

import (
	"regexp"
	"testing"
)

func TestNewIDFormatAndUniqueness(t *testing.T) {
	t.Parallel()
	pattern := regexp.MustCompile(`^usr_[0-9a-f]{12}$`)
	seen := make(map[string]bool, 10000)
	for i := 0; i < 10000; i++ {
		id := NewID("usr")
		if !pattern.MatchString(id) {
			t.Fatalf("NewID = %q, want usr_<12 hex>", id)
		}
		if seen[id] {
			t.Fatalf("NewID produced duplicate %q", id)
		}
		seen[id] = true
	}
}

func TestNewIDEmptyPrefix(t *testing.T) {
	t.Parallel()
	if id := NewID(""); !regexp.MustCompile(`^_[0-9a-f]{12}$`).MatchString(id) {
		t.Errorf("NewID(\"\") = %q", id)
	}
}
