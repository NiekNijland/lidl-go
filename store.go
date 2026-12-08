package lidl

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

// Store is a Lidl store from the stores API. Latitude, longitude and distance keep the number form of
// the upstream.
type Store struct {
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	Type            *string       `json:"type"`
	Street          *string       `json:"street"`
	HouseNumber     *string       `json:"houseNumber"`
	PostalCode      *string       `json:"postalCode"`
	City            *string       `json:"city"`
	State           *string       `json:"state"`
	Latitude        *Number       `json:"latitude"`
	Longitude       *Number       `json:"longitude"`
	DistanceKm      *Number       `json:"distanceKm"`
	Status          *string       `json:"status"`
	TimeZone        *string       `json:"timeZone"`
	OpeningDays     []OpeningDay  `json:"openingDays"`
	RegularHours    *RegularHours `json:"regularHours"`
	OfferRegion     *int          `json:"offerRegion"`
	OfferRegionName *string       `json:"offerRegionName"`
	Services        []string      `json:"services"`
	ModifiedAt      *string       `json:"modifiedAt"`
}

// OpeningDay is one day of the upcoming opening hours. Ranges hold local timestamps without offset,
// as the upstream wrote them.
type OpeningDay struct {
	Date   *string     `json:"date"`
	Reason *string     `json:"reason"`
	Ranges []TimeRange `json:"ranges"`
}

// TimeRange is a start and an end, either local timestamps or "HH:MM" times.
type TimeRange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// WeekdayHours is the regular opening ranges of one weekday.
type WeekdayHours struct {
	Weekday string
	Ranges  []TimeRange
}

// RegularHours holds the regular opening ranges per lower-case weekday in upstream order. It encodes
// as an object keyed by weekday, {} when empty.
type RegularHours struct {
	Days []WeekdayHours
}

// Ranges returns the ranges of a weekday such as "monday".
func (h RegularHours) Ranges(weekday string) ([]TimeRange, bool) {
	for _, day := range h.Days {
		if day.Weekday == weekday {
			return day.Ranges, true
		}
	}

	return nil, false
}

// MarshalJSON encodes the weekdays as an object in order.
func (h RegularHours) MarshalJSON() ([]byte, error) {
	var buffer bytes.Buffer

	buffer.WriteByte('{')

	for index, day := range h.Days {
		if index > 0 {
			buffer.WriteByte(',')
		}

		key, err := marshalPlain(day.Weekday)
		if err != nil {
			return nil, err
		}

		ranges, err := marshalPlain(day.Ranges)
		if err != nil {
			return nil, err
		}

		buffer.Write(key)
		buffer.WriteByte(':')
		buffer.Write(ranges)
	}

	buffer.WriteByte('}')

	return buffer.Bytes(), nil
}

func marshalPlain(value any) ([]byte, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encoding JSON: %w", err)
	}

	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

func parseStore(item *jsontree.Object) (Store, error) {
	sections, err := storeSections(item)
	if err != nil {
		return Store{}, err
	}

	id, err := requiredString(item.Get("objectNumber"))
	if err != nil {
		return Store{}, err
	}

	name, err := requiredString(item.Get("storeName"))
	if err != nil {
		return Store{}, err
	}

	services, err := parseServices(sections.marketing.Get("infoIcons"))
	if err != nil {
		return Store{}, err
	}

	openingDays, err := parseOpeningDays(sections.hours.Get("items"))
	if err != nil {
		return Store{}, err
	}

	regular, err := parseRegularHours(sections.general.Get("regular"))
	if err != nil {
		return Store{}, err
	}

	return Store{
		ID:              id,
		Name:            name,
		Type:            optionalString(item.Get("objectType")),
		Street:          optionalString(sections.address.Get("streetName")),
		HouseNumber:     optionalString(sections.address.Get("streetNumber")),
		PostalCode:      optionalString(sections.address.Get("zip")),
		City:            optionalString(sections.address.Get("city")),
		State:           optionalString(sections.address.Get("state")),
		Latitude:        optionalNumber(sections.address.Get("latitude")),
		Longitude:       optionalNumber(sections.address.Get("longitude")),
		DistanceKm:      optionalNumber(item.Get("distance")),
		Status:          optionalString(sections.status.Get("name")),
		TimeZone:        optionalString(sections.hours.Get("timeZone")),
		OpeningDays:     openingDays,
		RegularHours:    regular,
		OfferRegion:     optionalInteger(sections.marketing.Get("offerRegion")),
		OfferRegionName: optionalString(sections.marketing.Get("offerRegionName")),
		Services:        services,
		ModifiedAt:      optionalString(item.Get("modifiedAt")),
	}, nil
}

type storeParts struct {
	address, hours, marketing, general, status *jsontree.Object
}

func storeSections(item *jsontree.Object) (storeParts, error) {
	var (
		parts storeParts
		err   error
	)

	if parts.address, err = section(item, "address"); err != nil {
		return storeParts{}, err
	}

	if parts.hours, err = section(item, "openingHours"); err != nil {
		return storeParts{}, err
	}

	if parts.marketing, err = section(item, "marketingData"); err != nil {
		return storeParts{}, err
	}

	if parts.general, err = section(item, "generalOpeningHours"); err != nil {
		return storeParts{}, err
	}

	if parts.status, err = section(item, "status"); err != nil {
		return storeParts{}, err
	}

	return parts, nil
}

func parseServices(value any) ([]string, error) {
	icons, err := optionalObjects(value)
	if err != nil {
		return nil, err
	}

	services := []string{}

	for _, icon := range icons {
		if name, ok := icon.Get("name").(string); ok {
			services = append(services, name)
		}
	}

	return services, nil
}

