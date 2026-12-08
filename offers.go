package lidl

import "context"

// OfferKind says why a catalogue item is an offer.
type OfferKind string

// The kinds of offers.
const (
	// OfferKindLidlPlus is a price that needs the Lidl Plus app. It wins over a markdown.
	OfferKindLidlPlus OfferKind = "lidl_plus"
	// OfferKindMarkdown is a previous price above the current one.
	OfferKindMarkdown OfferKind = "markdown"
)

// Offer is a catalogue item with a Lidl Plus price or a markdown. Prices are integer cents.
type Offer struct {
	ID                 int       `json:"id"`
	Title              string    `json:"title"`
	URL                *string   `json:"url"`
	CategoryPath       string    `json:"categoryPath"`
	Kind               OfferKind `json:"kind"`
	PriceCents         int       `json:"priceCents"`
	PreviousPriceCents *int      `json:"previousPriceCents"`
	DiscountPercent    *int      `json:"discountPercent"`
	Packaging          *string   `json:"packaging"`
	UnitPriceText      *string   `json:"unitPriceText"`
	ValidFrom          *string   `json:"validFrom"`
	ValidUntil         *string   `json:"validUntil"`
	ImageURL           *string   `json:"imageUrl"`
}

// DefaultCategories returns the food categories Offers.Current reads by default, in request order.
// They are the canonical paths Lidl redirects to, checked live on 2026-12-08.
func DefaultCategories() []string {
	return []string{
		"/h/groenten-fruit/h10071012",
		"/h/vlees-gevogelte/h10095752",
		"/h/vis-zeevruchten/h10071050",
		"/h/kaas-zuivel-eieren/h10095761",
		"/h/bakkerij/h10096086",
		"/h/vers-brood/h10096088",
		"/h/voorraadkast/h10096095",
		"/h/sauzen-olie-kruiden/h10096110",
		"/h/kant-en-klaar-maaltijden/h10071020",
		"/h/diepvriesvoeding-diepvriesvoeding/h10071049",
		"/h/snoep-snacks/h10096205",
		"/h/dranken/h10071022",
		"/h/koffie-thee-cacao/h10071683",
		"/h/wijn-bier-sterke-drank/h10096268",
	}
}

// Offers derives "current offers visible in the catalogue" from the first batch of tiles of the food
// category pages. It is not a complete list: the key words and alt text of the folder are the complete
// textual source.
type Offers struct {
	client *Client
}

// Current fetches the categories one after another (the request spacing applies), de-duplicates by
// product id (the first category wins) and keeps the items that carry a Lidl Plus price or a
// markdown. Without categories it reads DefaultCategories. A failing category fails the whole call.
func (o Offers) Current(ctx context.Context, categories ...string) ([]Offer, error) {
	if len(categories) == 0 {
		categories = DefaultCategories()
	}

	paths, err := categoryPaths(categories)
	if err != nil {
		return nil, err
	}

	offers := []Offer{}
	seen := map[int]bool{}

	for _, path := range paths {
		page, err := o.client.Catalogue().Category(ctx, path)
		if err != nil {
			return nil, err
		}

		for index := range page.Items {
			item := &page.Items[index]
			if seen[item.ID] {
				continue
			}

			if offer, ok := offerFromItem(item, path); ok {
				seen[item.ID] = true

				offers = append(offers, offer)
			}
		}
	}

	return offers, nil
}

func offerFromItem(item *CatalogueItem, categoryPath string) (Offer, bool) {
	if plus := item.LidlPlus; plus != nil {
		packaging := plus.Packaging
		if packaging == nil {
			packaging = item.Packaging
		}

		regular := item.PriceCents

		return Offer{
			ID:                 item.ID,
			Title:              item.Title,
			URL:                item.URL,
			CategoryPath:       categoryPath,
			Kind:               OfferKindLidlPlus,
			PriceCents:         plus.PriceCents,
			PreviousPriceCents: &regular,
			DiscountPercent:    plusPercent(plus, regular),
			Packaging:          packaging,
			UnitPriceText:      item.UnitPriceText,
			ValidFrom:          plus.ValidFrom,
			ValidUntil:         plus.ValidUntil,
			ImageURL:           item.ImageURL,
		}, true
	}

	if item.PreviousPriceCents != nil && *item.PreviousPriceCents > item.PriceCents {
		return Offer{
			ID:                 item.ID,
			Title:              item.Title,
			URL:                item.URL,
			CategoryPath:       categoryPath,
			Kind:               OfferKindMarkdown,
			PriceCents:         item.PriceCents,
			PreviousPriceCents: item.PreviousPriceCents,
			DiscountPercent:    item.DiscountPercent,
			Packaging:          item.Packaging,
			UnitPriceText:      item.UnitPriceText,
			ValidFrom:          item.PriceValidFrom,
			ValidUntil:         item.PriceValidUntil,
			ImageURL:           item.ImageURL,
		}, true
	}

	return Offer{}, false
}

// plusPercent is the percentage of the highlight text, else computed from the two prices. It is nil
// when the regular price is zero.
func plusPercent(plus *PlusPrice, regularCents int) *int {
	if value, ok := percent(plus.Highlight); ok {
		return &value
	}

	if regularCents <= 0 {
		return nil
	}

	value := int(phpRound((1 - float64(plus.PriceCents)/float64(regularCents)) * percentBase))

	return &value
}

const percentBase = 100
