package usage

import "encoding/json"

// lenient decodes a JSON value of type T. Any other JSON value, null
// included, leaves ok false and value zero instead of failing: one odd field
// in an undocumented format must not discard everything around it.
type lenient[T any] struct {
	value T
	ok    bool
}

func (l *lenient[T]) UnmarshalJSON(b []byte) error {
	*l = lenient[T]{}
	var v *T // stays nil for null
	if err := json.Unmarshal(b, &v); err == nil && v != nil {
		l.value, l.ok = *v, true
	}
	return nil
}
