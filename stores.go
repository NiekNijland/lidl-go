package lidl

import (
	"bytes"
	"context"
	"net/http"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

const failedKeyMarker = "FailedToResolveAPIKey"

// NearbyOption changes a nearby store search.
type NearbyOption func(*nearby)

type nearby struct {
	radiusKm int
	limit    int
}

// RadiusKm sets the search radius in kilometres, 1 to 50. The default is 5.
func RadiusKm(kilometres int) NearbyOption {
	return func(n *nearby) { n.radiusKm = kilometres }
}

// Limit sets the maximum number of stores, 1 to 250. The default is 10.
func Limit(limit int) NearbyOption {
	return func(n *nearby) { n.limit = limit }
}

func newNearby(opts []NearbyOption) nearby {
	search := nearby{radiusKm: defaultRadiusKm, limit: defaultNearbyLimit}

	for _, opt := range opts {
		opt(&search)
	}

	return search
}

func (n nearby) validate() error {
	if err := validateRange(n.radiusKm, minRadiusKm, maxRadiusKm, "The radius"); err != nil {
		return err
	}

	return validateRange(n.limit, minLimit, maxLimit, "The limit")
}

// Stores reads stores with opening hours. The JSON API needs the site's own store key (found
// automatically, or supplied with WithStoresAPIKey); Page is the keyless fallback that reads the
// JSON-LD of a store page.
type Stores struct {
	client *Client
}

// Near returns the stores within a radius of a point, nearest first.
func (s Stores) Near(ctx context.Context, latitude, longitude float64, opts ...NearbyOption) ([]Store, error) {
	search := newNearby(opts)

	if err := validateLatitude(latitude); err != nil {
		return nil, err
	}

	if err := validateLongitude(longitude); err != nil {
		return nil, err
	}

	if err := search.validate(); err != nil {
		return nil, err
	}

	items, err := s.items(ctx, search.limit, queryParam{
		"nearby", formatCoordinate(latitude) + "," + formatCoordinate(longitude) + ":" + itoa(search.radiusKm),
	})
	if err != nil {
		return nil, err
	}

	stores := make([]Store, 0, len(items))

	for _, item := range items {
		store, err := parseStore(item)
		if err != nil {
			return nil, err
		}

		stores = append(stores, store)
	}

	return stores, nil
}

// ByPostalCode returns the stores near a Dutch postal code such as "1012 JS". The postal code is
// geocoded with the configured Geocoder (PDOK by default) before the stores are searched.
func (s Stores) ByPostalCode(ctx context.Context, postalCode string, opts ...NearbyOption) ([]Store, error) {
	normalized, err := normalizePostalCode(postalCode)
	if err != nil {
		return nil, err
	}

	if err := newNearby(opts).validate(); err != nil {
		return nil, err
	}

	location, err := s.client.geocoder.Locate(ctx, normalized)
	if err != nil {
		return nil, err
	}

	return s.Near(ctx, location.Latitude, location.Longitude, opts...)
}

// Get returns one store by object number such as NL00135. A store that does not exist is
// ReasonNotFound.
func (s Stores) Get(ctx context.Context, objectNumber string) (Store, error) {
	if err := validateObjectNumber(objectNumber); err != nil {
		return Store{}, err
	}

	items, err := s.items(ctx, 1, queryParam{"object_number", objectNumber})
	if err != nil {
		return Store{}, err
	}

	if len(items) == 0 {
		return Store{}, notFound("Store not found.", 0)
	}

	return parseStore(items[0])
}

// Page reads the JSON-LD of a store page such as /s/nl-NL/winkel/amsterdam/hemonylaan-25a/ (no store
// key needed): address, coordinates, services and regular hours.
func (s Stores) Page(ctx context.Context, path string) (StorePage, error) {
	path, err := storePagePath(path)
	if err != nil {
		return StorePage{}, err
	}

	markup, err := s.client.http.getPage(ctx, path, storePagePattern, pageHTML)
	if err != nil {
		return StorePage{}, err
	}

	store := firstJSONLDOfType(markup, "GroceryStore")
	if store == nil {
		return StorePage{}, layoutChanged()
	}

	return parseStorePage(canonicalOrigin+path, store)
}

func (s Stores) items(ctx context.Context, limit int, filter queryParam) ([]*jsontree.Object, error) {
	query := buildQuery(
		queryParam{"limit", itoa(limit)},
		queryParam{"offset", "0"},
		queryParam{"country_code", "NL"},
		queryParam{"type", "STORE"},
		queryParam{"expand", "GENERAL_HOURS"},
		filter,
	)

	body, err := s.request(ctx, s.client.cfg.StoresBaseURL+"/odj/stores-api/v2/myapi/stores-frontend/stores?"+query)
	if err != nil {
		return nil, err
	}

	return asObjects(body.Get("items"))
}

// request performs a stores API call. A rejected discovered key is forgotten, discovered again and
// the call is retried once.
func (s Stores) request(ctx context.Context, rawURL string) (*jsontree.Object, error) {
	rediscovered := false

	for {
		key, err := s.client.key.current(ctx)
		if err != nil {
			return nil, err
		}

		response, err := s.client.http.exchange(ctx, rawURL, jsonAccept, Header{Name: apiKeyHeader, Value: key})
		if err != nil {
			return nil, err
		}

		if response.Status != http.StatusUnauthorized {
			return s.client.http.decodeJSON(response)
		}

		if s.client.key.isUserSupplied() {
			return nil, &Error{Reason: ReasonAuthentication, Message: "Lidl rejected the supplied store API key.", Status: response.Status}
		}

		if !bytes.Contains(response.Body, []byte(failedKeyMarker)) {
			return nil, s.client.http.failure(response)
		}

		if rediscovered {
			return nil, &Error{
				Reason:  ReasonKeyUnavailable,
				Message: "The Lidl store API key was rejected after rediscovery. Supply stores_api_key.",
				Status:  response.Status,
			}
		}

		rediscovered = true

		s.client.key.forget()
	}
}
