# Lidl Go

[![CI](https://github.com/NiekNijland/lidl-go/actions/workflows/ci.yml/badge.svg)](https://github.com/NiekNijland/lidl-go/actions/workflows/ci.yml)

Unofficial, anonymous, read-only Go client for Lidl Netherlands (`lidl.nl`): the weekly folder, stores with opening hours, the in-store catalogue pages, product pages and a derived "current offers" list. It is the Go member of a family of packages (PHP, Go and Rust) that share one behaviour: field names, error reasons, validation bounds and the `golden/` files are identical, idioms differ.

This project is unofficial and is not affiliated with, endorsed by or sponsored by Lidl or the Schwarz Group. It reads public, undocumented endpoints that can change or disappear without notice. It is meant for personal, non-commercial use: cache what you fetch, keep the default request spacing and do not hammer the services. Check Lidl's terms of use before you build anything on top of it.

## Installation

```bash
go get github.com/NiekNijland/lidl-go
```

The module needs Go 1.24 or newer and has no dependencies outside the standard library.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
)

func main() {
	client, err := lidl.New(lidl.WithUserAgent("my-app/1.0 (+https://example.com/contact)"))
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()

	folder, err := client.Leaflets().Current(ctx, time.Time{}) // this week's folder
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(folder.Slug, len(folder.Pages), "pages")

	stores, err := client.Stores().ByPostalCode(ctx, "1012 JS") // nearest stores with opening hours
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(stores[0].Name)

	page, err := client.Catalogue().Category(ctx, "/h/groenten-fruit/h10071012")
	if err != nil {
		log.Fatal(err)
	}

	for _, item := range page.Items {
		fmt.Printf("%s: %.2f EUR\n", item.Title, float64(item.PriceCents)/100)
	}

	offers, err := client.Offers().Current(ctx) // Lidl Plus prices and markdowns from the food categories
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(len(offers), "offers")
}
```

## What it can do

| Accessor | Methods | Source |
|---|---|---|
| `Leaflets()` | `Current(ctx, time)` and `CurrentOn(ctx, "YYYY-MM-DD")` (the main folder of an ISO week), `Get(ctx, slug)` | folder service |
| `Stores()` | `Near(ctx, lat, lon, ...)`, `ByPostalCode(ctx, code, ...)` (geocoded with the open PDOK service), `Get(ctx, objectNumber)`, `Page(ctx, path)` (store page details) | stores gateway, store pages |
| `Catalogue()` | `Category(ctx, path)` (the first batch of tiles), `Product(ctx, path)` (JSON-LD of a product page) | lidl.nl pages |
| `Offers()` | `Current(ctx, categories...)`, `DefaultCategories()` | derived from the category tiles |

Results are typed values (`Leaflet`, `Store`, `CategoryPage`, `CatalogueItem`, `Product`, `Offer`, ...) that encode to JSON in a stable key order. Prices are integer cents. Numbers that Lidl writes as decimals (coordinates, distances, ratings) keep their upstream form in a `Number`.

## Limits you should know

- The catalogue is partial. Lidl serves the first batch of tiles of a category (4 to 75 items); paging, search and sorting are disallowed by `robots.txt` and are not offered. `Offers().Current` is "offers visible in the catalogue", not a complete list. The folder's key words and alt text are the complete textual source of the week's offers.
- The Lidl Plus app (coupons, digital receipts) needs a login and is not supported. There is no search, no nutrition or allergen data, no basket or any other write.
- The store API needs a public key that Lidl embeds in its own website. The client finds it once per client from the public script and keeps it in memory only; you can also pass it with `WithStoresAPIKey`. See [Data sources](docs/data-sources.md).

## Safety notes

- Everything is anonymous and read-only. There is no login, no cookie, no write and no way to fetch an arbitrary URL: page paths are checked against fixed patterns that stay inside what `robots.txt` allows.
- The client does not work around blocks. A 403 or a bot challenge fails with reason `access_denied` and is never retried. Requests are spaced (default 500 ms) and use an honest `User-Agent` that names this package.
- The store API key is never logged, put in an error message, printed by `%v`, `%+v` or `%#v` of the client, its configuration or a request, or written to disk.
- Run the live tests only deliberately: they make about 15 real requests.

## Errors

Every failure is an `*lidl.Error` with a `Reason`, a safe `Message`, an optional HTTP `Status` and an optional `RetryAfter`:

```go
folder, err := client.Leaflets().Get(ctx, "hah-wk01-2099")

switch {
case errors.Is(err, lidl.ErrNotFound):
	fmt.Println("No such folder")
case errors.Is(err, lidl.ErrRateLimited):
	var apiErr *lidl.Error
	if errors.As(err, &apiErr) && apiErr.HasRetryAfter {
		fmt.Println("Retry in", apiErr.RetryAfter)
	}
case err != nil:
	reason, _ := lidl.ReasonOf(err)
	fmt.Println(reason, err)
default:
	fmt.Println(folder.Title)
}
```

## Testing your code

The `lidltest` package wires a real client to a scripted transport and a clock that records sleeps:

```go
h := lidltest.NewHarness(t)
h.SeedPage(lidltest.CategoryPage("Groenten & fruit",
	lidltest.Tile(1, lidltest.TileOptions{Title: "Avocado", Price: 1.99, LidlPlusPrice: 1.49}),
))

offers, err := h.Client.Offers().Current(ctx, "/h/groenten-fruit/h10071012")
```

See [Testing](docs/testing.md).

## Documentation

- **[Introduction](docs/introduction.md)**: scope and the deviations from the shared specification
- **[Installation and setup](docs/installation-and-setup.md)**: options, the store key, the HTTP transport, the geocoder
- **[Usage](docs/usage.md)**: every accessor, data types, errors
- **[Data sources](docs/data-sources.md)**: what each source gives, the partial catalogue, key discovery, the `robots.txt` guard
- **[Resilience](docs/resilience.md)**: spacing, retries, `Retry-After`, blocks
- **[Testing](docs/testing.md)**: the `lidltest` fakes, golden files, live tests
- **[Changelog](docs/changelog.md)**

## Quality

`scripts/check.sh` runs the formatting, vet, lint, build, race tests, vulnerability and typo gates; `FULL=1` adds the 85% coverage floor. Fuzz targets cover the JSON decoder, text cleaning, page parsing and the `Retry-After` parser. Live tests are opt-in behind the `live` build tag.

## License

MIT, see [LICENSE.md](LICENSE.md).
