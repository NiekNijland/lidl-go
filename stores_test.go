package lidl_test

import (
	"context"
	"encoding/json"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

const storePage = "/s/nl-NL/winkel/amsterdam/hemonylaan-25a/"

func jsonOf(tb testing.TB, value any) string {
	tb.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		tb.Fatalf("encoding test JSON: %v", err)
	}

	return string(encoded)
}

func respondStores(tb testing.TB, h *lidltest.Harness, body any) {
	tb.Helper()

	h.Transport.On(lidltest.StoresPath, lidltest.JSON(200, jsonOf(tb, body)))
}

func TestNearRequestsTheDocumentedURLWithTheStoreKey(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedStores(lidltest.StoreItem("NL00135", "Amsterdam"))

	stores, err := h.Client.Stores().Near(context.Background(), 52.372, 4.893)

	mustNoError(t, err)
	equal(t, len(stores), 1)
	equal(t, h.Transport.URLs()[0],
		"https://live.api.schwarz/odj/stores-api/v2/myapi/stores-frontend/stores?limit=10&offset=0&country_code=NL&type=STORE&expand=GENERAL_HOURS&nearby=52.372%2C4.893%3A5")

	request := h.Transport.Requests()[0]
	equal(t, request.Header("x-apikey"), lidltest.FakeStoresAPIKey)
	equal(t, request.Header("Accept"), "application/json")
}

func TestNearFormatsCoordinatesRadiusAndLimit(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	h.Transport.Always(lidltest.StoresPath, lidltest.JSON(200, emptyItems))

	_, err := h.Client.Stores().Near(context.Background(), -52.1234567, 4.1, lidl.RadiusKm(50), lidl.Limit(250))
	mustNoError(t, err)
	_, err = h.Client.Stores().Near(context.Background(), 90, -180, lidl.RadiusKm(1), lidl.Limit(1))
	mustNoError(t, err)

	requests := h.Transport.Requests()
	equal(t, requests[0].Query().Get("nearby"), "-52.123457,4.1:50")
	equal(t, requests[0].Query().Get("limit"), "250")
	equal(t, requests[1].Query().Get("nearby"), "90,-180:1")
	equal(t, requests[1].Query().Get("limit"), "1")
}

func TestInvalidNearArgumentsFailBeforeAnyIO(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		latitude  float64
		longitude float64
		options   []lidl.NearbyOption
		message   string
	}{
		{"latitude high", 90.1, 4, nil, "The latitude must be between -90 and 90."},
		{"latitude low", -90.1, 4, nil, "The latitude must be between -90 and 90."},
		{"latitude NaN", nan(), 4, nil, "The latitude must be between -90 and 90."},
		{"longitude high", 52, 180.1, nil, "The longitude must be between -180 and 180."},
		{"longitude low", 52, -180.1, nil, "The longitude must be between -180 and 180."},
		{"radius zero", 52, 4, []lidl.NearbyOption{lidl.RadiusKm(0)}, "The radius must be between 1 and 50."},
		{"radius high", 52, 4, []lidl.NearbyOption{lidl.RadiusKm(51)}, "The radius must be between 1 and 50."},
		{"limit zero", 52, 4, []lidl.NearbyOption{lidl.Limit(0)}, "The limit must be between 1 and 250."},
		{"limit high", 52, 4, []lidl.NearbyOption{lidl.Limit(251)}, "The limit must be between 1 and 250."},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)

			_, err := h.Client.Stores().Near(context.Background(), test.latitude, test.longitude, test.options...)

			equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, test.message)
			equal(t, len(h.Transport.Requests()), 0)
		})
	}
}

func TestGetRequestsOneStoreByObjectNumber(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedStores(lidltest.StoreItem("NL00135", "Amsterdam"))

	store, err := h.Client.Stores().Get(context.Background(), "NL00135")

	mustNoError(t, err)
	equal(t, store.ID, "NL00135")
	equal(t, h.Transport.URLs()[0],
		"https://live.api.schwarz/odj/stores-api/v2/myapi/stores-frontend/stores?limit=1&offset=0&country_code=NL&type=STORE&expand=GENERAL_HOURS&object_number=NL00135")
}

func TestAnUnknownStoreIsNotFoundAndValidationComesFirst(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedStores()

	_, err := h.Client.Stores().Get(context.Background(), "NL00999")

	apiErr := expectReason(t, err, lidl.ReasonNotFound)
	equal(t, apiErr.Message, "Store not found.")
	equal(t, apiErr.Status, 0)

	before := len(h.Transport.Requests())

	for _, value := range []string{"", "nl00135", "NL1235", "NL001355", "NL0013 5", "NL00135\n", " NL00135", "XX00135"} {
		_, err = h.Client.Stores().Get(context.Background(), value)

		equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "The store object number must look like NL00135.")
	}

	equal(t, len(h.Transport.Requests()), before)
}

