//nolint:goconst,mnd // sample data builders
package lidltest

import (
	"bytes"
	"encoding/json"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var nonSlugCharacters = regexp.MustCompile(`[^a-z0-9]+`)

// Flyer builds the flyer object of a leaflet API response.
func Flyer(id, title string) map[string]any {
	return map[string]any{
		"id":               id,
		"name":             "Folder - Week 50",
		"title":            title,
		"locale":           "nl-NL",
		"isActive":         true,
		"status":           "current",
		"startDate":        "2026-12-03",
		"endDate":          "2026-12-13",
		"offerStartDate":   "2026-12-07",
		"offerEndDate":     "2026-12-13",
		"flyerUrlAbsolute": "https://www.lidl.nl/l/folders/hah-wk50-2026/ar/0",
		"pages":            []any{},
		"products":         map[string]any{},
		"relatedFlyers":    []any{},
	}
}

// StoreItem builds a raw store API item for an object number such as NL00135.
func StoreItem(objectNumber, name string) map[string]any {
	return map[string]any{
		"objectNumber": objectNumber,
		"objectType":   "STORE",
		"storeName":    name,
		"distance":     1.1,
		"address": map[string]any{
			"streetName": "Hemonylaan", "streetNumber": "25A", "city": name, "zip": "1074 BJ",
			"state": "Noord-Holland", "longitude": 4.90147, "latitude": 52.35791,
		},
		"status": map[string]any{"name": "open", "from": nil, "to": nil},
		"openingHours": map[string]any{"timeZone": "Europe/Amsterdam", "items": []any{
			map[string]any{
				"date": "2026-12-08", "reason": "REGULAR",
				"timeRanges": []any{map[string]any{"from": "2026-12-08T08:00:00", "to": "2026-12-08T22:00:00"}},
			},
		}},
		"generalOpeningHours": map[string]any{
			"timezone": "Europe/Amsterdam",
			"regular":  map[string]any{"monday": []any{map[string]any{"from": "08:00", "to": "22:00"}}},
			"special":  []any{},
		},
		"marketingData": map[string]any{
			"offerRegion": 4, "offerRegionName": "4 - Almere",
			"infoIcons": []any{map[string]any{"id": 10, "name": "lidlPlus", "category": "service"}},
		},
		"modifiedAt": "2026-12-06T03:12:51Z",
	}
}

// TileOptions describe a catalogue tile. The zero value is a plain 1.99 EUR avocado.
type TileOptions struct {
	// Title is the full title. Empty means "Avocado ready to eat".
	Title string
	// Price is the regular price in euros. Zero means 1.99.
	Price float64
	// LidlPlusPrice adds a Lidl Plus entry with this price when it is not zero.
	LidlPlusPrice float64
	// OldPrice adds a markdown, the previous price and its percentage, when it is not zero.
	OldPrice float64
	// Highlight is the Lidl Plus highlight text. Empty means "-35%".
	Highlight string
	// Online marks a tile that can also be ordered online.
	Online bool
}

// Tile builds a raw catalogue tile (the JSON of one data-grid-data attribute) in the shape lidl.nl
// serves it.
func Tile(id int, opts TileOptions) map[string]any {
	title := valueOr(opts.Title, "Avocado ready to eat")
	price := opts.Price

	if price == 0 {
		price = 1.99
	}

	priceBlock := map[string]any{"currencyCode": "EUR", "price": price, "packaging": map[string]any{"text": "2 Stk."}}

	if opts.OldPrice != 0 {
		priceBlock["oldPrice"] = opts.OldPrice
		priceBlock["discount"] = map[string]any{
			"deletedPrice":       opts.OldPrice,
			"percentageDiscount": int(math.Round((1 - price/opts.OldPrice) * 100)),
			"showPercentage":     true,
		}
	}

	idText := strconv.Itoa(id)
	tile := map[string]any{
		"productId":     id,
		"erpNumber":     idText,
		"fullTitle":     title,
		"canonicalUrl":  "/p/" + strings.Trim(nonSlugCharacters.ReplaceAllString(strings.ToLower(title), "-"), "-") + "/p" + idText,
		"category":      "Food",
		"online":        opts.Online,
		"price":         priceBlock,
		"lidlPlus":      []any{},
		"keyfacts":      map[string]any{"title": title, "wonCategoryPrimary": "Werelden van nood/Eten en dichtbij voedsel/Groenten & fruit/Fruit"},
		"image":         "https://www.lidl.nl/assets/gcp" + idText + ".png",
		"regionsPrices": map[string]any{},
	}

	if opts.LidlPlusPrice != 0 {
		tile["lidlPlus"] = []any{map[string]any{
			"price":         map[string]any{"price": opts.LidlPlusPrice, "packaging": map[string]any{"text": "2 Stk."}},
			"lidlPlusText":  "met Lidl Plus",
			"highlightText": valueOr(opts.Highlight, "-35%"),
		}}
		tile["regionsPrices"] = map[string]any{"1": map[string]any{"currentLidlPlusPrice": map[string]any{"price": map[string]any{
			"price":     opts.LidlPlusPrice,
			"startDate": "2026-12-02T23:00Z",
			"endDate":   "2026-12-13T22:59:59Z",
		}}}}
	}

	return tile
}

// CategoryPage builds a category page with one data-grid-data tile per entry.
func CategoryPage(title string, tiles ...map[string]any) string {
	var items strings.Builder

	for _, tile := range tiles {
		items.WriteString(`<li><div data-grid-data="` + html.EscapeString(jsonText(tile)) + `"></div></li>`)
	}

	escaped := html.EscapeString(title)

	return "<!DOCTYPE html><html><head><title>" + escaped + "</title></head><body><h1>" + escaped + "</h1><ol>" + items.String() + "</ol></body></html>"
}

// JSONLDPage builds a page carrying one JSON-LD script.
func JSONLDPage(title string, jsonLD map[string]any) string {
	return "<!DOCTYPE html><html><head><title>" + html.EscapeString(title) + `</title><script type="application/ld+json">` +
		jsonText(jsonLD) + "</script></head><body></body></html>"
}

// ProductPage builds a product page with a schema.org Product that is only sold in store.
func ProductPage(sku int, name string) string {
	idText := strconv.Itoa(sku)

	return JSONLDPage(name+" | Lidl", map[string]any{
		"@type": "Product",
		"sku":   idText,
		"name":  name,
		"image": []any{"https://www.lidl.nl/assets/gcp" + idText + ".png"},
		"offers": []any{map[string]any{
			"@type": "Offer", "price": 1.99, "priceCurrency": "EUR", "availability": "InStoreOnly",
		}},
	})
}

// StorePage builds a store page with a schema.org GroceryStore.
func StorePage(name string) string {
	return JSONLDPage(name, map[string]any{
		"@type": "GroceryStore",
		"name":  name,
		"address": map[string]any{
			"streetAddress": "Hemonylaan 25A", "addressLocality": "Amsterdam",
			"addressRegion": "Noord-Holland", "postalCode": "1074 BJ",
		},
		"geo": map[string]any{"latitude": 52.35791, "longitude": 4.90147},
		"openingHoursSpecification": []any{map[string]any{
			"dayOfWeek": []any{"Monday", "Tuesday"}, "opens": "08:00", "closes": "22:00",
		}},
	})
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

func jsonText(value any) string {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		return "{}"
	}

	return strings.TrimSuffix(buffer.String(), "\n")
}
