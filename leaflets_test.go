package lidl_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

func requestedSlugs(h *lidltest.Harness) []string {
	requests := h.Transport.Requests()
	slugs := make([]string, 0, len(requests))

	for _, request := range requests {
		slugs = append(slugs, request.Query().Get("flyer_identifier"))
	}

	return slugs
}

func flyerWith(overrides map[string]any) map[string]any {
	flyer := lidltest.Flyer("abc", "Folder")
	for key, value := range overrides {
		flyer[key] = value
	}

	return flyer
}

func TestTheSlugIsComputedFromTheISOWeekAndISOYear(t *testing.T) {
	t.Parallel()

	cases := []struct{ date, slug string }{
		{"2026-12-08", "hah-wk50-2026"},
		{"2026-12-07", "hah-wk50-2026"},
		{"2026-12-13", "hah-wk50-2026"},
		{"2026-12-14", "hah-wk51-2026"},
		{"2026-12-31", "hah-wk53-2026"},
		{"2027-01-01", "hah-wk53-2026"},
		{"2027-01-03", "hah-wk53-2026"},
		{"2027-01-04", "hah-wk01-2027"},
		{"2024-12-30", "hah-wk01-2025"},
		{"2021-01-03", "hah-wk53-2020"},
		{"2026-03-02", "hah-wk10-2026"},
		{"2026-03-01", "hah-wk09-2026"},
		{"2028-02-29", "hah-wk09-2028"},
	}

	for _, test := range cases {
		t.Run(test.date, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.SeedLeaflet(lidltest.Flyer("x", "t"))

			leaflet, err := h.Client.Leaflets().CurrentOn(context.Background(), test.date)

			mustNoError(t, err)
			equal(t, leaflet.Slug, test.slug)

			if !slices.Equal(requestedSlugs(h), []string{test.slug}) {
				t.Fatalf("requested %v", requestedSlugs(h))
			}
		})
	}
}

func TestATimeIsConvertedToTheAmsterdamCalendarDate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		time time.Time
		slug string
	}{
		{"utc sunday night is monday in Amsterdam", time.Date(2026, time.December, 6, 23, 30, 0, 0, time.UTC), "hah-wk50-2026"},
		{"utc sunday evening is still sunday", time.Date(2026, time.December, 6, 22, 30, 0, 0, time.UTC), "hah-wk49-2026"},
		{"another zone already monday", time.Date(2026, time.December, 7, 7, 30, 0, 0, time.FixedZone("x", 8*3600)), "hah-wk50-2026"},
		{"another zone still sunday in Amsterdam", time.Date(2026, time.December, 7, 6, 30, 0, 0, time.FixedZone("x", 8*3600)), "hah-wk49-2026"},
		{"summer time", time.Date(2026, time.June, 14, 22, 30, 0, 0, time.UTC), "hah-wk25-2026"},
		{"summer time before midnight", time.Date(2026, time.June, 14, 21, 30, 0, 0, time.UTC), "hah-wk24-2026"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.SeedLeaflet(lidltest.Flyer("x", "t"))

			_, err := h.Client.Leaflets().Current(context.Background(), test.time)

			mustNoError(t, err)
			equal(t, requestedSlugs(h)[0], test.slug)
		})
	}
}

func TestTheDefaultDateIsTodayInAmsterdamFromTheInjectedClock(t *testing.T) {
	t.Parallel()

	clock := lidltest.NewFakeClockAt(time.Date(2026, time.December, 6, 23, 30, 0, 0, time.UTC))
	h := newHarness(t, lidl.WithClock(clock))
	h.SeedLeaflet(lidltest.Flyer("x", "t"))

	_, err := h.Client.Leaflets().Current(context.Background(), time.Time{})

	mustNoError(t, err)
	equal(t, requestedSlugs(h)[0], "hah-wk50-2026")
}