func TestTheStoresFixtureWithAMissingDistanceMaps(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.StoresPath, lidltest.JSON(200, readFixture(t, "stores-total.json")))

	stores, err := h.Client.Stores().Near(context.Background(), 53.1, 6.1)

	mustNoError(t, err)
	equal(t, stores[0].ID, "NL00103")

	if stores[0].RegularHours != nil || stores[0].DistanceKm != nil {
		t.Fatal("expected null regular hours and distance")
	}

	if len(stores[0].Services) != 4 || stores[0].Services[0] != "eCharger" || stores[0].Services[3] != "bake" {
		t.Fatalf("unexpected services %v", stores[0].Services)
	}

	equal(t, *stores[0].OfferRegion, 1)
}

func TestOptionalStoreFieldsBecomeNullAndEmptyRegularHoursStayAnObject(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	respondStores(t, h, map[string]any{"items": []any{
		map[string]any{
			"objectNumber": "NL00001", "storeName": "X", "distance": "3",
			"address":             map[string]any{"latitude": "north", "longitude": 4, "streetName": 7},
			"generalOpeningHours": map[string]any{"regular": []any{}},
			"marketingData": map[string]any{
				"offerRegion": "x",
				"infoIcons":   []any{map[string]any{"name": "a"}, map[string]any{"name": 5}, map[string]any{"id": 1}},
			},
		},
		map[string]any{"objectNumber": "NL00002", "storeName": "Y", "generalOpeningHours": map[string]any{"regular": map[string]any{"monday": []any{}}}},
	}})

	stores, err := h.Client.Stores().Near(context.Background(), 52, 4)

	mustNoError(t, err)

	first := stores[0]
	if first.Latitude != nil || first.Street != nil || first.DistanceKm != nil || first.OfferRegion != nil {
		t.Fatalf("expected nulls, got %+v", first)
	}

	equal(t, first.Longitude.String(), "4")
	equal(t, len(first.Services), 1)
	equal(t, len(first.OpeningDays), 0)
	contains(t, jsonOf(t, first), `"regularHours":{}`)
	contains(t, jsonOf(t, stores[1]), `"monday":[]`)
	contains(t, jsonOf(t, lidl.Store{ID: "NL00003", Name: "Z", OpeningDays: []lidl.OpeningDay{}, Services: []string{}}), `"regularHours":null`)

	ranges, ok := stores[1].RegularHours.Ranges("monday")
	equal(t, ok, true)
	equal(t, len(ranges), 0)

	_, ok = stores[1].RegularHours.Ranges("tuesday")
	equal(t, ok, false)
}

func TestMalformedStoreDataFailsTheWholeCall(t *testing.T) {
	t.Parallel()

	item := func(extra map[string]any) map[string]any {
		base := map[string]any{"objectNumber": "NL00001", "storeName": "X"}
		for key, value := range extra {
			base[key] = value
		}

		return map[string]any{"items": []any{base}}
	}

	bodies := map[string]any{
		"no items":                  map[string]any{"meta": map[string]any{"total": 0}},
		"items is an object":        map[string]any{"items": map[string]any{"a": []any{}}},
		"items is a string":         map[string]any{"items": "none"},
		"item is not an object":     map[string]any{"items": []any{"NL00001"}},
		"item without number":       map[string]any{"items": []any{map[string]any{"storeName": "X"}}},
		"item without name":         map[string]any{"items": []any{map[string]any{"objectNumber": "NL00001"}}},
		"number wrong type":         map[string]any{"items": []any{map[string]any{"objectNumber": 1, "storeName": "X"}}},
		"address is a string":       item(map[string]any{"address": "here"}),
		"opening items is a string": item(map[string]any{"openingHours": map[string]any{"items": "x"}}),
		"range without to": item(map[string]any{"openingHours": map[string]any{"items": []any{
			map[string]any{"date": "d", "timeRanges": []any{map[string]any{"from": "a"}}},
		}}}),
		"regular is a string":     item(map[string]any{"generalOpeningHours": map[string]any{"regular": "x"}}),
		"regular day is a string": item(map[string]any{"generalOpeningHours": map[string]any{"regular": map[string]any{"monday": "x"}}}),
		"regular range bad":       item(map[string]any{"generalOpeningHours": map[string]any{"regular": map[string]any{"monday": []any{map[string]any{"from": 1, "to": "x"}}}}}),
		"info icons is a string":  item(map[string]any{"marketingData": map[string]any{"infoIcons": "x"}}),
		"status is a string":      item(map[string]any{"status": "open"}),
		"marketing is a list":     item(map[string]any{"marketingData": []any{1}}),
		"general is a number":     item(map[string]any{"generalOpeningHours": 5}),
		"hours is a number":       item(map[string]any{"openingHours": 5}),
	}

	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			respondStores(t, h, body)

			_, err := h.Client.Stores().Near(context.Background(), 52, 4)

			requireReason(t, err, lidl.ReasonInvalidResponse)
		})
	}
}

