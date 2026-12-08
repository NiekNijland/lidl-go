package lidl_test

import (
	"context"
	"html"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

const avocadoProduct = "/p/avocado-ready-to-eat/p11150915"

func tile(id int, overrides map[string]any) map[string]any {
	built := lidltest.Tile(id, lidltest.TileOptions{Title: "Tile"})
	for key, value := range overrides {
		built[key] = value
	}

	return built
}

func category(t *testing.T, h *lidltest.Harness) (lidl.CategoryPage, error) {
	t.Helper()

	return h.Client.Catalogue().Category(context.Background(), groentenFruit)
}

func TestACategoryPageMapsItsTilesInPageOrder(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("Groente &amp; fruit",
		lidltest.Tile(11, lidltest.TileOptions{Title: "Avocado", Price: 1.99, OldPrice: 2.49}),
		lidltest.Tile(7, lidltest.TileOptions{Title: "Banaan", Price: 0.89, LidlPlusPrice: 0.69, Highlight: "-22%", Online: true}),
	))

	page, err := category(t, h)

	mustNoError(t, err)
	equal(t, page.URL, "https://www.lidl.nl/h/groenten-fruit/h10071012")
	equal(t, *page.Title, "Groente &amp; fruit")
	equal(t, len(page.Items), 2)

	first := page.Items[0]
	equal(t, first.ID, 11)
	equal(t, first.Title, "Avocado")
	equal(t, *first.URL, "https://www.lidl.nl/p/avocado/p11")
	equal(t, *first.Category, "Food")
	equal(t, first.InStoreOnly, true)
	equal(t, first.PriceCents, 199)
	equal(t, *first.PreviousPriceCents, 249)
	equal(t, *first.DiscountPercent, 20)
	equal(t, *first.Packaging, "2 Stk.")
	equal(t, first.LidlPlus == nil, true)
	equal(t, *first.ImageURL, "https://www.lidl.nl/assets/gcp11.png")
	equal(t, *first.CategoryPath, "Werelden van nood/Eten en dichtbij voedsel/Groenten & fruit/Fruit")

	second := page.Items[1]
	equal(t, second.InStoreOnly, false)
	equal(t, second.LidlPlus.PriceCents, 69)
	equal(t, *second.LidlPlus.Label, "met Lidl Plus")
	equal(t, *second.LidlPlus.Highlight, "-22%")
	equal(t, *second.LidlPlus.ValidFrom, "2026-12-02T23:00Z")
	equal(t, *second.LidlPlus.ValidUntil, "2026-12-13T22:59:59Z")
	equal(t, *second.LidlPlus.Packaging, "2 Stk.")
}

func TestTheRealCategoryFixtureMaps(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(readFixture(t, "category-groenten-fruit.html"))

	page, err := category(t, h)

	mustNoError(t, err)
	equal(t, len(page.Items) >= 4, true)
	equal(t, page.Title != nil, true)

	seen := map[int]bool{}

	for _, item := range page.Items {
		equal(t, seen[item.ID], false)

		seen[item.ID] = true
	}
}

func TestFullURLsAreAcceptedAndDuplicatesKeepTheFirstTile(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("X",
		lidltest.Tile(1, lidltest.TileOptions{Title: "First", Price: 1}),
		lidltest.Tile(2, lidltest.TileOptions{Title: "Second", Price: 2}),
		lidltest.Tile(1, lidltest.TileOptions{Title: "Duplicate", Price: 3}),
	))

	page, err := h.Client.Catalogue().Category(context.Background(), "https://www.lidl.nl"+groentenFruit)

	mustNoError(t, err)
	equal(t, len(page.Items), 2)
	equal(t, page.Items[0].Title, "First")
	equal(t, page.URL, "https://www.lidl.nl/h/groenten-fruit/h10071012")
	equal(t, h.Transport.URLs()[0], "https://www.lidl.nl/h/groenten-fruit/h10071012")
}