func TestWeeksOneToNineTryThePaddedSlugFirstAndThenTheUnpaddedOne(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath,
		lidltest.JSON(404, `{"success":false}`),
		lidltest.JSON(200, jsonOf(t, map[string]any{"success": true, "flyer": lidltest.Flyer("x", "t")})),
	)

	leaflet, err := h.Client.Leaflets().CurrentOn(context.Background(), "2026-01-28")

	mustNoError(t, err)
	equal(t, leaflet.Slug, "hah-wk5-2026")

	if !slices.Equal(requestedSlugs(h), []string{"hah-wk05-2026", "hah-wk5-2026"}) {
		t.Fatalf("requested %v", requestedSlugs(h))
	}

	sleeps(t, h, ms(500)...)
}

func TestThePaddedSlugWinsWhenItExists(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedLeaflet(lidltest.Flyer("x", "t"))

	leaflet, err := h.Client.Leaflets().CurrentOn(context.Background(), "2026-01-28")

	mustNoError(t, err)
	equal(t, leaflet.Slug, "hah-wk05-2026")
	equal(t, len(h.Transport.Requests()), 1)
}

func TestNoFolderForTheWeekIsNotFoundAfterTheLastAttempt(t *testing.T) {
	t.Parallel()

	early := newHarness(t)
	early.Transport.On(lidltest.LeafletPath, lidltest.JSON(404, `{"success":false}`), lidltest.JSON(404, `{"success":false}`))

	_, err := early.Client.Leaflets().CurrentOn(context.Background(), "2026-01-28")

	apiErr := expectReason(t, err, lidl.ReasonNotFound)
	equal(t, apiErr.Message, "No folder is published for this week.")
	equal(t, apiErr.Status, 404)
	equal(t, len(early.Transport.Requests()), 2)

	late := newHarness(t)
	late.SeedMissingLeaflet()

	_, err = late.Client.Leaflets().CurrentOn(context.Background(), "2026-12-14")

	equal(t, expectReason(t, err, lidl.ReasonNotFound).Message, "No folder is published for this week.")
	equal(t, len(late.Transport.Requests()), 1)
}

func TestOtherErrorsDoNotTriggerTheUnpaddedFallback(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(1))
	h.Transport.On(lidltest.LeafletPath,
		lidltest.Respond(lidl.NewResponse(403, "")),
		lidltest.JSON(200, jsonOf(t, map[string]any{"success": true, "flyer": lidltest.Flyer("x", "t")})),
	)

	_, err := h.Client.Leaflets().CurrentOn(context.Background(), "2026-01-28")

	requireReason(t, err, lidl.ReasonAccessDenied)
	equal(t, len(h.Transport.Requests()), 1)
}

func TestInvalidDatesAreRejectedBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for _, date := range []string{"2026-02-30", "2026-13-01", "26-01-01", "2026-1-1", "tomorrow", "", "2026-12-08\n", "2026/12/08", "2026-12-08T00:00:00Z", " 2026-12-08"} {
		_, err := h.Client.Leaflets().CurrentOn(context.Background(), date)

		equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "The date must be a valid YYYY-MM-DD date.")
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestGetValidatesTheSlugBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for _, slug := range []string{"", "a", "ab", "HAH-WK50", "a&flyer_identifier=b", "../etc", strings.Repeat("a", 81), "-abc", "abc def", "abc\n"} {
		_, err := h.Client.Leaflets().Get(context.Background(), slug)

		equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "The folder slug must be 3 to 80 lower-case letters, digits or hyphens.")
	}

	equal(t, len(h.Transport.Requests()), 0)

	h.SeedLeaflet(lidltest.Flyer("x", "t"))

	for _, slug := range []string{"abc", strings.Repeat("a", 80), "special-deluxe-kerst-2026"} {
		h.SeedLeaflet(lidltest.Flyer("x", "t"))

		_, err := h.Client.Leaflets().Get(context.Background(), slug)

		mustNoError(t, err)
	}
}

func TestGetMapsAnUnknownFolderToNotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(404, readFixture(t, "flyer-error-404.json")))

	_, err := h.Client.Leaflets().Get(context.Background(), "hah-wk49-2026")

	apiErr := expectReason(t, err, lidl.ReasonNotFound)
	equal(t, apiErr.Message, "Folder not found.")
	equal(t, apiErr.Status, 404)
}

