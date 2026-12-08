package lidl

import (
	"context"
	"net/http"
	"time"
)

const (
	amsterdamStandardOffset = time.Hour
	amsterdamSummerOffset   = 2 * time.Hour
	euSwitchHourUTC         = 1
	euSwitchMonthStart      = time.March
	euSwitchMonthEnd        = time.October
	paddedWeekLimit         = 10
)

// Leaflets reads the weekly folder (leaflet), including pages with alt text and key words and the
// linked non-food products.
type Leaflets struct {
	client *Client
}

// Current returns the main folder of the ISO week of date, converted to Europe/Amsterdam. The zero
// time means today. The slug is hah-wk<WW>-<YYYY>; for weeks 1 to 9 the zero-padded slug is tried
// first and, only when it is not found, the unpadded one. A week without a folder is ReasonNotFound.
func (l Leaflets) Current(ctx context.Context, date time.Time) (Leaflet, error) {
	if date.IsZero() {
		date = l.client.clock.Now()
	}

	return l.forDay(ctx, amsterdamDay(date))
}

// CurrentOn is Current for a calendar date written as YYYY-MM-DD.
func (l Leaflets) CurrentOn(ctx context.Context, day string) (Leaflet, error) {
	parsed, err := time.Parse(time.DateOnly, day)
	if err != nil || parsed.Format(time.DateOnly) != day {
		return Leaflet{}, invalidArgument("The date must be a valid YYYY-MM-DD date.")
	}

	return l.forDay(ctx, parsed)
}

// Get returns a folder by slug, for example hah-wk50-2026 or special-deluxe-kerst-2026.
func (l Leaflets) Get(ctx context.Context, slug string) (Leaflet, error) {
	if err := validateSlug(slug); err != nil {
		return Leaflet{}, err
	}

	leaflet, err := l.fetch(ctx, slug)
	if err != nil {
		if reason, _ := ReasonOf(err); reason == ReasonNotFound {
			return Leaflet{}, notFound("Folder not found.", http.StatusNotFound)
		}

		return Leaflet{}, err
	}

	return leaflet, nil
}

func (l Leaflets) forDay(ctx context.Context, day time.Time) (Leaflet, error) {
	year, week := day.ISOWeek()

	slugs := []string{weekSlug(week, year, true)}
	if week < paddedWeekLimit {
		slugs = append(slugs, weekSlug(week, year, false))
	}

	for _, slug := range slugs {
		leaflet, err := l.fetch(ctx, slug)
		if err == nil {
			return leaflet, nil
		}

		if reason, _ := ReasonOf(err); reason != ReasonNotFound {
			return Leaflet{}, err
		}
	}

	return Leaflet{}, notFound("No folder is published for this week.", http.StatusNotFound)
}

func weekSlug(week, year int, padded bool) string {
	number := itoa(week)
	if padded && week < paddedWeekLimit {
		number = "0" + number
	}

	return "hah-wk" + number + "-" + itoa(year)
}

func (l Leaflets) fetch(ctx context.Context, slug string) (Leaflet, error) {
	body, err := l.client.http.getJSON(ctx, l.client.cfg.LeafletsBaseURL+"/v4/flyer?"+buildQuery(queryParam{"flyer_identifier", slug}))
	if err != nil {
		return Leaflet{}, err
	}

	if success, _ := body.Get("success").(bool); !success || body.Get("flyer") == nil {
		return Leaflet{}, malformed()
	}

	flyer, err := asObject(body.Get("flyer"))
	if err != nil {
		return Leaflet{}, err
	}

	return parseLeaflet(slug, flyer)
}

// amsterdamDay returns the calendar date of an instant in Europe/Amsterdam as midnight UTC. It applies the EU
// daylight saving rule (UTC+2 from 01:00 UTC on the last Sunday of March until 01:00 UTC on the
// last Sunday of October) so that no time zone database is needed.
func amsterdamDay(instant time.Time) time.Time {
	utc := instant.UTC()
	offset := amsterdamStandardOffset

	start := lastSundayUTC(utc.Year(), euSwitchMonthStart)
	end := lastSundayUTC(utc.Year(), euSwitchMonthEnd)

	if !utc.Before(start) && utc.Before(end) {
		offset = amsterdamSummerOffset
	}

	year, month, day := utc.Add(offset).Date()

	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func lastSundayUTC(year int, month time.Month) time.Time {
	last := time.Date(year, month+1, 0, euSwitchHourUTC, 0, 0, 0, time.UTC)

	return last.AddDate(0, 0, -int(last.Weekday()))
}
