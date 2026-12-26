// Package models holds the Athletic module's persisted document types.
package models

import (
	"bytes"
	"encoding/json"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsontype"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// StringOrNumber holds a value the UI may send as a JSON number OR string.
// Personal-record values like "+15kg × 8" must survive verbatim, while plain
// numbers stay numeric. Exactly one of num/str is meaningful (isStr selects).
type StringOrNumber struct {
	num   float64
	str   string
	isStr bool
}

func NumberValue(f float64) StringOrNumber { return StringOrNumber{num: f} }
func StringValue(s string) StringOrNumber  { return StringOrNumber{str: s, isStr: true} }

func (v StringOrNumber) IsZero() bool { return !v.isStr && v.num == 0 && v.str == "" }

func (v StringOrNumber) MarshalJSON() ([]byte, error) {
	if v.isStr {
		return json.Marshal(v.str)
	}
	return json.Marshal(v.num)
}

func (v *StringOrNumber) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		v.str, v.isStr = s, true
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("value must be a number or string: %w", errs.ErrInvalidInput)
	}
	v.num, v.isStr = f, false
	return nil
}

// MarshalBSONValue / UnmarshalBSONValue persist the scalar directly (string or
// double). Without these, mongo-driver sees no exported fields and stores an
// empty document, losing the value.
func (v StringOrNumber) MarshalBSONValue() (bsontype.Type, []byte, error) {
	if v.isStr {
		return bson.MarshalValue(v.str)
	}
	return bson.MarshalValue(v.num)
}

func (v *StringOrNumber) UnmarshalBSONValue(t bsontype.Type, data []byte) error {
	rv := bson.RawValue{Type: t, Value: data}
	if t == bsontype.String {
		var s string
		if err := rv.Unmarshal(&s); err != nil {
			return err
		}
		v.str, v.isStr = s, true
		return nil
	}
	var f float64
	if err := rv.Unmarshal(&f); err != nil {
		return err
	}
	v.num, v.isStr = f, false
	return nil
}
