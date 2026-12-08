package lidl

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

const maxSafeInteger = 1e15

var integerStringPattern = regexp.MustCompile(`^-?\d{1,15}$`)

// Number is a JSON number exactly as the upstream wrote it: 3.9 stays 3.9, 4 stays 4 and 100.0 stays
// 100.0. Use Float64 or Int64 to read it.
type Number string

// Float64 parses the number.
func (n Number) Float64() (float64, error) {
	value, err := strconv.ParseFloat(string(n), 64)
	if err != nil {
		return 0, fmt.Errorf("parsing number %q: %w", string(n), err)
	}

	return value, nil
}

// Int64 parses the number when it is a whole number.
func (n Number) Int64() (int64, error) {
	value, err := strconv.ParseInt(string(n), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parsing number %q: %w", string(n), err)
	}

	return value, nil
}

// String returns the literal.
func (n Number) String() string {
	return string(n)
}

// MarshalJSON writes the literal as it is.
func (n Number) MarshalJSON() ([]byte, error) {
	if _, err := strconv.ParseFloat(string(n), 64); err != nil || !json.Valid([]byte(n)) {
		return nil, fmt.Errorf("encoding number %q: %w", string(n), strconv.ErrSyntax)
	}

	return []byte(n), nil
}

// asObject accepts an object, or an empty array like PHP does for an empty JSON collection.
func asObject(value any) (*jsontree.Object, error) {
	switch typed := value.(type) {
	case *jsontree.Object:
		return typed, nil
	case []any:
		if len(typed) == 0 {
			return jsontree.NewObject(), nil
		}
	}

	return nil, malformed()
}

func asObjects(value any) ([]*jsontree.Object, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, malformed()
	}

	objects := make([]*jsontree.Object, 0, len(list))

	for _, item := range list {
		object, err := asObject(item)
		if err != nil {
			return nil, err
		}

		objects = append(objects, object)
	}

	return objects, nil
}

// optionalObjects is asObjects for optional keys: absent or null means an empty list.
func optionalObjects(value any) ([]*jsontree.Object, error) {
	if value == nil {
		return []*jsontree.Object{}, nil
	}

	return asObjects(value)
}

// section reads an optional nested object strictly: absent or null is empty, anything else must be an object.
func section(parent *jsontree.Object, key string) (*jsontree.Object, error) {
	value := parent.Get(key)
	if value == nil {
		return jsontree.NewObject(), nil
	}

	return asObject(value)
}

// lenientObject returns the value when it is an object and an empty object for anything else.
func lenientObject(value any) *jsontree.Object {
	if object, ok := value.(*jsontree.Object); ok {
		return object
	}

	return jsontree.NewObject()
}

func requiredString(value any) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", malformed()
	}

	return text, nil
}

func optionalString(value any) *string {
	if text, ok := value.(string); ok {
		return &text
	}

	return nil
}

// requiredInt reads an integer of at least minimum.
func requiredInt(value any, minimum int64) (int, error) {
	number, ok := value.(int64)
	if !ok || number < minimum || number > math.MaxInt32*math.MaxInt32 {
		return 0, malformed()
	}

	return int(number), nil
}

// integerValue reads an integer, a digit-only string or an integral float.
func integerValue(value any) (int, bool) {
	switch typed := value.(type) {
	case int64:
		return int(typed), true
	case string:
		if !integerStringPattern.MatchString(typed) {
			return 0, false
		}

		parsed, err := strconv.Atoi(typed)

		return parsed, err == nil
	case jsontree.Number:
		parsed, ok := typed.Float64()
		if !ok || math.Floor(parsed) != parsed || math.Abs(parsed) >= maxSafeInteger {
			return 0, false
		}

		return int(parsed), true
	default:
		return 0, false
	}
}

func optionalInteger(value any) *int {
	if parsed, ok := integerValue(value); ok {
		return &parsed
	}

	return nil
}

// optionalNumber reads a finite number the way the upstream wrote it.
func optionalNumber(value any) *Number {
	switch typed := value.(type) {
	case int64:
		number := Number(strconv.FormatInt(typed, 10))

		return &number
	case jsontree.Number:
		number := Number(typed)

		return &number
	default:
		return nil
	}
}

func optionalBool(value any) *bool {
	if flag, ok := value.(bool); ok {
		return &flag
	}

	return nil
}
