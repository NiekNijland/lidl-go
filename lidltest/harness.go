package lidltest

import (
	"net/http"
	"strconv"

	lidl "github.com/NiekNijland/lidl-go"
)

// FakeStoresAPIKey is the store API key of a Harness. Pass lidl.WithStoresAPIKey("") to test key
// discovery.
const FakeStoresAPIKey = "test-key-000000000000000000000000"

// Paths of the fake endpoints, for FakeTransport.On.
const (
	LeafletPath  = "/v4/flyer"
	StoresPath   = "/odj/stores-api/v2/myapi/stores-frontend/stores"
	GeocoderPath = "/bzk/locatieserver/search/v3_1/free"
)

// Harness is a real lidl.Client wired to fakes.
type Harness struct {
	// Client is the client under test.
	Client *lidl.Client
	// Transport replays the scripted replies.
	Transport *FakeTransport
	// Clock records the sleeps.
	Clock *FakeClock
}

// TB is the part of testing.TB that NewHarness needs, so examples can use a harness too.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

// NewHarness builds a client with a FakeTransport, a FakeClock and the fake store API key. Extra
// options are applied last and can replace any of them.
func NewHarness(tb TB, opts ...lidl.Option) *Harness {
	tb.Helper()

	harness := &Harness{Transport: NewFakeTransport(), Clock: NewFakeClock()}

	base := []lidl.Option{
		lidl.WithTransport(harness.Transport),
		lidl.WithClock(harness.Clock),
		lidl.WithStoresAPIKey(FakeStoresAPIKey),
	}

	client, err := lidl.New(append(base, opts...)...)
	if err != nil {
		tb.Fatalf("building client: %v", err)
	}

	harness.Client = client

	return harness
}

// SeedLeaflet scripts a leaflet API answer carrying a flyer (see Flyer).
func (h *Harness) SeedLeaflet(flyer map[string]any) *Harness {
	h.Transport.On(LeafletPath, JSON(http.StatusOK, jsonText(map[string]any{"success": true, "message": "Requested Flyer found.", "flyer": flyer})))

	return h
}

// SeedMissingLeaflet scripts the leaflet API's answer for an unknown folder (HTTP 404).
func (h *Harness) SeedMissingLeaflet() *Harness {
	h.Transport.On(LeafletPath, JSON(http.StatusNotFound, `{"success":false,"message":"There is no data for given filters."}`))

	return h
}

// SeedStores scripts a stores API answer carrying raw items (see StoreItem).
func (h *Harness) SeedStores(items ...map[string]any) *Harness {
	if items == nil {
		items = []map[string]any{}
	}

	h.Transport.On(StoresPath, JSON(http.StatusOK, jsonText(map[string]any{"meta": map[string]any{"total": len(items)}, "items": items})))

	return h
}

// SeedGeocode scripts the geocoder's answer for a postal code lookup.
func (h *Harness) SeedGeocode(latitude, longitude float64) *Harness {
	point := "POINT(" + strconv.FormatFloat(longitude, 'f', -1, 64) + " " + strconv.FormatFloat(latitude, 'f', -1, 64) + ")"
	body := map[string]any{"response": map[string]any{"docs": []any{map[string]any{"type": "postcode", "centroide_ll": point}}}}
	h.Transport.On(GeocoderPath, JSON(http.StatusOK, jsonText(body)))

	return h
}

// SeedPage scripts the next website page (category, product or store page; see CategoryPage,
// ProductPage and StorePage).
func (h *Harness) SeedPage(markup string) *Harness {
	h.Transport.Queue(HTML(http.StatusOK, markup))

	return h
}
