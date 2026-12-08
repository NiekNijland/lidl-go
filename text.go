package lidl

import (
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

const (
	canonicalOrigin  = "https://www.lidl.nl"
	maxCents         = 1e12
	maxEntityLength  = 34
	centsPerEuro     = 100
	coordinateScale  = 1e6
	maxHexOrDecimal  = 0x10FFFF
	nonCharacterMask = 0xFFFF
	roundingHalf     = 0.5
	firstPrivateUse  = 0xE000
)

var (
	numericStringPattern = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	tagPattern           = regexp.MustCompile(`<[^>]*>`)
	whitespacePattern    = regexp.MustCompile(`[\x{0009}-\x{000D}\x{0020}\x{0085}\x{00A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}]+`)
	percentPattern       = regexp.MustCompile(`(\d{1,3}) ?%`)
)

// phpRound rounds half away from zero the way PHP's round() does for whole numbers.
func phpRound(value float64) float64 {
	if value >= 0 {
		return math.Floor(value + roundingHalf)
	}

	return math.Ceil(value - roundingHalf)
}

// numberValue reads a JSON number (or a numeric string when allowString is set) as a float64.
func numberValue(value any, allowString bool) (float64, bool) {
	switch typed := value.(type) {
	case int64:
		return float64(typed), true
	case jsontree.Number:
		return typed.Float64()
	case string:
		if !allowString || !numericStringPattern.MatchString(typed) {
			return 0, false
		}

		parsed, err := strconv.ParseFloat(typed, 64)

		return parsed, err == nil
	default:
		return 0, false
	}
}

// cents converts euros (a JSON number or a numeric string) to whole cents, rounded half away from
// zero. It reports false when the value is absent, negative, not finite or not numeric.
func cents(value any) (int, bool) {
	euros, ok := numberValue(value, true)
	if !ok || math.IsInf(euros, 0) || math.IsNaN(euros) || euros < 0 || euros > maxCents {
		return 0, false
	}

	return int(phpRound(euros * centsPerEuro)), true
}

func optionalCents(value any) *int {
	if amount, ok := cents(value); ok {
		return &amount
	}

	return nil
}

// absoluteURL returns https://www.lidl.nl plus a path starting with "/"; https:// URLs are kept;
// anything else is nil.
func absoluteURL(value any) *string {
	text, ok := value.(string)
	if !ok {
		return nil
	}

	switch {
	case strings.HasPrefix(text, "/"):
		full := canonicalOrigin + text

		return &full
	case strings.HasPrefix(text, "https://"):
		return &text
	default:
		return nil
	}
}

// cleanText strips tags (each becomes one space), decodes HTML entities, collapses whitespace and
// trims. It returns nil when nothing is left.
func cleanText(markup string) *string {
	text := tagPattern.ReplaceAllString(strings.ToValidUTF8(markup, "?"), " ")
	text = decodeEntities(text)
	text = strings.Trim(whitespacePattern.ReplaceAllString(text, " "), " \t\n\r\x00\x0b")

	if text == "" {
		return nil
	}

	return &text
}

func optionalCleanText(value any) *string {
	if text, ok := value.(string); ok {
		return cleanText(text)
	}

	return nil
}

// percent returns the first "NN%" (one to three digits, an optional space before the sign).
func percent(text *string) (int, bool) {
	if text == nil {
		return 0, false
	}

	match := percentPattern.FindStringSubmatch(*text)
	if match == nil {
		return 0, false
	}

	value, err := strconv.Atoi(match[1])

	return value, err == nil
}

// formatCoordinate formats a coordinate for a query string: "." separator, at most six decimals,
// no trailing zeros.
func formatCoordinate(value float64) string {
	text := strconv.FormatFloat(phpRound(value*coordinateScale)/coordinateScale, 'f', 6, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")

	if text == "-0" {
		return "0"
	}

	return text
}

// decodeEntities decodes character references that end in a semicolon, like PHP's
// html_entity_decode with HTML 5 entities. Unknown names and invalid numbers stay as written.
func decodeEntities(text string) string {
	if !strings.Contains(text, "&") {
		return text
	}

	var out strings.Builder

	for index := 0; index < len(text); {
		if text[index] != '&' {
			out.WriteByte(text[index])
			index++

			continue
		}

		end := strings.IndexByte(text[index:], ';')
		if end < 0 || end > maxEntityLength {
			out.WriteByte('&')
			index++

			continue
		}

		decoded, ok := decodeEntity(text[index+1 : index+end])
		if !ok {
			out.WriteByte('&')
			index++

			continue
		}

		out.WriteString(decoded)
		index += end + 1
	}

	return out.String()
}

func decodeEntity(body string) (string, bool) {
	switch {
	case body == "":
		return "", false
	case body[0] == '#':
		return decodeNumericEntity(body[1:])
	case !isAlphanumeric(body):
		return "", false
	}

	reference := "&" + body + ";"
	decoded := html.UnescapeString(reference)

	// A longer name that only starts with a legacy entity decodes to more than one character.
	if decoded == reference || utf8.RuneCountInString(decoded) > 2 {
		return "", false
	}

	return decoded, true
}

func decodeNumericEntity(digits string) (string, bool) {
	base := 10

	if digits != "" && (digits[0] == 'x' || digits[0] == 'X') {
		base = 16
		digits = digits[1:]
	}

	if digits == "" || strings.ContainsAny(digits, "+-_") {
		return "", false
	}

	code, err := strconv.ParseUint(digits, base, 32)
	if err != nil || code > maxHexOrDecimal || !allowedCodePoint(code) {
		return "", false
	}

	return string(rune(code)), true
}

// allowedCodePoint is PHP's rule for numeric entities in HTML 5 documents.
func allowedCodePoint(code uint64) bool {
	switch {
	case code >= 0x20 && code <= 0x7E:
		return true
	case code >= 0x09 && code <= 0x0C && code != 0x0B:
		return true
	case code >= 0xA0 && code <= 0xD7FF:
		return true
	case code < firstPrivateUse:
		return false
	}

	return code&nonCharacterMask < 0xFFFE && (code < 0xFDD0 || code > 0xFDEF)
}

func isAlphanumeric(text string) bool {
	for index := range len(text) {
		char := text[index]
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && (char < '0' || char > '9') {
			return false
		}
	}

	return true
}
