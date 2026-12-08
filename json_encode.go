package lidl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const unicodeEscapeLength = 6

// CanonicalJSON encodes a value as the canonical JSON of the golden files: two-space indent, UTF-8,
// nothing escaped beyond what the JSON grammar requires (no \/, no \uXXXX for HTML characters or for
// U+2028 and U+2029), numbers in the form the upstream wrote them and a trailing newline. Values of
// this package encode with their keys in declaration order.
func CanonicalJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encoding canonical JSON: %w", err)
	}

	return unescapeLineSeparators(buffer.Bytes()), nil
}

// unescapeLineSeparators replaces the \u2028 and \u2029 escapes that encoding/json always writes
// with the characters themselves. Escaped backslashes are skipped so that a literal \\u2028 in the
// data survives.
func unescapeLineSeparators(encoded []byte) []byte {
	out := make([]byte, 0, len(encoded))

	for index := 0; index < len(encoded); {
		if encoded[index] != '\\' {
			out = append(out, encoded[index])
			index++

			continue
		}

		if separator, ok := lineSeparatorAt(encoded, index); ok {
			out = append(out, separator...)
			index += unicodeEscapeLength

			continue
		}

		out = append(out, encoded[index])

		if index+1 < len(encoded) {
			out = append(out, encoded[index+1])
		}

		index += 2
	}

	return out
}

func lineSeparatorAt(encoded []byte, index int) (string, bool) {
	if index+unicodeEscapeLength > len(encoded) {
		return "", false
	}

	switch string(encoded[index : index+unicodeEscapeLength]) {
	case "\\u2028":
		return "\u2028", true
	case "\\u2029":
		return "\u2029", true
	default:
		return "", false
	}
}

// writeFloat formats a float the way PHP's json_encode does: shortest round-trip digits and a
// ".0" for whole numbers.
func writeFloat(value float64) string {
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if !strings.ContainsRune(text, '.') {
		text += ".0"
	}

	return text
}
