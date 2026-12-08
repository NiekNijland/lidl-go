package lidl

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The path patterns are the URL guard: only these shapes can ever be requested from www.lidl.nl,
// which keeps search, paging, sorting and id= style URLs (disallowed by robots.txt) out of reach.
var (
	categoryPattern    = regexp.MustCompile(`^/h/[a-z0-9-]{1,100}/h\d{5,10}$`)
	productPattern     = regexp.MustCompile(`^/p/[a-z0-9-]{1,150}/p\d{6,12}$`)
	storePagePattern   = regexp.MustCompile(`^/s/nl-NL/winkel/[a-z0-9-]{1,80}/[a-z0-9-]{1,80}/?$`)
	storeIndexPattern  = regexp.MustCompile(`^/s/nl-NL/winkel/$`)
	storeScriptPattern = regexp.MustCompile(`^/s/storesearch-frontend/\d+_\d+_\d+/entry/index\.js$`)
	objectNumberRegexp = regexp.MustCompile(`^NL\d{5}$`)
	slugPattern        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,79}$`)
	postalCodePattern  = regexp.MustCompile(`^[1-9]\d{3} ?[A-Za-z]{2}$`)
)

const (
	storeIndexPath = "/s/nl-NL/winkel/"

	maxLatitude        = 90
	maxLongitude       = 180
	minRadiusKm        = 1
	maxRadiusKm        = 50
	minLimit           = 1
	maxLimit           = 250
	maxCategoryPaths   = 20
	defaultRadiusKm    = 5
	defaultNearbyLimit = 10
)

func validateLatitude(value float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < -maxLatitude || value > maxLatitude {
		return invalidArgument("The latitude must be between -90 and 90.")
	}

	return nil
}

func validateLongitude(value float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < -maxLongitude || value > maxLongitude {
		return invalidArgument("The longitude must be between -180 and 180.")
	}

	return nil
}

func validateRange(value, minimum, maximum int, what string) error {
	if value < minimum || value > maximum {
		return invalidArgument(what + " must be between " + strconv.Itoa(minimum) + " and " + strconv.Itoa(maximum) + ".")
	}

	return nil
}

func validateObjectNumber(value string) error {
	if !objectNumberRegexp.MatchString(value) {
		return invalidArgument("The store object number must look like NL00135.")
	}

	return nil
}

func validateSlug(value string) error {
	if !slugPattern.MatchString(value) {
		return invalidArgument("The folder slug must be 3 to 80 lower-case letters, digits or hyphens.")
	}

	return nil
}

// normalizePostalCode returns a Dutch postal code as "1012JS" (no space, upper case).
func normalizePostalCode(value string) (string, error) {
	if !postalCodePattern.MatchString(value) {
		return "", invalidArgument("Supply a Dutch postal code such as 1012 JS.")
	}

	return strings.ToUpper(strings.ReplaceAll(value, " ", "")), nil
}

func guardedPath(value string, pattern *regexp.Regexp, message string) (string, error) {
	value = strings.TrimPrefix(value, canonicalOrigin)

	if !pattern.MatchString(value) {
		return "", invalidArgument(message)
	}

	return value, nil
}

func categoryPath(value string) (string, error) {
	return guardedPath(value, categoryPattern, "Supply a category path such as /h/groenten-fruit/h10071012.")
}

func productPath(value string) (string, error) {
	return guardedPath(value, productPattern, "Supply a product path such as /p/avocado-ready-to-eat/p11150915.")
}

func storePagePath(value string) (string, error) {
	return guardedPath(value, storePagePattern, "Supply a store page path such as /s/nl-NL/winkel/amsterdam/hemonylaan-25a/.")
}

// categoryPaths validates a distinct list of 1 to 20 category paths. Full lidl.nl URLs are
// normalised to their path.
func categoryPaths(categories []string) ([]string, error) {
	if len(categories) == 0 || len(categories) > maxCategoryPaths {
		return nil, invalidArgument("Supply 1 to 20 category paths.")
	}

	paths := make([]string, 0, len(categories))
	seen := map[string]bool{}
	distinct := true

	for _, category := range categories {
		path, err := categoryPath(category)
		if err != nil {
			return nil, err
		}

		distinct = distinct && !seen[path]
		seen[path] = true

		paths = append(paths, path)
	}

	if !distinct {
		return nil, invalidArgument("Category paths must be distinct.")
	}

	return paths, nil
}
