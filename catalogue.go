package lidl

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

var schemaOrgPrefix = regexp.MustCompile(`^https?://schema\.org/`)

// CategoryPage is the first batch of tiles of a category page (4 to 75 items), in document order and
// without duplicates.
type CategoryPage struct {
	URL   string          `json:"url"`
	Title *string         `json:"title"`
	Items []CatalogueItem `json:"items"`
}

// CatalogueItem is one tile of a category page. Prices are integer cents.
type CatalogueItem struct {
	ID                 int        `json:"id"`
	Title              string     `json:"title"`
	URL                *string    `json:"url"`
	Category           *string    `json:"category"`
	CategoryPath       *string    `json:"categoryPath"`
	InStoreOnly        bool       `json:"inStoreOnly"`
	PriceCents         int        `json:"priceCents"`
	PreviousPriceCents *int       `json:"previousPriceCents"`
	DiscountPercent    *int       `json:"discountPercent"`
	Packaging          *string    `json:"packaging"`
	UnitPriceText      *string    `json:"unitPriceText"`
	PriceValidFrom     *string    `json:"priceValidFrom"`
	PriceValidUntil    *string    `json:"priceValidUntil"`
	LidlPlus           *PlusPrice `json:"lidlPlus"`
	ImageURL           *string    `json:"imageUrl"`
}

// PlusPrice is the Lidl Plus price of a tile.
type PlusPrice struct {
	PriceCents int     `json:"priceCents"`
	Packaging  *string `json:"packaging"`
	Label      *string `json:"label"`
	Highlight  *string `json:"highlight"`
	ValidFrom  *string `json:"validFrom"`
	ValidUntil *string `json:"validUntil"`
}

// Product is the schema.org Product of a product page.
type Product struct {
	ID           int      `json:"id"`
	Title        string   `json:"title"`
	Brand        *string  `json:"brand"`
	GTIN         *string  `json:"gtin"`
	PriceCents   *int     `json:"priceCents"`
	Currency     string   `json:"currency"`
	Availability *string  `json:"availability"`
	InStoreOnly  bool     `json:"inStoreOnly"`
	ImageURLs    []string `json:"imageUrls"`
	RatingValue  *Number  `json:"ratingValue"`
	RatingCount  *int     `json:"ratingCount"`
	Description  *string  `json:"description"`
	URL          string   `json:"url"`
}

// Catalogue reads the in-store catalogue pages of lidl.nl. Only the first batch of tiles of a category
// is available: paging, search and sorting are disallowed by robots.txt and cannot be requested.
type Catalogue struct {
	client *Client
}

// Category reads a category page. The path is /h/<slug>/h<id>, or the full https://www.lidl.nl URL
// of such a page.
func (c Catalogue) Category(ctx context.Context, path string) (CategoryPage, error) {
	path, err := categoryPath(path)
	if err != nil {
		return CategoryPage{}, err
	}

	markup, err := c.page(ctx, path, categoryPattern)
	if err != nil {
		return CategoryPage{}, err
	}

	items := []CatalogueItem{}
	seen := map[int]bool{}

	for _, data := range gridData(markup) {
		tile, err := parseTile(data)
		if err != nil {
			return CategoryPage{}, err
		}

		item, err := parseCatalogueItem(tile)
		if err != nil {
			return CategoryPage{}, err
		}

		if !seen[item.ID] {
			seen[item.ID] = true

			items = append(items, item)
		}
	}

	return CategoryPage{URL: canonicalOrigin + path, Title: pageTitle(markup), Items: items}, nil
}

// Product reads a product page. The path is /p/<slug>/p<id>, or the full https://www.lidl.nl URL of
// such a page.
func (c Catalogue) Product(ctx context.Context, path string) (Product, error) {
	path, err := productPath(path)
	if err != nil {
		return Product{}, err
	}

	markup, err := c.page(ctx, path, productPattern)
	if err != nil {
		return Product{}, err
	}

	data := firstJSONLDOfType(markup, "Product")
	if data == nil {
		return Product{}, layoutChanged()
	}

	return parseProduct(data, canonicalOrigin+path)
}

func (c Catalogue) page(ctx context.Context, path string, pattern *regexp.Regexp) (string, error) {
	markup, err := c.client.http.getPage(ctx, path, pattern, pageHTML)
	if err != nil {
		if reason, _ := ReasonOf(err); reason == ReasonNotFound {
			return "", notFound("Page not found.", http.StatusNotFound)
		}

		return "", err
	}

	return markup, nil
}

func parseTile(data string) (*jsontree.Object, error) {
	decoded, err := jsontree.Parse(data, jsontree.MaxDepth)
	if err != nil {
		return nil, layoutChanged()
	}

	switch typed := decoded.(type) {
	case *jsontree.Object:
		return typed, nil
	case []any:
		if len(typed) == 0 {
			return jsontree.NewObject(), nil
		}
	}

	return nil, layoutChanged()
}