func TestAnEmptyJSONArrayInPlaceOfAnObjectIsAnEmptyObject(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	respondStores(t, h, map[string]any{"items": []any{map[string]any{"objectNumber": "NL00001", "storeName": "X", "address": []any{}, "status": []any{}}}})

	stores, err := h.Client.Stores().Near(context.Background(), 52, 4)

	mustNoError(t, err)
	equal(t, stores[0].Street == nil, true)
}

func TestNumberLiteralsOfStoresKeepTheirUpstreamForm(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.StoresPath, lidltest.JSON(200,
		`{"items":[{"objectNumber":"NL00001","storeName":"X","distance":2.0,"address":{"latitude":52.10,"longitude":4e0}}]}`))

	stores, err := h.Client.Stores().Near(context.Background(), 52, 4)

	mustNoError(t, err)
	equal(t, stores[0].DistanceKm.String(), "2.0")
	equal(t, stores[0].Latitude.String(), "52.10")
	equal(t, stores[0].Longitude.String(), "4e0")

	encoded, err := lidl.CanonicalJSON(stores[0])
	mustNoError(t, err)
	contains(t, string(encoded), `"distanceKm": 2.0,`)
	contains(t, string(encoded), `"latitude": 52.10,`)
	contains(t, string(encoded), `"longitude": 4e0,`)
}

func TestStoreErrorsNeverContainTheStoreKeyOrURLs(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(1))
	h.Transport.On(lidltest.StoresPath, lidltest.Respond(lidl.NewResponse(503, "secret "+lidltest.FakeStoresAPIKey)))

	_, err := h.Client.Stores().Near(context.Background(), 52.372, 4.893)

	apiErr := expectReason(t, err, lidl.ReasonUpstream)
	notContains(t, apiErr.Error(), lidltest.FakeStoresAPIKey)
	notContains(t, apiErr.Error(), "52.372")
	notContains(t, apiErr.Error(), "https://")
}

func TestPageReadsTheJSONLDOfAStorePageWithoutAKey(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.Transport.Queue(lidltest.HTML(200, readFixture(t, "store-page-amsterdam-hemonylaan-25a.html")))

	page, err := h.Client.Stores().Page(context.Background(), storePage)

	mustNoError(t, err)
	equal(t, page.URL, "https://www.lidl.nl/s/nl-NL/winkel/amsterdam/hemonylaan-25a/")
	equal(t, len(h.Transport.Requests()), 1)
	equal(t, h.Transport.URLs()[0], "https://www.lidl.nl/s/nl-NL/winkel/amsterdam/hemonylaan-25a/")
	equal(t, h.Transport.Requests()[0].Header("x-apikey"), "")
}

func TestPageAcceptsURLsAndPathsWithoutATrailingSlash(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		storePage,
		"/s/nl-NL/winkel/amsterdam/hemonylaan-25a",
		"https://www.lidl.nl/s/nl-NL/winkel/amsterdam/hemonylaan-25a/",
	} {
		h := newHarness(t)
		h.SeedPage(lidltest.StorePage("Amsterdam"))

		page, err := h.Client.Stores().Page(context.Background(), path)

		mustNoError(t, err)
		equal(t, *page.Name, "Amsterdam")
		equal(t, page.URL, "https://www.lidl.nl"+pathOf(path))
	}
}

func pathOf(value string) string {
	const origin = "https://www.lidl.nl"

	if len(value) > len(origin) && value[:len(origin)] == origin {
		return value[len(origin):]
	}

	return value
}

