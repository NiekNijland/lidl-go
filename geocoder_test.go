package lidl_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

type fixedGeocoder struct {
	err error
}

func (g fixedGeocoder) Locate(context.Context, string) (lidl.Coordinates, error) {
	if g.err != nil {
		return lidl.Coordinates{}, g.err
	}

	return lidl.Coordinates{Latitude: 52, Longitude: 4}, nil
}

func geocode(h *lidltest.Harness, postalCode string) ([]lidl.Store, error) {
	return h.Client.Stores().ByPostalCode(context.Background(), postalCode)
}

func geocodeBody(point string) lidltest.Reply {
	return lidltest.JSON(200, `{"response":{"docs":[{"type":"postcode","centroide_ll":"`+point+`"}]}}`)
}

func TestPostalCodesAreNormalisedGeocodedAndSearched(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedGeocode(52.372, 4.89).SeedStores(lidltest.StoreItem("NL00135", "Amsterdam"))

	stores, err := geocode(h, "1012 js")

	mustNoError(t, err)
	equal(t, len(stores), 1)
	equal(t, h.Transport.URLs()[0],
		"https://api.pdok.nl/bzk/locatieserver/search/v3_1/free?q=1012JS&rows=1&fq=type%3Apostcode&fl=weergavenaam%2Ccentroide_ll%2Ctype")
	equal(t, h.Transport.Requests()[0].Header("x-apikey"), "")
	equal(t, h.Transport.Requests()[1].Query().Get("nearby"), "52.372,4.89:5")
	equal(t, h.Transport.Requests()[1].Header("x-apikey"), lidltest.FakeStoresAPIKey)
	sleeps(t, h, ms(500)...)
}

func TestPostalCodesAcceptNoSpaceAndUpperCase(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"1012JS", "1012 JS", "1012js", "9999 zz"} {
		h := newHarness(t)
		h.SeedGeocode(52, 4).SeedStores()

		_, err := geocode(h, code)

		mustNoError(t, err)
	}
}

func TestInvalidPostalCodesAreRejectedBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"", "0123 AB", "123 AB", "1012  JS", "1012 J", "1012 JSS", "1012-JS", " 1012 JS", "1012 JS ", "1012\nJS", "abcd ef"} {
		h := newHarness(t)

		_, err := geocode(h, code)

		apiErr := expectReason(t, err, lidl.ReasonInvalidArgument)
		equal(t, apiErr.Message, "Supply a Dutch postal code such as 1012 JS.")
		equal(t, len(h.Transport.Requests()), 0)
	}
}

func TestPostalCodeSearchValidatesTheOptionsBeforeGeocoding(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	_, err := h.Client.Stores().ByPostalCode(context.Background(), "1012 JS", lidl.RadiusKm(0))

	equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "The radius must be between 1 and 50.")
	equal(t, len(h.Transport.Requests()), 0)
}

func TestAnUnknownPostalCodeIsNotFound(t *testing.T) {
	t.Parallel()

	for name, reply := range map[string]lidltest.Reply{
		"no docs":          lidltest.JSON(200, `{"response":{"docs":[]}}`),
		"no point":         lidltest.JSON(200, `{"response":{"docs":[{"type":"postcode"}]}}`),
		"null point":       lidltest.JSON(200, `{"response":{"docs":[{"centroide_ll":null}]}}`),
		"numeric point":    lidltest.JSON(200, `{"response":{"docs":[{"centroide_ll":5}]}}`),
		"bad point":        geocodeBody("POINT(4.9)"),
		"padded point":     geocodeBody(" POINT(4.9 52.3)"),
		"trailing newline": geocodeBody(`POINT(4.9 52.3)\n`),
		"exponent":         geocodeBody("POINT(4e0 52.3)"),
		"plus sign":        geocodeBody("POINT(+4.9 52.3)"),
		"latitude range":   geocodeBody("POINT(4.9 91.0)"),
		"longitude range":  geocodeBody("POINT(181.0 52.3)"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.On(lidltest.GeocoderPath, reply)

			_, err := geocode(h, "1012 JS")

			apiErr := expectReason(t, err, lidl.ReasonNotFound)
			equal(t, apiErr.Message, "Postal code not found.")
			equal(t, apiErr.Status, 0)
			equal(t, len(h.Transport.Requests()), 1)
		})
	}
}

func TestAGeocoderAnswerWithAnotherShapeIsInvalid(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		`{}`, `{"response":null}`, `{"response":5}`, `{"response":{}}`, `{"response":{"docs":5}}`,
		`{"response":{"docs":{"a":1}}}`, `{"response":{"docs":[5]}}`, `{"response":{"docs":["x"]}}`,
	} {
		h := newHarness(t)
		h.Transport.On(lidltest.GeocoderPath, lidltest.JSON(200, body))

		_, err := geocode(h, "1012 JS")

		requireReason(t, err, lidl.ReasonInvalidResponse)
	}
}

func TestGeocoderFailuresKeepTheirReason(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(1))
	h.Transport.On(lidltest.GeocoderPath, lidltest.Respond(lidl.NewResponse(500, "")))

	_, err := geocode(h, "1012 JS")

	requireReason(t, err, lidl.ReasonUpstream)
}

func TestACustomGeocoderReplacesPDOK(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithGeocoder(fixedGeocoder{}))
	h.SeedStores()

	_, err := geocode(h, "1012 JS")

	mustNoError(t, err)
	equal(t, len(h.Transport.RequestsTo(lidltest.GeocoderPath)), 0)
	equal(t, h.Transport.Requests()[0].Query().Get("nearby"), "52,4:5")

	failing := newHarness(t, lidl.WithGeocoder(fixedGeocoder{err: errors.New("custom failure")}))

	_, err = geocode(failing, "1012 JS")

	if err == nil || err.Error() != "custom failure" {
		t.Fatalf("expected the custom error, got %v", err)
	}
}

func TestCoordinatesEncodeLikePHP(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(lidl.Coordinates{Latitude: 52, Longitude: 4.9})
	mustNoError(t, err)
	equal(t, string(encoded), `{"latitude":52.0,"longitude":4.9}`)

	encoded, err = json.Marshal(lidl.Coordinates{Latitude: -0.5, Longitude: 5.123456})
	mustNoError(t, err)
	equal(t, string(encoded), `{"latitude":-0.5,"longitude":5.123456}`)

	for _, bad := range []lidl.Coordinates{{Latitude: math.NaN()}, {Longitude: math.Inf(1)}, {Latitude: math.Inf(-1)}, {Longitude: math.NaN()}} {
		_, err = json.Marshal(bad)

		if err == nil {
			t.Fatalf("expected an error for %v", bad)
		}
	}
}