func TestTileVariants(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("X",
		tile(1, map[string]any{"fullTitle": nil, "title": "Short title", "online": true}),
		tile(2, map[string]any{"productId": "2", "price": map[string]any{"price": "2.49"}}),
		tile(3, map[string]any{"canonicalUrl": "javascript:x", "image": "http://x", "imageList": []any{5, "https://www.lidl.nl/a.png"}, "keyfacts": "x", "category": 5}),
		tile(4, map[string]any{"lidlPlus": []any{map[string]any{"highlightText": "-10%"}}}),
		tile(5, map[string]any{
			"lidlPlus": []any{map[string]any{"price": map[string]any{"price": 0.9}}},
			"regionsPrices": map[string]any{
				"abc": map[string]any{"currentLidlPlusPrice": map[string]any{"price": map[string]any{"startDate": "wrong"}}},
				"3":   map[string]any{"currentLidlPlusPrice": map[string]any{"price": map[string]any{"startDate": "three", "endDate": "three-end"}}},
				"2":   map[string]any{"currentLidlPlusPrice": map[string]any{"price": map[string]any{"startDate": "two", "endDate": "two-end"}}},
			},
		}),
		tile(6, map[string]any{"lidlPlus": []any{map[string]any{"price": map[string]any{"price": 0.9}}}, "regionsPrices": map[string]any{"x": 1}}),
		tile(7, map[string]any{"lidlPlus": []any{"nope"}}),
		tile(8, map[string]any{"price": map[string]any{"price": 1.0, "discount": map[string]any{"deletedPrice": 1.5, "percentageDiscount": "33"}}}),
		tile(9, map[string]any{"lidlPlus": "not a list"}),
		tile(10, map[string]any{"lidlPlus": []any{map[string]any{"price": map[string]any{"price": 0.9}}}, "regionsPrices": map[string]any{"007": 5, "7": map[string]any{"currentLidlPlusPrice": map[string]any{"price": map[string]any{"startDate": "dup"}}}}}),
		tile(12, map[string]any{"price": map[string]any{"price": 3, "oldPrice": 4, "discount": map[string]any{"deletedPrice": 9}, "basePrice": map[string]any{"text": "per kg"}, "startDate": "s", "endDate": "e"}}),
	))

	page, err := category(t, h)

	mustNoError(t, err)

	items := page.Items
	equal(t, items[0].Title, "Short title")
	equal(t, items[0].InStoreOnly, false)
	equal(t, items[1].PriceCents, 249)
	equal(t, items[1].Packaging == nil, true)
	equal(t, items[2].URL == nil, true)
	equal(t, items[2].Category == nil, true)
	equal(t, items[2].CategoryPath == nil, true)
	equal(t, *items[2].ImageURL, "https://www.lidl.nl/a.png")
	equal(t, items[3].LidlPlus == nil, true)
	equal(t, *items[4].LidlPlus.ValidFrom, "two")
	equal(t, *items[4].LidlPlus.ValidUntil, "two-end")
	equal(t, items[5].LidlPlus.ValidFrom == nil, true)
	equal(t, items[6].LidlPlus == nil, true)
	equal(t, *items[7].PreviousPriceCents, 150)
	equal(t, *items[7].DiscountPercent, 33)
	equal(t, items[8].LidlPlus == nil, true)
	equal(t, *items[9].LidlPlus.ValidFrom, "dup")
	equal(t, *items[10].PreviousPriceCents, 400)
	equal(t, *items[10].UnitPriceText, "per kg")
	equal(t, *items[10].PriceValidFrom, "s")
	equal(t, *items[10].PriceValidUntil, "e")
}

func TestABrokenTileMeansTheLayoutChanged(t *testing.T) {
	t.Parallel()

	broken := map[string]map[string]any{
		"no product id":     {"productId": nil},
		"product id zero":   {"productId": 0},
		"product id text":   {"productId": "abc"},
		"negative id":       {"productId": -4},
		"no title":          {"fullTitle": nil, "title": nil},
		"title is a number": {"fullTitle": 5},
		"no price":          {"price": []any{}},
		"price is a list":   {"price": []any{1}},
		"price is text":     {"price": map[string]any{"price": "gratis"}},
		"price negative":    {"price": map[string]any{"price": -1}},
	}

	for name, overrides := range broken {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.SeedPage(lidltest.CategoryPage("X", tile(1, nil), tile(2, overrides)))

			_, err := category(t, h)

			equal(t, expectReason(t, err, lidl.ReasonInvalidResponse).Message, "The Lidl page layout changed.")
		})
	}
}

