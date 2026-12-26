package domain

import "testing"

func TestModuleValid(t *testing.T) {
	valid := []Module{ModuleAthletic, ModuleLogistics, ModuleAcademia, ModuleCareer}
	for _, m := range valid {
		if !m.Valid() {
			t.Errorf("Module %q should be valid", m)
		}
	}
	if Module("general").Valid() {
		t.Error(`Module "general" must NOT be valid — there is no 5th module`)
	}
	if Module("").Valid() {
		t.Error("empty Module must be invalid")
	}
}

func TestPriorityValid(t *testing.T) {
	for _, p := range []Priority{PriorityLow, PriorityMedium, PriorityHigh, PriorityUrgent} {
		if !p.Valid() {
			t.Errorf("Priority %q should be valid", p)
		}
	}
	if Priority("critical").Valid() {
		t.Error(`Priority "critical" must be invalid`)
	}
}

func TestStatusValid(t *testing.T) {
	for _, s := range []Status{StatusPending, StatusDone, StatusSkipped} {
		if !s.Valid() {
			t.Errorf("Status %q should be valid", s)
		}
	}
	if Status("archived").Valid() {
		t.Error(`Status "archived" must be invalid`)
	}
}
