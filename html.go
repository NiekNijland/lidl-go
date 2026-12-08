package lidl

import (
	"regexp"
	"strings"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

var (
	jsonLDPattern   = regexp.MustCompile(`(?is)<script\b[^>]*\btype\s*=\s*["']application/ld\+json["'][^>]*>(.*?)</script>`)
	gridDataPattern = regexp.MustCompile(`data-grid-data="([^"]*)"`)
	h1Pattern       = regexp.MustCompile(`(?is)<h1\b[^>]*>(.*?)</h1>`)
	titlePattern    = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
)

// jsonLDObjects returns the decoded objects of every application/ld+json script, in document order.
// Scripts that do not parse to a non-empty object are skipped.
func jsonLDObjects(markup string) []*jsontree.Object {
	var objects []*jsontree.Object

	for _, match := range jsonLDPattern.FindAllStringSubmatch(markup, -1) {
		decoded, err := jsontree.Parse(match[1], jsontree.MaxDepth)
		if err != nil {
			continue
		}

		if object, ok := decoded.(*jsontree.Object); ok && object.Len() > 0 {
			objects = append(objects, object)
		}
	}

	return objects
}

// firstJSONLDOfType returns the first JSON-LD object with the given @type, nil when there is none.
func firstJSONLDOfType(markup, typeName string) *jsontree.Object {
	for _, object := range jsonLDObjects(markup) {
		if text, ok := object.Get("@type").(string); ok && text == typeName {
			return object
		}
	}

	return nil
}

// gridData returns the entity-decoded values of every data-grid-data attribute, in document order.
func gridData(markup string) []string {
	matches := gridDataPattern.FindAllStringSubmatch(markup, -1)
	values := make([]string, 0, len(matches))

	for _, match := range matches {
		values = append(values, decodeEntities(match[1]))
	}

	return values
}

// pageTitle returns the cleaned first <h1>, else the cleaned <title>.
func pageTitle(markup string) *string {
	for _, pattern := range []*regexp.Regexp{h1Pattern, titlePattern} {
		if match := pattern.FindStringSubmatch(markup); match != nil {
			if title := cleanText(match[1]); title != nil {
				return title
			}
		}
	}

	return nil
}

func hasPrefixHTTPS(value string) bool {
	return strings.HasPrefix(value, "https://")
}
