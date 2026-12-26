package handlers

import "encoding/json"

// Nullable[T] distinguishes the three states a PATCH field can be in, which a
// plain *T cannot: absent (Present=false → leave unchanged), explicit JSON null
// (Present=true, Value=nil → CLEAR the field), and a value (Present=true,
// Value=&v → set it). Used for optional assessment fields the operator must be
// able to reset (score, scoreOutOf, weight, time).
type Nullable[T any] struct {
	Present bool
	Value   *T
}

// UnmarshalJSON runs only when the key is present in the body, so Present
// flips to true exactly then; a null payload leaves Value nil (clear intent).
func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	n.Present = true
	if string(b) == "null" {
		n.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}
