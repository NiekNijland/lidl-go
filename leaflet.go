package lidl

import (
	"strconv"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

// Leaflet is a weekly folder. Dates are the upstream strings verbatim.
type Leaflet struct {
	ID             string           `json:"id"`
	Slug           string           `json:"slug"`
	Name           *string          `json:"name"`
	Title          *string          `json:"title"`
	Locale         *string          `json:"locale"`
	Category       *string          `json:"category"`
	Subcategory    *string          `json:"subcategory"`
	IsActive       *bool            `json:"isActive"`
	Status         *string          `json:"status"`
	StartDate      *string          `json:"startDate"`
	EndDate        *string          `json:"endDate"`
	OfferStartDate *string          `json:"offerStartDate"`
	OfferEndDate   *string          `json:"offerEndDate"`
	URL            *string          `json:"url"`
	PDFURL         *string          `json:"pdfUrl"`
	ThumbnailURL   *string          `json:"thumbnailUrl"`
	Pages          []LeafletPage    `json:"pages"`
	Products       []LeafletProduct `json:"products"`
	Related        []RelatedLeaflet `json:"related"`
}

// LeafletPage is one page of a folder with its complete textual description.
type LeafletPage struct {
	Number       int           `json:"number"`
	Width        *int          `json:"width"`
	Height       *int          `json:"height"`
	Type         *string       `json:"type"`
	AltText      *string       `json:"altText"`
	KeyWords     *string       `json:"keyWords"`
	ImageURL     *string       `json:"imageUrl"`
	ZoomURL      *string       `json:"zoomUrl"`
	ThumbnailURL *string       `json:"thumbnailUrl"`
	Links        []LeafletLink `json:"links"`
}

// LeafletLink is a hot spot on a folder page.
type LeafletLink struct {
	DisplayType *string `json:"displayType"`
	Title       *string `json:"title"`
	URL         *string `json:"url"`
	ProductID   *string `json:"productId"`
}

// LeafletProduct is a non-food product linked from a folder. Prices are integer cents.
type LeafletProduct struct {
	ID          string  `json:"id"`
	ProductID   string  `json:"productId"`
	Title       string  `json:"title"`
	Brand       *string `json:"brand"`
	PriceCents  *int    `json:"priceCents"`
	Currency    string  `json:"currency"`
	URL         *string `json:"url"`
	Category    *string `json:"category"`
	ImageURL    *string `json:"imageUrl"`
	Description *string `json:"description"`
}

// RelatedLeaflet is a folder related to another folder.
type RelatedLeaflet struct {
	ID        *string `json:"id"`
	Slug      string  `json:"slug"`
	Name      *string `json:"name"`
	Title     *string `json:"title"`
	URL       *string `json:"url"`
	PDFURL    *string `json:"pdfUrl"`
	StartDate *string `json:"startDate"`
	EndDate   *string `json:"endDate"`
}

func parseLeaflet(slug string, flyer *jsontree.Object) (Leaflet, error) {
	id, err := requiredString(flyer.Get("id"))
	if err != nil {
		return Leaflet{}, err
	}

	products, err := parseLeafletProducts(flyer.Get("products"))
	if err != nil {
		return Leaflet{}, err
	}

	pageObjects, err := optionalObjects(flyer.Get("pages"))
	if err != nil {
		return Leaflet{}, err
	}

	pages := make([]LeafletPage, 0, len(pageObjects))

	for _, object := range pageObjects {
		page, err := parseLeafletPage(object)
		if err != nil {
			return Leaflet{}, err
		}

		pages = append(pages, page)
	}

	related, err := parseRelated(flyer.Get("relatedFlyers"))
	if err != nil {
		return Leaflet{}, err
	}

	return Leaflet{
		ID:             id,
		Slug:           slug,
		Name:           optionalString(flyer.Get("name")),
		Title:          optionalString(flyer.Get("title")),
		Locale:         optionalString(flyer.Get("locale")),
		Category:       optionalString(flyer.Get("category")),
		Subcategory:    optionalString(flyer.Get("subcategory")),
		IsActive:       optionalBool(flyer.Get("isActive")),
		Status:         optionalString(flyer.Get("status")),
		StartDate:      optionalString(flyer.Get("startDate")),
		EndDate:        optionalString(flyer.Get("endDate")),
		OfferStartDate: optionalString(flyer.Get("offerStartDate")),
		OfferEndDate:   optionalString(flyer.Get("offerEndDate")),
		URL:            optionalString(flyer.Get("flyerUrlAbsolute")),
		PDFURL:         optionalString(flyer.Get("pdfUrl")),
		ThumbnailURL:   optionalString(flyer.Get("thumbnailUrl")),
		Pages:          pages,
		Products:       products,
		Related:        related,
	}, nil
}

func parseLeafletProducts(value any) ([]LeafletProduct, error) {
	products := []LeafletProduct{}

	if value == nil {
		return products, nil
	}

	members, err := asObject(value)
	if err != nil {
		return nil, err
	}

	for _, key := range members.Keys() {
		object, err := asObject(members.Get(key))
		if err != nil {
			return nil, err
		}

		product, err := parseLeafletProduct(key, object)
		if err != nil {
			return nil, err
		}

		products = append(products, product)
	}

	return products, nil
}

func parseLeafletProduct(id string, data *jsontree.Object) (LeafletProduct, error) {
	productID, err := productIDText(data.Get("productId"))
	if err != nil {
		return LeafletProduct{}, err
	}

	title, err := requiredString(data.Get("title"))
	if err != nil {
		return LeafletProduct{}, err
	}

	currency := "EUR"
	if text := optionalString(data.Get("currencyText")); text != nil {
		currency = *text
	}

	return LeafletProduct{
		ID:          id,
		ProductID:   productID,
		Title:       title,
		Brand:       optionalString(data.Get("brand")),
		PriceCents:  optionalCents(data.Get("price")),
		Currency:    currency,
		URL:         absoluteURL(data.Get("canonicalUrl")),
		Category:    optionalString(data.Get("categoryPrimary")),
		ImageURL:    optionalString(data.Get("image")),
		Description: optionalCleanText(data.Get("description")),
	}, nil
}

func productIDText(value any) (string, error) {
	switch typed := value.(type) {
	case int64:
		return strconv.FormatInt(typed, 10), nil
	case string:
		if typed != "" {
			return typed, nil
		}
	}

	return "", malformed()
}

func parseLeafletPage(data *jsontree.Object) (LeafletPage, error) {
	number, err := requiredInt(data.Get("number"), 0)
	if err != nil {
		return LeafletPage{}, err
	}

	linkObjects, err := optionalObjects(data.Get("links"))
	if err != nil {
		return LeafletPage{}, err
	}

	links := make([]LeafletLink, 0, len(linkObjects))

	for _, object := range linkObjects {
		link, err := parseLeafletLink(object)
		if err != nil {
			return LeafletPage{}, err
		}

		links = append(links, link)
	}

	return LeafletPage{
		Number:       number,
		Width:        optionalInteger(data.Get("width")),
		Height:       optionalInteger(data.Get("height")),
		Type:         optionalString(data.Get("type")),
		AltText:      optionalString(data.Get("altText")),
		KeyWords:     optionalString(data.Get("keyWords")),
		ImageURL:     optionalString(data.Get("image")),
		ZoomURL:      optionalString(data.Get("zoom")),
		ThumbnailURL: optionalString(data.Get("thumbnail")),
		Links:        links,
	}, nil
}

func parseLeafletLink(data *jsontree.Object) (LeafletLink, error) {
	var productID *string

	if details := data.Get("productDetails"); details != nil {
		object, err := asObject(details)
		if err != nil {
			return LeafletLink{}, err
		}

		switch typed := object.Get("productId").(type) {
		case int64:
			text := strconv.FormatInt(typed, 10)
			productID = &text
		default:
			productID = optionalString(typed)
		}
	}

	return LeafletLink{
		DisplayType: optionalString(data.Get("displayType")),
		Title:       optionalString(data.Get("title")),
		URL:         optionalString(data.Get("url")),
		ProductID:   productID,
	}, nil
}

func parseRelated(value any) ([]RelatedLeaflet, error) {
	objects, err := optionalObjects(value)
	if err != nil {
		return nil, err
	}

	related := make([]RelatedLeaflet, 0, len(objects))

	for _, object := range objects {
		slug, err := requiredString(object.Get("slug"))
		if err != nil {
			return nil, err
		}

		related = append(related, RelatedLeaflet{
			ID:        optionalString(object.Get("id")),
			Slug:      slug,
			Name:      optionalString(object.Get("name")),
			Title:     optionalString(object.Get("title")),
			URL:       optionalString(object.Get("url")),
			PDFURL:    optionalString(object.Get("pdfUrl")),
			StartDate: optionalString(object.Get("startDate")),
			EndDate:   optionalString(object.Get("endDate")),
		})
	}

	return related, nil
}
