package domain

import "encoding/json"

// Optional distinguishes "field absent" from "field present" in a PATCH body.
//
// A plain pointer cannot: `{"description": null}` (clear it) and `{}` (leave
// it alone) both decode to nil. Optional[*string] carries both facts — Set says
// the client sent the field, Value says what it sent, including null.
type Optional[T any] struct {
	Set   bool
	Value T
}

func Some[T any](v T) Optional[T] { return Optional[T]{Set: true, Value: v} }

func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Value)
}
