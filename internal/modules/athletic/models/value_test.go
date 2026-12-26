package models

import (
	"encoding/json"
	"testing"
)

func TestStringOrNumber_RoundTrip(t *testing.T) {
	cases := []struct{ in, want string }{
		{`123`, `123`},
		{`12.5`, `12.5`},
		{`"+15kg × 8"`, `"+15kg × 8"`},
		{`""`, `""`},
	}
	for _, c := range cases {
		var v StringOrNumber
		if err := json.Unmarshal([]byte(c.in), &v); err != nil {
			t.Fatalf("unmarshal %s: %v", c.in, err)
		}
		out, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal %s: %v", c.in, err)
		}
		if string(out) != c.want {
			t.Errorf("round-trip %s: got %s want %s", c.in, out, c.want)
		}
	}
}

func TestStringOrNumber_RejectsObject(t *testing.T) {
	var v StringOrNumber
	if err := json.Unmarshal([]byte(`{"a":1}`), &v); err == nil {
		t.Fatal("want error unmarshaling object into StringOrNumber")
	}
}
