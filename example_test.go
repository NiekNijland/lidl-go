package lidl_test

import (
	"context"
	"fmt"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

type exampleTB struct{}

func (exampleTB) Helper() {}

func (exampleTB) Fatalf(format string, args ...any) { fmt.Printf(format+"\n", args...) }

func ExampleNew() {
	client, err := lidl.New(lidl.WithUserAgent("my-app/1.0 (+https://example.com/contact)"))
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(client.Config().UserAgent)
	// Output: my-app/1.0 (+https://example.com/contact)
}

func ExampleLeaflets_CurrentOn() {
	harness := lidltest.NewHarness(exampleTB{})
	harness.SeedLeaflet(lidltest.Flyer("folder-id", "Folder"))

	leaflet, err := harness.Client.Leaflets().CurrentOn(context.Background(), "2026-12-08")
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(leaflet.Slug, *leaflet.Title)
	// Output: hah-wk50-2026 Folder
}

func ExampleStores_Near() {
	harness := lidltest.NewHarness(exampleTB{})
	harness.SeedStores(lidltest.StoreItem("NL00135", "Amsterdam"))

	stores, err := harness.Client.Stores().Near(context.Background(), 52.37, 4.89, lidl.RadiusKm(10), lidl.Limit(3))
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(stores[0].ID, stores[0].Name)
	// Output: NL00135 Amsterdam
}

func ExampleOffers_Current() {
	harness := lidltest.NewHarness(exampleTB{})
	harness.SeedPage(lidltest.CategoryPage("Groente", lidltest.Tile(1, lidltest.TileOptions{Title: "Avocado", Price: 2, LidlPlusPrice: 1.5})))

	offers, err := harness.Client.Offers().Current(context.Background(), "/h/groenten-fruit/h10071012")
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(offers[0].Title, offers[0].Kind, offers[0].PriceCents)
	// Output: Avocado lidl_plus 150
}

func ExampleCanonicalJSON() {
	encoded, err := lidl.CanonicalJSON(lidl.Coordinates{Latitude: 52.37, Longitude: 4.89})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Print(string(encoded))
	// Output:
	// {
	//   "latitude": 52.37,
	//   "longitude": 4.89
	// }
}
