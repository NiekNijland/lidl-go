// Package jsontree decodes JSON into generic values that keep the order of object keys and the
// literal form of numbers, which the canonical output of the lidl package depends on.
package jsontree

import "strconv"

// Number is a JSON number literal exactly as it was written. Integers that fit in an int64 are
// decoded as int64 instead.
type Number string

// Float64 parses the literal.
func (n Number) Float64() (float64, bool) {
	value, err := strconv.ParseFloat(string(n), 64)

	return value, err == nil
}

// Object is a JSON object that remembers the order of its keys.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject creates an empty Object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// Set stores a value. Setting an existing key replaces the value and keeps its position.
func (o *Object) Set(key string, value any) {
	if _, exists := o.values[key]; !exists {
		o.keys = append(o.keys, key)
	}

	o.values[key] = value
}

// Get returns the value of a key, nil when the key is absent or null.
func (o *Object) Get(key string) any {
	if o == nil {
		return nil
	}

	return o.values[key]
}

// Keys returns the keys in document order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}

	return append([]string(nil), o.keys...)
}

// Len returns the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}

	return len(o.keys)
}
