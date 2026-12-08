package lidl

import (
	"time"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

// Cents exposes cents for tests.
func Cents(value any) (int, bool) { return cents(value) }

// CleanText exposes cleanText for tests.
func CleanText(markup string) *string { return cleanText(markup) }

// Percent exposes percent for tests.
func Percent(text string) (int, bool) { return percent(&text) }

// FormatCoordinate exposes formatCoordinate for tests.
func FormatCoordinate(value float64) string { return formatCoordinate(value) }

// DecodeEntities exposes decodeEntities for tests.
func DecodeEntities(text string) string { return decodeEntities(text) }

// LooksLikeChallenge exposes looksLikeChallenge for tests.
func LooksLikeChallenge(markup string) bool { return looksLikeChallenge(markup) }

// AmsterdamDay exposes amsterdamDay for tests.
func AmsterdamDay(instant time.Time) time.Time { return amsterdamDay(instant) }

// WeekSlug exposes weekSlug for tests.
func WeekSlug(week, year int, padded bool) string { return weekSlug(week, year, padded) }

// JSONLDObjects exposes the JSON-LD extraction for tests, returning the compact @type values.
func JSONLDTypes(markup string) []string {
	objects := jsonLDObjects(markup)
	types := make([]string, 0, len(objects))

	for _, object := range objects {
		text, _ := object.Get("@type").(string)
		types = append(types, text)
	}

	return types
}

// GridData exposes gridData for tests.
func GridData(markup string) []string { return gridData(markup) }

// PageTitle exposes pageTitle for tests.
func PageTitle(markup string) *string { return pageTitle(markup) }

// ParseJSONValue exposes the generic decoder for fuzzing.
func ParseJSONValue(src string) (any, error) { return jsontree.Parse(src, jsontree.MaxDepth) }

// PercentEncode exposes percentEncode for tests.
func PercentEncode(value string) string { return percentEncode(value) }

// UnescapeLineSeparators exposes unescapeLineSeparators for tests.
func UnescapeLineSeparators(encoded []byte) []byte { return unescapeLineSeparators(encoded) }
