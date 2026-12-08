---
title: Introduction
weight: 1
---

Unofficial, read-only Go client for Lidl Netherlands (`lidl.nl`). It is not affiliated with Lidl or the Schwarz Group.

- Reads the weekly folder (pages with alt text and key words, linked non-food products, related folders), stores with opening hours (nearby search, postal code search, one store, store page details), in-store catalogue category pages and product pages.
- Derives a "current offers" list (Lidl Plus prices and markdowns) from the category tiles. It is what the catalogue shows, not a complete list ([Data sources](data-sources.md)).
- Stays anonymous and read-only: no login, no writes, no search, no paging, no arbitrary URL fetch. Page paths are validated against fixed patterns that stay inside what `robots.txt` allows.
- Retries reads in a bounded way, spaces requests, and reports a block or bot challenge instead of working around it ([Resilience](resilience.md)).
- Pluggable HTTP transport, clock and geocoder, so tests never need the network ([Testing](testing.md)).

```go
client, err := lidl.New()
if err != nil {
	return err
}

folder, err := client.Leaflets().Current(ctx, time.Time{})
if err != nil {
	return err
}

fmt.Println(*folder.Title)
```

This is the Go member of a family of packages that share one behaviour (the Lidl spec): `lidl-php`, `lidl-go` and `lidl-rust`. Field names, error reasons, validation bounds and the `golden/` files are identical; idioms differ.

## Idioms and deviations from the shared specification

| Specification | Go |
|---|---|
| Error `reason` | `*Error` with `Reason` (a string type with 12 constants) and sentinels such as `ErrNotFound` for `errors.Is`; `ReasonOf` reads the reason of any error |
| `retryAfter` | `Error.RetryAfter` is a `time.Duration` and `Error.HasRetryAfter` says whether the header was usable |
| Error cause | `Error.Cause` only ever holds a context error (cancellation or deadline), so `errors.Is(err, context.Canceled)` works. Transport errors are never chained: they can carry URLs |
| `reason` `transport` | The constant exists for parity; this package never raises it |
| `near(lat, lon, radiusKm, limit)` | `Near(ctx, lat, lon, ...NearbyOption)` with `RadiusKm(n)` (default 5) and `Limit(n)` (default 10) |
| `current(date)` | `Current(ctx, time.Time)` (the zero time means now) and `CurrentOn(ctx, "YYYY-MM-DD")` |
| `DEFAULT_CATEGORIES` | `DefaultCategories()` returns a copy of the 14 paths |
| Amsterdam calendar date | Computed with the EU daylight saving rule (UTC+2 from 01:00 UTC on the last Sunday of March until 01:00 UTC on the last Sunday of October) so no time zone database is needed. It matches the `Europe/Amsterdam` zone for all years |
| Config names in snake_case | `Config` fields and `With...` options: `UserAgent`, `Timeout`, `ConnectTimeout`, `ReadAttempts`, `RequestInterval`, `StoresAPIKey`, `LeafletsBaseURL`, `StoresBaseURL`, `WebsiteBaseURL`, `GeocoderBaseURL` |
| Upstream decimals | `*Number` (latitude, longitude, distance, rating) keeps the literal: `100.0` stays `100.0` |
| `LidlPlusPrice` | `PlusPrice` (the package name already says Lidl) |
| Geocoder | `Client.Geocoder()` returns the geocoder in use; `WithGeocoder` replaces it |
| Non-fatal notes | There is no `warnings` list: a failing category fails the whole `Offers().Current` call |

The padded week slug for weeks 1 to 9 (`hah-wk01-2027`, then `hah-wk1-2027`) is UNVERIFIED: the live run happened in week 50, where only two-digit weeks exist. See [Data sources](data-sources.md).

## Not supported on purpose

Lidl Plus (coupons, digital receipts), login of any kind, search, paging and sorting of the catalogue, nutrition and allergen data, any write, and any endpoint that is not listed in [Usage](usage.md).
