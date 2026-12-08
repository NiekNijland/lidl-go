package lidl

import (
	"context"
	"math"
	"regexp"
	"strconv"
)

var pointPattern = regexp.MustCompile(`^POINT\((-?\d+(?:\.\d+)?) (-?\d+(?:\.\d+)?)\)$`)

// Coordinates is a WGS 84 position in degrees. It encodes as {"latitude": ..., "longitude": ...}.
type Coordinates struct {
	Latitude  float64
	Longitude float64
}

// MarshalJSON writes the coordinates with the shortest round-trip digits and a ".0" for whole numbers.
func (c Coordinates) MarshalJSON() ([]byte, error) {
	if math.IsNaN(c.Latitude) || math.IsInf(c.Latitude, 0) || math.IsNaN(c.Longitude) || math.IsInf(c.Longitude, 0) {
		return nil, invalidArgument("The coordinates must be finite.")
	}

	return []byte(`{"latitude":` + writeFloat(c.Latitude) + `,"longitude":` + writeFloat(c.Longitude) + `}`), nil
}

// Geocoder turns a normalised Dutch postal code (for example "1012JS") into coordinates.
type Geocoder interface {
	// Locate resolves the postal code. It returns an Error with ReasonNotFound when it is unknown.
	Locate(ctx context.Context, postalCode string) (Coordinates, error)
}

// pdokGeocoder resolves postal codes with PDOK Locatieserver, the open Dutch government geocoder.
// The postal code only travels in the request URL and is never logged or put in an error.
type pdokGeocoder struct {
	http *exchanger
	base string
}

func (g pdokGeocoder) Locate(ctx context.Context, postalCode string) (Coordinates, error) {
	query := buildQuery(
		queryParam{"q", postalCode},
		queryParam{"rows", "1"},
		queryParam{"fq", "type:postcode"},
		queryParam{"fl", "weergavenaam,centroide_ll,type"},
	)

	body, err := g.http.getJSON(ctx, g.base+"/bzk/locatieserver/search/v3_1/free?"+query)
	if err != nil {
		return Coordinates{}, err
	}

	response := body.Get("response")
	if response == nil {
		return Coordinates{}, malformed()
	}

	container, err := asObject(response)
	if err != nil {
		return Coordinates{}, err
	}

	docs, ok := container.Get("docs").([]any)
	if !ok {
		return Coordinates{}, malformed()
	}

	return pointOfFirstDoc(docs)
}

func pointOfFirstDoc(docs []any) (Coordinates, error) {
	var point any

	if len(docs) > 0 {
		doc, err := asObject(docs[0])
		if err != nil {
			return Coordinates{}, err
		}

		point = doc.Get("centroide_ll")
	}

	return parsePoint(point)
}

func parsePoint(point any) (Coordinates, error) {
	text, ok := point.(string)
	if !ok {
		return Coordinates{}, postalCodeNotFound()
	}

	match := pointPattern.FindStringSubmatch(text)
	if match == nil {
		return Coordinates{}, postalCodeNotFound()
	}

	longitude, lonErr := strconv.ParseFloat(match[1], 64)
	latitude, latErr := strconv.ParseFloat(match[2], 64)

	if lonErr != nil || latErr != nil || validateLatitude(latitude) != nil || validateLongitude(longitude) != nil {
		return Coordinates{}, postalCodeNotFound()
	}

	return Coordinates{Latitude: latitude, Longitude: longitude}, nil
}

func postalCodeNotFound() *Error {
	return notFound("Postal code not found.", 0)
}