func parseCatalogueItem(tile *jsontree.Object) (CatalogueItem, error) {
	id, ok := integerValue(tile.Get("productId"))
	title := tile.Get("fullTitle")

	if title == nil {
		title = tile.Get("title")
	}

	price := lenientObject(tile.Get("price"))
	priceCents, hasPrice := cents(price.Get("price"))
	text, isText := title.(string)

	if !ok || id < 1 || !isText || !hasPrice {
		return CatalogueItem{}, layoutChanged()
	}

	discount := lenientObject(price.Get("discount"))

	previous := optionalCents(price.Get("oldPrice"))
	if previous == nil {
		previous = optionalCents(discount.Get("deletedPrice"))
	}

	return CatalogueItem{
		ID:                 id,
		Title:              text,
		URL:                absoluteURL(tile.Get("canonicalUrl")),
		Category:           optionalString(tile.Get("category")),
		CategoryPath:       optionalString(lenientObject(tile.Get("keyfacts")).Get("wonCategoryPrimary")),
		InStoreOnly:        tile.Get("online") != true,
		PriceCents:         priceCents,
		PreviousPriceCents: previous,
		DiscountPercent:    optionalInteger(discount.Get("percentageDiscount")),
		Packaging:          packagingText(price),
		UnitPriceText:      optionalString(lenientObject(price.Get("basePrice")).Get("text")),
		PriceValidFrom:     optionalString(price.Get("startDate")),
		PriceValidUntil:    optionalString(price.Get("endDate")),
		LidlPlus:           parseLidlPlus(tile),
		ImageURL:           tileImage(tile),
	}, nil
}

func packagingText(price *jsontree.Object) *string {
	packaging, ok := price.Get("packaging").(*jsontree.Object)
	if !ok {
		return nil
	}

	return optionalString(packaging.Get("text"))
}

func tileImage(tile *jsontree.Object) *string {
	if image, ok := tile.Get("image").(string); ok && hasPrefixHTTPS(image) {
		return &image
	}

	list, _ := tile.Get("imageList").([]any)

	for _, candidate := range list {
		if text, ok := candidate.(string); ok && hasPrefixHTTPS(text) {
			return &text
		}
	}

	return nil
}

// parseLidlPlus returns the Lidl Plus price of a tile, or nil unless lidlPlus is a non-empty list
// whose first element has a numeric price.price. The validity window comes from the lowest numeric
// price region.
func parseLidlPlus(tile *jsontree.Object) *PlusPrice {
	entries, ok := tile.Get("lidlPlus").([]any)
	if !ok || len(entries) == 0 {
		return nil
	}

	entry, ok := entries[0].(*jsontree.Object)
	if !ok {
		return nil
	}

	price := lenientObject(entry.Get("price"))

	amount, ok := cents(price.Get("price"))
	if !ok {
		return nil
	}

	window := lidlPlusWindow(tile.Get("regionsPrices"))

	return &PlusPrice{
		PriceCents: amount,
		Packaging:  packagingText(price),
		Label:      optionalString(entry.Get("lidlPlusText")),
		Highlight:  optionalString(entry.Get("highlightText")),
		ValidFrom:  optionalString(window.Get("startDate")),
		ValidUntil: optionalString(window.Get("endDate")),
	}
}

var digitsPattern = regexp.MustCompile(`^\d+$`)

func lidlPlusWindow(regions any) *jsontree.Object {
	object, ok := regions.(*jsontree.Object)
	if !ok {
		return jsontree.NewObject()
	}

	lowest := ""
	lowestValue := 0
	found := false

	for _, key := range object.Keys() {
		if !digitsPattern.MatchString(key) {
			continue
		}

		value, err := strconv.Atoi(key)
		if err != nil {
			continue
		}

		if !found || value <= lowestValue {
			lowest, lowestValue, found = key, value, true
		}
	}

	if !found {
		return jsontree.NewObject()
	}

	region := lenientObject(object.Get(lowest))
	plus := lenientObject(region.Get("currentLidlPlusPrice"))

	return lenientObject(plus.Get("price"))
}

func parseProduct(data *jsontree.Object, requestedURL string) (Product, error) {
	id, ok := integerValue(data.Get("sku"))
	title, isText := data.Get("name").(string)

	if !ok || id < 1 || !isText {
		return Product{}, layoutChanged()
	}

	offer := firstObject(data.Get("offers"))
	rating := firstObject(data.Get("aggregateRating"))
	brand := firstObject(data.Get("brand"))

	var availability *string

	if text, ok := offer.Get("availability").(string); ok {
		stripped := schemaOrgPrefix.ReplaceAllString(text, "")
		availability = &stripped
	}

	currency := "EUR"
	if text, ok := offer.Get("priceCurrency").(string); ok {
		currency = text
	}

	url := requestedURL
	if absolute := absoluteURL(data.Get("url")); absolute != nil {
		url = *absolute
	}

	return Product{
		ID:           id,
		Title:        title,
		Brand:        optionalString(brand.Get("name")),
		GTIN:         productGTIN(data),
		PriceCents:   optionalCents(offer.Get("price")),
		Currency:     currency,
		Availability: availability,
		InStoreOnly:  availability != nil && *availability == "InStoreOnly",
		ImageURLs:    imageURLs(data.Get("image")),
		RatingValue:  optionalNumber(rating.Get("ratingValue")),
		RatingCount:  optionalInteger(rating.Get("ratingCount")),
		Description:  optionalCleanText(data.Get("description")),
		URL:          url,
	}, nil
}

// firstObject returns an object, or the first object of a list; an empty object otherwise.
func firstObject(value any) *jsontree.Object {
	if list, ok := value.([]any); ok {
		value = nil
		if len(list) > 0 {
			value = list[0]
		}
	}

	if object, ok := value.(*jsontree.Object); ok {
		return object
	}

	return jsontree.NewObject()
}

func productGTIN(data *jsontree.Object) *string {
	switch typed := data.Get("gtin13").(type) {
	case []any:
		if len(typed) > 0 {
			if text, ok := typed[0].(string); ok {
				return &text
			}
		}
	case string:
		return &typed
	}

	return optionalString(data.Get("gtin"))
}

func imageURLs(image any) []string {
	candidates, ok := image.([]any)
	if !ok {
		candidates = []any{image}
	}

	urls := []string{}

	for _, candidate := range candidates {
		if text, ok := candidate.(string); ok && strings.HasPrefix(text, "https://") {
			urls = append(urls, text)
		}
	}

	return urls
}