func TestA400FromTheLeafletServiceIsAnUpstreamError(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(400, readFixture(t, "flyer-error-400.json")))

	_, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

	apiErr := expectReason(t, err, lidl.ReasonUpstream)
	equal(t, apiErr.Status, 400)
	notContains(t, apiErr.Message, "flyer_identifier")
}

func TestTheLeafletFixtureMapsPagesProductsAndRelatedFolders(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, readFixture(t, "flyer-hah-wk50-2026.json")))

	leaflet, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

	mustNoError(t, err)
	equal(t, leaflet.Slug, "hah-wk50-2026")
	equal(t, leaflet.ID, "01a22ca1-5c4c-7877-ac31-70751c493070")
	equal(t, *leaflet.IsActive, true)
	equal(t, *leaflet.OfferStartDate, "2026-12-07")
	equal(t, len(leaflet.Pages), 4)
	equal(t, *leaflet.Pages[0].Links[0].ProductID, "100397597")
	equal(t, len(leaflet.Products), 6)
	equal(t, leaflet.Products[0].ProductID, "100397597")
	equal(t, *leaflet.Products[0].PriceCents, 1999)
	equal(t, leaflet.Products[1].ID, "01a24141-ea52-7530-8aec-04d4bccd6805")
	equal(t, *leaflet.Products[0].URL, "https://www.lidl.nl/p/hasbro-gezelschapsspellen/p100397597")
	contains(t, *leaflet.Products[1].Description, "RECCO®")
	notContains(t, *leaflet.Products[1].Description, "&reg;")
	equal(t, len(leaflet.Related), 4)
	equal(t, leaflet.Related[1].Slug, "hah-wk50-nf-2026")
	contains(t, *leaflet.Pages[1].KeyWords, "&Amp")
}

func TestOptionalLeafletFieldsBecomeNullAndListsStayEmpty(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, jsonOf(t, map[string]any{"success": true, "flyer": map[string]any{
		"id": "abc", "name": 5, "isActive": "yes", "pages": nil, "products": []any{}, "relatedFlyers": nil,
	}})))

	leaflet, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

	mustNoError(t, err)
	equal(t, leaflet.Name == nil, true)
	equal(t, leaflet.IsActive == nil, true)
	equal(t, leaflet.Title == nil, true)
	equal(t, len(leaflet.Pages), 0)
	equal(t, len(leaflet.Products), 0)
	equal(t, len(leaflet.Related), 0)
	contains(t, jsonOf(t, leaflet), `"products":[]`)
	contains(t, jsonOf(t, leaflet), `"pages":[]`)
	contains(t, jsonOf(t, leaflet), `"related":[]`)
}

func TestPageAndProductDetails(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedLeaflet(flyerWith(map[string]any{
		"pages": []any{map[string]any{
			"number": 3, "width": 100.0, "height": "200", "type": 7,
			"links": []any{
				map[string]any{"productDetails": map[string]any{"productId": 12}, "url": 5},
				map[string]any{"productDetails": map[string]any{"title": "x"}},
				map[string]any{"displayType": "link"},
				map[string]any{"productDetails": map[string]any{"productId": "abc"}, "title": "T", "url": "https://x"},
			},
		}},
		"products": map[string]any{
			"k1": map[string]any{"productId": 77, "title": "Thing", "price": 9.5, "currencyText": "USD", "canonicalUrl": "https://elsewhere.test/x", "image": 4},
			"k2": map[string]any{"productId": "78", "title": "Other", "price": "free", "canonicalUrl": "relative"},
			"k3": map[string]any{"productId": 79, "title": "Third", "price": 12.35, "canonicalUrl": "/p/third/p79", "description": "<b>Nice</b> &amp; good"},
		},
	}))

	leaflet, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

	mustNoError(t, err)

	page := leaflet.Pages[0]
	equal(t, page.Number, 3)
	equal(t, *page.Width, 100)
	equal(t, *page.Height, 200)
	equal(t, page.Type == nil, true)
	equal(t, *page.Links[0].ProductID, "12")
	equal(t, page.Links[0].URL == nil, true)
	equal(t, page.Links[1].ProductID == nil, true)
	equal(t, page.Links[2].ProductID == nil, true)
	equal(t, *page.Links[3].ProductID, "abc")
	equal(t, *page.Links[3].Title, "T")

	products := leaflet.Products
	equal(t, products[0].ProductID, "77")
	equal(t, *products[0].PriceCents, 950)
	equal(t, products[0].Currency, "USD")
	equal(t, *products[0].URL, "https://elsewhere.test/x")
	equal(t, products[0].ImageURL == nil, true)
	equal(t, products[1].ID, "k2")
	equal(t, products[1].PriceCents == nil, true)
	equal(t, products[1].Currency, "EUR")
	equal(t, products[1].URL == nil, true)
	equal(t, *products[2].PriceCents, 1235)
	equal(t, *products[2].URL, "https://www.lidl.nl/p/third/p79")
	equal(t, *products[2].Description, "Nice & good")
}

