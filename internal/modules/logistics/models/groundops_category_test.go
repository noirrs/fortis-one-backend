package models

import "testing"

// Categories are operator-defined and open-ended (added/removed freely). The
// only rule: stored uppercase + trimmed, so "first-call" and "FIRST-CALL" are
// the same bucket.
func TestNormalizeCategory(t *testing.T) {
	cases := map[string]string{
		"first-call": "FIRST-CALL",
		"  admin ":   "ADMIN",
		"Errand":     "ERRAND",
		"laundry":    "LAUNDRY",
		"":           "",
		"   ":        "",
	}
	for in, want := range cases {
		if got := NormalizeCategory(in); got != want {
			t.Errorf("NormalizeCategory(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidCategory_AnyNonEmpty(t *testing.T) {
	for _, c := range []string{"FIRST-CALL", "ADMIN", "LAUNDRY", "ANYTHING", "X"} {
		if !ValidCategory(c) {
			t.Errorf("ValidCategory(%q) should be true (open-ended)", c)
		}
	}
	for _, c := range []string{"", "   "} {
		if ValidCategory(c) {
			t.Errorf("ValidCategory(%q) should be false (empty)", c)
		}
	}
}
