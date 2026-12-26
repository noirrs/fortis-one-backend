package domain

import "testing"

// in_progress is a real "started, not finished" state used by the ground-ops
// ticket board. It must validate, and must be distinct from the other states.
func TestStatus_InProgress_Valid(t *testing.T) {
	if !StatusInProgress.Valid() {
		t.Fatal("StatusInProgress must be valid")
	}
	if StatusInProgress != "in_progress" {
		t.Fatalf(`StatusInProgress must be "in_progress", got %q`, StatusInProgress)
	}
	for _, s := range []Status{StatusPending, StatusInProgress, StatusDone, StatusSkipped} {
		if !s.Valid() {
			t.Errorf("Status %q should be valid", s)
		}
	}
}