func parseOpeningDays(value any) ([]OpeningDay, error) {
	objects, err := optionalObjects(value)
	if err != nil {
		return nil, err
	}

	days := make([]OpeningDay, 0, len(objects))

	for _, object := range objects {
		ranges, err := parseTimeRanges(object.Get("timeRanges"), true)
		if err != nil {
			return nil, err
		}

		days = append(days, OpeningDay{
			Date:   optionalString(object.Get("date")),
			Reason: optionalString(object.Get("reason")),
			Ranges: ranges,
		})
	}

	return days, nil
}

// parseTimeRanges maps a list of {from, to} objects. An absent value is an empty list only when optional.
func parseTimeRanges(value any, optional bool) ([]TimeRange, error) {
	var objects []*jsontree.Object

	var err error

	if optional {
		objects, err = optionalObjects(value)
	} else {
		objects, err = asObjects(value)
	}

	if err != nil {
		return nil, err
	}

	ranges := make([]TimeRange, 0, len(objects))

	for _, object := range objects {
		from, err := requiredString(object.Get("from"))
		if err != nil {
			return nil, err
		}

		end, err := requiredString(object.Get("to"))
		if err != nil {
			return nil, err
		}

		ranges = append(ranges, TimeRange{From: from, To: end})
	}

	return ranges, nil
}

func parseRegularHours(value any) (*RegularHours, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // absent regular hours are null in the output
	}

	members, err := asObject(value)
	if err != nil {
		return nil, err
	}

	hours := &RegularHours{Days: make([]WeekdayHours, 0, members.Len())}

	for _, day := range members.Keys() {
		ranges, err := parseTimeRanges(members.Get(day), false)
		if err != nil {
			return nil, err
		}

		hours.Days = append(hours.Days, WeekdayHours{Weekday: day, Ranges: ranges})
	}

	return hours, nil
}

// StorePage is what the JSON-LD of a store page tells: address, coordinates, services and regular hours.
type StorePage struct {
	URL          string           `json:"url"`
	Name         *string          `json:"name"`
	Street       *string          `json:"street"`
	City         *string          `json:"city"`
	Region       *string          `json:"region"`
	PostalCode   *string          `json:"postalCode"`
	Latitude     *Number          `json:"latitude"`
	Longitude    *Number          `json:"longitude"`
	Services     []string         `json:"services"`
	OpeningHours []StorePageHours `json:"openingHours"`
}

// StorePageHours is a block of days with the same opening and closing time on a store page.
type StorePageHours struct {
	Days   []string `json:"days"`
	Opens  *string  `json:"opens"`
	Closes *string  `json:"closes"`
}

func parseStorePage(url string, store *jsontree.Object) (StorePage, error) {
	address, err := section(store, "address")
	if err != nil {
		return StorePage{}, err
	}

	geo, err := section(store, "geo")
	if err != nil {
		return StorePage{}, err
	}

	services, err := parsePageServices(store.Get("hasOfferCatalog"))
	if err != nil {
		return StorePage{}, err
	}

	hours, err := parsePageHours(store.Get("openingHoursSpecification"))
	if err != nil {
		return StorePage{}, err
	}

	return StorePage{
		URL:          url,
		Name:         optionalString(store.Get("name")),
		Street:       optionalString(address.Get("streetAddress")),
		City:         optionalString(address.Get("addressLocality")),
		Region:       optionalString(address.Get("addressRegion")),
		PostalCode:   optionalString(address.Get("postalCode")),
		Latitude:     optionalNumber(geo.Get("latitude")),
		Longitude:    optionalNumber(geo.Get("longitude")),
		Services:     services,
		OpeningHours: hours,
	}, nil
}

// objectsOrSingle accepts one object or a list of objects; absent is an empty list.
func objectsOrSingle(value any) ([]*jsontree.Object, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil
	case *jsontree.Object:
		return []*jsontree.Object{typed}, nil
	default:
		return asObjects(value)
	}
}

func parsePageServices(catalogs any) ([]string, error) {
	services := []string{}

	catalogObjects, err := objectsOrSingle(catalogs)
	if err != nil {
		return nil, err
	}

	for _, catalog := range catalogObjects {
		offers, err := objectsOrSingle(catalog.Get("itemListElement"))
		if err != nil {
			return nil, err
		}

		for _, offer := range offers {
			offered, err := section(offer, "itemOffered")
			if err != nil {
				return nil, err
			}

			if name, ok := offered.Get("name").(string); ok {
				services = append(services, name)
			}
		}
	}

	return services, nil
}

func parsePageHours(specifications any) ([]StorePageHours, error) {
	objects, err := objectsOrSingle(specifications)
	if err != nil {
		return nil, err
	}

	hours := make([]StorePageHours, 0, len(objects))

	for _, specification := range objects {
		days, err := parseDays(specification.Get("dayOfWeek"))
		if err != nil {
			return nil, err
		}

		hours = append(hours, StorePageHours{
			Days:   days,
			Opens:  optionalString(specification.Get("opens")),
			Closes: optionalString(specification.Get("closes")),
		})
	}

	return hours, nil
}

func parseDays(value any) ([]string, error) {
	days := []string{}

	switch typed := value.(type) {
	case nil:
		return days, nil
	case string:
		return append(days, typed), nil
	case []any:
		for _, day := range typed {
			if text, ok := day.(string); ok {
				days = append(days, text)
			}
		}

		return days, nil
	default:
		return nil, malformed()
	}
}
