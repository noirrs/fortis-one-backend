package models

import "testing"

// preworkout is a distinct supplement timing (e.g. beta-alanine), not a synonym
// for postworkout. ValidTiming must accept it.
func TestValidTiming_Preworkout(t *testing.T) {
	for _, timing := range []string{"morning", "midday", "evening", "preworkout", "postworkout"} {
		if !ValidTiming(timing) {
			t.Errorf("%q should be a valid timing", timing)
		}
	}
	if ValidTiming("noon") {
		t.Error(`"noon" must remain invalid`)
	}
}