func TestTilesThatAreNotJSONObjectsMeanTheLayoutChanged(t *testing.T) {
	t.Parallel()

	for _, data := range []string{"not json", "5", `"text"`, "null", "[1,2]", "", "{"} {
		h := newHarness(t)
		h.SeedPage(`<title>x</title><div data-grid-data="` + html.EscapeString(data) + `"></div>`)

		_, err := category(t, h)

		requireReason(t, err, lidl.ReasonInvalidResponse)
	}
}

func TestAnEmptyArrayTileFailsOnTheMissingFields(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(`<title>x</title><div data-grid-data="[]"></div>`)

	_, err := category(t, h)

	requireReason(t, err, lidl.ReasonInvalidResponse)
}

func TestAPageWithoutTilesIsAnEmptyCategoryWithNoTitle(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage("<html><body>no tiles</body></html>")

	page, err := category(t, h)

	mustNoError(t, err)
	equal(t, len(page.Items), 0)
	equal(t, page.Items != nil, true)
	equal(t, page.Title == nil, true)
	contains(t, jsonOf(t, page), `"items":[]`)
	contains(t, jsonOf(t, page), `"title":null`)
}

func TestHostileCataloguePathsFailBeforeAnyIO(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	ctx := context.Background()

	for _, path := range []string{
		"", "/h/x/h1", "/h/groenten-fruit/h10071012?page=2", "/h/groenten-fruit/h10071012/", "/h/../h10071012", "/p/avocado/p11150915",
		"https://evil.example/h/groenten-fruit/h10071012", "//evil.example/h/a/h12345", "/h/a/h12345\n", "/h/groenten-fruit/h10071012#x",
		"/h/Groenten/h12345", "/h/a/h123456789012", "http://www.lidl.nl/h/groenten-fruit/h10071012", "https://www.lidl.nl:8443/h/a/h12345",
		"https://www.lidl.nl//h/a/h12345", "/h/" + string(make([]byte, 101)) + "/h12345",
	} {
		_, err := h.Client.Catalogue().Category(ctx, path)

		equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "Supply a category path such as /h/groenten-fruit/h10071012.")
	}

	for _, path := range []string{"", "/p/x/p1", "/p/avocado/p11150915?x=1", "/h/groenten-fruit/h10071012", "https://www.lidl.nl/p/../p11150915", "/p/a/p1234567890123"} {
		_, err := h.Client.Catalogue().Product(ctx, path)

		equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "Supply a product path such as /p/avocado-ready-to-eat/p11150915.")
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestAMissingPageIsNotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(lidltest.HTML(404, "<title>Niet gevonden</title>"))

	_, err := category(t, h)

	apiErr := expectReason(t, err, lidl.ReasonNotFound)
	equal(t, apiErr.Message, "Page not found.")
	equal(t, apiErr.Status, 404)

	missing := newHarness(t)
	missing.Transport.Queue(lidltest.HTML(404, ""))

	_, err = missing.Client.Catalogue().Product(context.Background(), avocadoProduct)

	equal(t, expectReason(t, err, lidl.ReasonNotFound).Message, "Page not found.")
}

func TestAProductPageMapsTheJSONLD(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(readFixture(t, "product-food-11150915.html"))

	product, err := h.Client.Catalogue().Product(context.Background(), avocadoProduct)

	mustNoError(t, err)
	equal(t, product.ID, 11150915)
	equal(t, product.URL != "", true)
	equal(t, h.Transport.URLs()[0], "https://www.lidl.nl/p/avocado-ready-to-eat/p11150915")
}