func TestPageRejectsHostilePathsBeforeAnyIO(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for _, path := range []string{
		"/s/nl-NL/winkel/amsterdam/hemonylaan-25a/?x=1", "/s/nl-NL/winkel/", "/user-api/x", "https://evil.example/s/nl-NL/winkel/a/b/", "",
		"/s/nl-NL/winkel/a/b/c/", "/s/nl-NL/winkel/A/b/", "/s/nl-NL/winkel/a/b//", "/s/nl-NL/winkel/a/b/#x", "//www.lidl.nl/s/nl-NL/winkel/a/b/",
		"https://www.lidl.nl.evil.example/s/nl-NL/winkel/a/b/", "/s/nl-NL/winkel/a/b/\n", "/s/nl-NL/winkel/../b/", "/s/nl-NL/winkel/a/b/%2e",
	} {
		_, err := h.Client.Stores().Page(context.Background(), path)

		equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message,
			"Supply a store page path such as /s/nl-NL/winkel/amsterdam/hemonylaan-25a/.")
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestPageWithoutAGroceryStoreObjectMeansTheLayoutChanged(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.JSONLDPage("x", map[string]any{"@type": "Organization", "name": "Lidl"}))

	_, err := h.Client.Stores().Page(context.Background(), storePage)

	equal(t, expectReason(t, err, lidl.ReasonInvalidResponse).Message, "The Lidl page layout changed.")
}

func TestPageTakesTheFirstGroceryStoreAndToleratesSingleObjectsAndMissingParts(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	organization := lidltest.JSONLDPage("a", map[string]any{"@type": "Organization"})
	first := lidltest.JSONLDPage("b", map[string]any{
		"@type":                     "GroceryStore",
		"name":                      "First",
		"hasOfferCatalog":           map[string]any{"itemListElement": map[string]any{"itemOffered": map[string]any{"name": "Bakery"}}},
		"openingHoursSpecification": map[string]any{"dayOfWeek": "Monday", "opens": "08:00", "closes": 5},
		"geo":                       map[string]any{"latitude": "52", "longitude": 4},
	})
	second := lidltest.JSONLDPage("c", map[string]any{"@type": "GroceryStore", "name": "Second"})
	h.SeedPage(organization + first + second)

	page, err := h.Client.Stores().Page(context.Background(), storePage)

	mustNoError(t, err)
	equal(t, *page.Name, "First")
	equal(t, len(page.Services), 1)
	equal(t, page.Services[0], "Bakery")
	equal(t, page.OpeningHours[0].Days[0], "Monday")
	equal(t, page.OpeningHours[0].Closes == nil, true)
	equal(t, page.Latitude == nil, true)
	equal(t, page.Longitude.String(), "4")
	equal(t, page.Street == nil, true)
}

func TestPageWithMalformedPartsFails(t *testing.T) {
	t.Parallel()

	for _, extra := range []map[string]any{
		{"address": "x"},
		{"geo": "x"},
		{"openingHoursSpecification": []any{map[string]any{"dayOfWeek": map[string]any{"a": "b"}}}},
		{"openingHoursSpecification": "x"},
		{"hasOfferCatalog": "x"},
		{"hasOfferCatalog": map[string]any{"itemListElement": "x"}},
		{"hasOfferCatalog": map[string]any{"itemListElement": []any{map[string]any{"itemOffered": "x"}}}},
	} {
		page := map[string]any{"@type": "GroceryStore"}
		for key, value := range extra {
			page[key] = value
		}

		h := newHarness(t)
		h.SeedPage(lidltest.JSONLDPage("x", page))

		_, err := h.Client.Stores().Page(context.Background(), storePage)

		requireReason(t, err, lidl.ReasonInvalidResponse)
	}
}

func TestPageFailuresAreReported(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(lidltest.HTML(404, "<title>x</title>"))

	_, err := h.Client.Stores().Page(context.Background(), storePage)

	requireReason(t, err, lidl.ReasonNotFound)
}

func TestTheStoreFactoryBuildsItemsTheClientMaps(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedStores(lidltest.StoreItem("NL00135", "Amsterdam"), lidltest.StoreItem("NL00136", "Almere"))

	stores, err := h.Client.Stores().Near(context.Background(), 52, 4)

	mustNoError(t, err)
	equal(t, len(stores), 2)
	equal(t, stores[0].Name, "Amsterdam")
	equal(t, *stores[0].PostalCode, "1074 BJ")
	equal(t, *stores[0].TimeZone, "Europe/Amsterdam")
	equal(t, *stores[0].Status, "open")
	equal(t, *stores[0].OfferRegionName, "4 - Almere")
	equal(t, stores[0].OpeningDays[0].Ranges[0].To, "2026-12-08T22:00:00")
	equal(t, *stores[1].Type, "STORE")
}
