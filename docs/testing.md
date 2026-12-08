---
title: Testing
weight: 6
---

## In your application

`lidltest.NewHarness` builds a real `*lidl.Client` wired to a scripted transport and a clock that records sleeps, so your code runs through the real validation, store key handling and resilience layers without network or sleeping:

```go
func TestMyCode(t *testing.T) {
	h := lidltest.NewHarness(t) // uses the fake store key test-key-000000000000000000000000

	h.SeedLeaflet(lidltest.Flyer("folder-id", "07/12 - 13/12"))
	h.SeedMissingLeaflet() // the next folder request is not_found
	h.SeedStores(lidltest.StoreItem("NL00135", "Amsterdam"))
	h.SeedGeocode(52.3729, 4.8941) // postal code lookup
	h.SeedPage(lidltest.CategoryPage("Groenten & fruit",
		lidltest.Tile(1, lidltest.TileOptions{Title: "Avocado", Price: 1.99, LidlPlusPrice: 1.49}),
	))
	h.SeedPage(lidltest.ProductPage(11150915, "Avocado ready to eat"))
	h.SeedPage(lidltest.StorePage("Amsterdam"))
	h.Transport.On(lidltest.LeafletPath, lidltest.Fail(lidltest.ErrConnection), lidltest.JSON(200, `{"success":true}`))

	// ... exercise your code with h.Client ...

	h.Transport.Requests() // recorded requests (method, url, headers)
	h.Clock.Sleeps()       // exact sleep durations, nothing is slept
}
```

- `FakeTransport` replays scripted replies: `On(path, ...)` per path, `Queue(...)` for any path, `Always(path, reply)` as a fixed fallback. A request without a reply fails with `ErrNoReply` instead of reaching the network. Replies are built with `JSON`, `HTML`, `Script`, `Redirect`, `Respond`, `Fail` and `ReplyFunc`.
- `FakeClock` records sleeps instead of sleeping and advances its time (`Advance` simulates a slow request, `SetNow` moves the time).
- The factories (`Flyer`, `StoreItem`, `Tile`, `CategoryPage`, `ProductPage`, `StorePage`, `JSONLDPage`) build bodies in the shape lidl.nl serves them.
- Extra options passed to `NewHarness` are applied last, for example `lidl.WithRequestInterval(0)` or `lidl.WithStoresAPIKey("")` to exercise key discovery.

In your own code, depend on a small interface of the accessors you use, or build the client with `WithTransport`, `WithClock` and `WithGeocoder`.

## This package's tests

```bash
scripts/check.sh            # module tidy, format, vet, lint, build, race tests, govulncheck, typos
FULL=1 scripts/check.sh     # plus the 85% coverage floor
go test -fuzz=FuzzCleanText -fuzztime=30s .
```

The suite covers the transport and its resilience rules (exact sleep sequences, request spacing, long `Retry-After` returned not slept, challenges and 403 never retried, the size limit), store key discovery and rediscovery, the store key never appearing in errors or printed values, every resource (leaflets, stores, catalogue, offers), the path guards and redirect policy, the geocoder, configuration, the fakes and the golden files. Fuzz targets: `FuzzParse` (JSON decoder), `FuzzCleanText`, `FuzzDecodeEntities`, `FuzzPagePieces`, `FuzzUnescapeLineSeparators`, `FuzzCents`, `FuzzAmsterdamDate` and the `Retry-After` parser.

### Fixtures

`testdata/` holds real public captures of December 2026 (folder, stores, category pages, product pages, a store page, a PDOK answer and the error bodies). They are not edited or re-recorded; the unit tests map them through the real client.

### Golden files

`golden/` contains canonical JSON produced from the fixtures through the real client: `leaflet.json`, `stores-near.json`, `store.json`, `store-page.json`, `category-groenten-fruit.json`, `category-kaas-zuivel-eieren.json`, `category-nonfood.json`, `product-food.json`, `product-nonfood.json`, `offers.json` and `geocode.json`. Keys are camelCase in declaration order, 2-space indent, UTF-8 with unescaped slashes and unicode, numbers keep their upstream form, trailing newline. `TestGoldenFiles` asserts that the implementation reproduces them byte for byte. The other ports produce the same files; regenerate with `LIDL_UPDATE_GOLDEN=1 go test -run Golden .` only for an intended change and review the diff.

### Live tests

Live tests are opt-in and never run by default:

```bash
LIDL_LIVE_TESTS=1 go test -tags live -run 'TestLive$' -count=1 -p 1 .
```

They are anonymous and read-only, use the default honest `User-Agent` and a request spacing of 1.5 seconds with extra pauses, and make about 15 requests: the current folder, stores near Amsterdam (including key discovery), a postal code lookup, a store page, a category and one of its products, offers from two categories, a redirected category slug and an unknown id. No credentials are read from the repository or the environment. If Lidl blocks a request, the run stops; do not retry. The GitHub workflow `Live Tests` runs the same thing manually.