func TestMalformedLeafletDataFailsTheWholeCall(t *testing.T) {
	t.Parallel()

	flyer := func(extra map[string]any) map[string]any {
		base := map[string]any{"id": "x"}
		for key, value := range extra {
			base[key] = value
		}

		return map[string]any{"success": true, "flyer": base}
	}

	bodies := map[string]any{
		"success false on a 200":       map[string]any{"success": false, "flyer": map[string]any{"id": "x"}},
		"success missing":              map[string]any{"flyer": map[string]any{"id": "x"}},
		"success as a string":          map[string]any{"success": "true", "flyer": map[string]any{"id": "x"}},
		"no flyer":                     map[string]any{"success": true},
		"flyer is a list":              map[string]any{"success": true, "flyer": []any{1, 2}},
		"flyer is a string":            map[string]any{"success": true, "flyer": "x"},
		"flyer without id":             map[string]any{"success": true, "flyer": map[string]any{"name": "x"}},
		"flyer id wrong type":          map[string]any{"success": true, "flyer": map[string]any{"id": 5}},
		"pages is a string":            flyer(map[string]any{"pages": "none"}),
		"page is not an object":        flyer(map[string]any{"pages": []any{"one"}}),
		"page without number":          flyer(map[string]any{"pages": []any{map[string]any{"width": 1}}}),
		"page number wrong type":       flyer(map[string]any{"pages": []any{map[string]any{"number": "1"}}}),
		"page number negative":         flyer(map[string]any{"pages": []any{map[string]any{"number": -1}}}),
		"links is a string":            flyer(map[string]any{"pages": []any{map[string]any{"number": 1, "links": "none"}}}),
		"products list with items":     flyer(map[string]any{"products": []any{map[string]any{"productId": "1", "title": "t"}}}),
		"products is a string":         flyer(map[string]any{"products": "none"}),
		"product is not an object":     flyer(map[string]any{"products": map[string]any{"k": "nope"}}),
		"product without productId":    flyer(map[string]any{"products": map[string]any{"k": map[string]any{"title": "t"}}}),
		"product with empty productId": flyer(map[string]any{"products": map[string]any{"k": map[string]any{"productId": "", "title": "t"}}}),
		"product without title":        flyer(map[string]any{"products": map[string]any{"k": map[string]any{"productId": "1"}}}),
		"related is a string":          flyer(map[string]any{"relatedFlyers": "none"}),
		"related without slug":         flyer(map[string]any{"relatedFlyers": []any{map[string]any{"id": "y"}}}),
		"product details is a string": flyer(map[string]any{"pages": []any{
			map[string]any{"number": 1, "links": []any{map[string]any{"productDetails": "x"}}},
		}}),
	}

	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, jsonOf(t, body)))

			_, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

			equal(t, expectReason(t, err, lidl.ReasonInvalidResponse).Message,
				"Lidl returned an unexpected response shape. The upstream contract may have changed.")
		})
	}
}

func TestEmptyListsDecodedAsObjectsAreAccepted(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, `{"success":true,"flyer":{"id":"x","products":[],"pages":[{"number":0,"links":[]}]}}`))

	leaflet, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

	mustNoError(t, err)
	equal(t, leaflet.Pages[0].Number, 0)
}

func TestTheLeafletOfAnEmptyJSONObjectBodyIsMalformed(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, `{}`))

	_, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

	requireReason(t, err, lidl.ReasonInvalidResponse)
}