func TestProductVariants(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.JSONLDPage("x", map[string]any{
		"@type": "Product", "sku": 100042, "name": "Blender mixer", "brand": map[string]any{"name": "Silvercrest"},
		"gtin13": []any{"4056489000000"}, "image": "https://www.lidl.nl/a.png", "description": "  Krachtig \n  en kalm ",
		"url":             "https://www.lidl.nl/p/blender/p100042",
		"offers":          map[string]any{"price": "19.99", "priceCurrency": "EUR", "availability": "https://schema.org/InStock"},
		"aggregateRating": map[string]any{"ratingValue": 4.5, "ratingCount": "12"},
	}))
	h.SeedPage(lidltest.JSONLDPage("x", map[string]any{
		"@type": "Product", "sku": "100043", "name": "Kaal", "gtin": "123", "gtin13": "4056489111111",
		"image": []any{"http://insecure", 7}, "offers": "none", "url": "javascript:x",
	}))
	h.SeedPage(lidltest.JSONLDPage("x", map[string]any{
		"@type": "Product", "sku": "100044", "name": "Alleen gtin", "gtin": "99", "brand": "x",
		"aggregateRating": []any{map[string]any{"ratingValue": 5}}, "offers": []any{map[string]any{"price": 2, "availability": "InStoreOnly"}},
	}))
	h.SeedPage(lidltest.JSONLDPage("x", map[string]any{
		"@type": "Product", "sku": "100045", "name": "Empty gtin list", "gtin13": []any{}, "gtin": "55", "image": 5,
		"url": "/p/relative/p100045", "offers": []any{},
	}))

	ctx := context.Background()
	first, err := h.Client.Catalogue().Product(ctx, "/p/blender/p100042")
	mustNoError(t, err)
	second, err := h.Client.Catalogue().Product(ctx, "/p/kaal/p100043")
	mustNoError(t, err)
	third, err := h.Client.Catalogue().Product(ctx, "/p/alleen-gtin/p100044")
	mustNoError(t, err)
	fourth, err := h.Client.Catalogue().Product(ctx, "/p/empty-gtin-list/p100045")
	mustNoError(t, err)

	equal(t, first.ID, 100042)
	equal(t, first.Title, "Blender mixer")
	equal(t, *first.Brand, "Silvercrest")
	equal(t, *first.GTIN, "4056489000000")
	equal(t, *first.PriceCents, 1999)
	equal(t, *first.Availability, "InStock")
	equal(t, first.InStoreOnly, false)
	equal(t, len(first.ImageURLs), 1)
	equal(t, first.ImageURLs[0], "https://www.lidl.nl/a.png")
	equal(t, first.RatingValue.String(), "4.5")
	equal(t, *first.RatingCount, 12)
	equal(t, *first.Description, "Krachtig en kalm")
	equal(t, first.URL, "https://www.lidl.nl/p/blender/p100042")
	equal(t, first.Currency, "EUR")

	equal(t, *second.GTIN, "4056489111111")
	equal(t, second.PriceCents == nil, true)
	equal(t, second.Currency, "EUR")
	equal(t, second.Availability == nil, true)
	equal(t, len(second.ImageURLs), 0)
	equal(t, second.ImageURLs != nil, true)
	equal(t, second.URL, "https://www.lidl.nl/p/kaal/p100043")

	equal(t, *third.GTIN, "99")
	equal(t, third.Brand == nil, true)
	equal(t, third.RatingValue.String(), "5")
	equal(t, third.InStoreOnly, true)
	equal(t, *third.PriceCents, 200)

	equal(t, *fourth.GTIN, "55")
	equal(t, fourth.URL, "https://www.lidl.nl/p/relative/p100045")
	equal(t, len(fourth.ImageURLs), 0)
}

func TestAProductPageWithoutAUsableProductMeansTheLayoutChanged(t *testing.T) {
	t.Parallel()

	bodies := []string{
		"<title>x</title>",
		lidltest.JSONLDPage("x", map[string]any{"@type": "Organization"}),
		lidltest.JSONLDPage("x", map[string]any{"@type": "Product", "name": "No sku"}),
		lidltest.JSONLDPage("x", map[string]any{"@type": "Product", "sku": "0", "name": "Zero"}),
		lidltest.JSONLDPage("x", map[string]any{"@type": "Product", "sku": "5"}),
		lidltest.JSONLDPage("x", map[string]any{"@type": "Product", "sku": "abc", "name": "Text sku"}),
		`<script type="application/ld+json">{not json</script>`,
		`<script type="application/ld+json">[]</script>`,
	}

	for _, body := range bodies {
		h := newHarness(t)
		h.SeedPage(body)

		_, err := h.Client.Catalogue().Product(context.Background(), avocadoProduct)

		equal(t, expectReason(t, err, lidl.ReasonInvalidResponse).Message, "The Lidl page layout changed.")
	}
}

func TestAWrongContentTypeOrChallengePageIsAccessDenied(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(lidltest.JSON(200, "{}"), lidltest.HTML(200, "<html><title>Just a moment...</title></html>"))

	_, err := category(t, h)
	requireReason(t, err, lidl.ReasonAccessDenied)

	_, err = category(t, h)
	requireReason(t, err, lidl.ReasonAccessDenied)
}
