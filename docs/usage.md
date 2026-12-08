---
title: Usage
weight: 3
---

All methods are read-only and anonymous. Invalid input fails with `invalid_argument` before any request is made.

## Folder (leaflets)

```go
folder, err := client.Leaflets().Current(ctx, time.Time{})            // the main folder of this ISO week (Europe/Amsterdam)
folder, err = client.Leaflets().CurrentOn(ctx, "2026-12-24")           // the week of a date
folder, err = client.Leaflets().Current(ctx, time.Now().AddDate(0, 0, 7))
special, err := client.Leaflets().Get(ctx, "special-deluxe-kerst-2026")

folder.Slug                 // hah-wk50-2026
*folder.Title               // 07/12 - 13/12
*folder.Pages[0].AltText    // complete textual description of the page
*folder.Pages[0].KeyWords
folder.Products             // linked non-food products ([]LeafletProduct), in upstream order
folder.Related              // related folders ([]RelatedLeaflet)
```

The week slug is `hah-wk<WW>-<YYYY>` (ISO week and ISO year). A week without a published folder is `not_found` ("No folder is published for this week."). Slugs match `^[a-z0-9][a-z0-9-]{2,79}$`. A time is converted to the calendar date in Europe/Amsterdam first.

## Stores

```go
stores, err := client.Stores().Near(ctx, 52.3676, 4.9041, lidl.RadiusKm(5), lidl.Limit(10))
stores, err = client.Stores().ByPostalCode(ctx, "1012 JS")
store, err := client.Stores().Get(ctx, "NL00135")
page, err := client.Stores().Page(ctx, "/s/nl-NL/winkel/amsterdam/hemonylaan-25a/")

store.Name                       // Amsterdam
store.DistanceKm                 // set for searches, nil for Get
store.OpeningDays[0].Ranges      // the next days with their time ranges and reason
store.RegularHours               // monday...sunday, or nil
store.Services                   // ["shopNGo", "lidlPlus", "bake"]
```

Bounds: latitude -90 to 90, longitude -180 to 180, radius 1 to 50 km, limit 1 to 250, postal code `^[1-9][0-9]{3} ?[A-Za-z]{2}$`, store object number `^NL[0-9]{5}$`. An unknown store or postal code is `not_found`. Searches and `Get` need the store API key ([Data sources](data-sources.md)); `Page` does not.

`RegularHours` encodes as an object keyed by weekday in upstream order (`{}` when Lidl sends none, `null` when the field is absent); use `RegularHours.Ranges("monday")` to read a day.

## Catalogue

```go
page, err := client.Catalogue().Category(ctx, "/h/groenten-fruit/h10071012")

for _, item := range page.Items {
	fmt.Println(item.Title, item.PriceCents, item.LidlPlus != nil)
}

product, err := client.Catalogue().Product(ctx, "/p/avocado-ready-to-eat/p11150915")
```

Paths can also be given as full `https://www.lidl.nl/...` URLs. Category paths match `/h/<slug>/h<id>` and product paths `/p/<slug>/p<id>`. Lidl redirects a category with an outdated slug to the current one and answers 404 for an unknown id; the client follows the redirect.

A category page holds only the first batch of tiles (4 to 75 items). Items are de-duplicated by product id, the first tile wins. `InStoreOnly` is false for tiles that can also be ordered online. A tile without a numeric product id, title or price means the page layout changed (`invalid_response`).

## Offers

```go
offers, err := client.Offers().Current(ctx)                                  // the 14 default food categories
offers, err = client.Offers().Current(ctx, "/h/groenten-fruit/h10071012")   // 1 to 20 distinct category paths
paths := lidl.DefaultCategories()

for _, offer := range offers {
	fmt.Println(offer.Kind, offer.Title, offer.PriceCents, "was", *offer.PreviousPriceCents)
}
```

The categories are fetched one after another, with the request spacing in between. An offer is a Lidl Plus price (`Kind` `lidl_plus`, wins over a markdown) or a markdown (`markdown`: a previous price above the current one). The first category wins duplicates. If one category fails the whole call fails.

## JSON

Every result value has `json` tags in the key order of the shared specification. `lidl.CanonicalJSON(value)` gives the byte-exact form used by `golden/`: two-space indent, UTF-8, nothing escaped beyond what JSON requires (also not U+2028 and U+2029), numbers in the form Lidl wrote them and a trailing newline.

## Errors

See [Resilience](resilience.md#errors) for the reasons. Use `errors.Is(err, lidl.ErrNotFound)` (one sentinel per reason), `errors.As(err, &apiErr)` for the fields, or `lidl.ReasonOf(err)`.
