package lidltest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

func request(path string) *lidl.Request {
	return &lidl.Request{Method: "GET", URL: "https://example.test" + path + "?a=1"}
}

func TestFakeTransportPrefersRoutesThenTheQueueThenFixedReplies(t *testing.T) {
	t.Parallel()

	transport := lidltest.NewFakeTransport()
	transport.On("/a", lidltest.JSON(200, "route"))
	transport.Queue(lidltest.HTML(200, "queued"))
	transport.Always("/a", lidltest.Respond(lidl.NewResponse(200, "fixed")))

	want := []string{"route", "queued", "fixed", "fixed"}

	for _, expected := range want {
		response, err := transport.Do(context.Background(), request("/a"))
		if err != nil {
			t.Fatal(err)
		}

		if string(response.Body) != expected {
			t.Fatalf("got %q, want %q", response.Body, expected)
		}
	}

	if len(transport.Requests()) != 4 || len(transport.RequestsTo("/a")) != 4 || len(transport.RequestsTo("/b")) != 0 {
		t.Fatal("unexpected recorded requests")
	}

	if urls := transport.URLs(); len(urls) != 4 || urls[0] != "https://example.test/a?a=1" {
		t.Fatalf("urls %v", urls)
	}
}

func TestFakeTransportAnswersWithFailuresFunctionsAndMissingReplies(t *testing.T) {
	t.Parallel()

	transport := lidltest.NewFakeTransport()
	transport.Queue(
		lidltest.Fail(lidltest.ErrConnection),
		lidltest.ReplyFunc(func(req *lidl.Request) (*lidl.Response, error) {
			return lidl.NewResponse(201, req.Path()), nil
		}),
		lidltest.Script(200, "js"),
		lidltest.Redirect(301, "/next"),
	)

	if _, err := transport.Do(context.Background(), request("/x")); !errors.Is(err, lidltest.ErrConnection) {
		t.Fatalf("got %v", err)
	}

	response, err := transport.Do(context.Background(), request("/x"))
	if err != nil || response.Status != 201 || string(response.Body) != "/x" {
		t.Fatalf("unexpected function reply %v %v", response, err)
	}

	script, _ := transport.Do(context.Background(), request("/x"))
	if script.Header("content-type") != "text/javascript" {
		t.Fatal("expected a script content type")
	}

	redirect, _ := transport.Do(context.Background(), request("/x"))
	if redirect.Status != 301 || redirect.Header("Location") != "/next" {
		t.Fatal("expected a redirect")
	}

	if _, err := transport.Do(context.Background(), request("/x")); !errors.Is(err, lidltest.ErrNoReply) {
		t.Fatalf("got %v", err)
	}
}

func TestFakeClockRecordsSleepsAndAdvances(t *testing.T) {
	t.Parallel()

	clock := lidltest.NewFakeClock()
	start := clock.Now()

	if !start.Equal(lidltest.DefaultNow) {
		t.Fatalf("start %v", start)
	}

	if err := clock.Sleep(context.Background(), 250*time.Millisecond); err != nil {
		t.Fatal(err)
	}

	clock.Advance(time.Second)

	if got := clock.Now().Sub(start); got != 1250*time.Millisecond {
		t.Fatalf("elapsed %v", got)
	}

	if sleeps := clock.Sleeps(); len(sleeps) != 1 || sleeps[0] != 250*time.Millisecond {
		t.Fatalf("sleeps %v", sleeps)
	}

	fixed := time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)
	clock.SetNow(fixed)

	if !clock.Now().Equal(fixed) || !lidltest.NewFakeClockAt(fixed).Now().Equal(fixed) {
		t.Fatal("SetNow and NewFakeClockAt must set the time")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := clock.Sleep(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}

	if len(clock.Sleeps()) != 1 {
		t.Fatal("a cancelled sleep must not be recorded")
	}
}

func TestTheHarnessWiresARealClientToTheFakes(t *testing.T) {
	t.Parallel()

	harness := lidltest.NewHarness(t)
	harness.SeedLeaflet(lidltest.Flyer("x", "Folder")).SeedStores(lidltest.StoreItem("NL00135", "Amsterdam")).SeedGeocode(52.1, 4.2)
	harness.SeedPage(lidltest.CategoryPage("Groente", lidltest.Tile(1, lidltest.TileOptions{})))

	ctx := context.Background()

	leaflet, err := harness.Client.Leaflets().Get(ctx, "hah-wk50-2026")
	if err != nil || leaflet.ID != "x" {
		t.Fatalf("leaflet %v %v", leaflet, err)
	}

	stores, err := harness.Client.Stores().ByPostalCode(ctx, "1012 JS")
	if err != nil || len(stores) != 1 {
		t.Fatalf("stores %v %v", stores, err)
	}

	page, err := harness.Client.Catalogue().Category(ctx, "/h/groenten-fruit/h10071012")
	if err != nil || len(page.Items) != 1 || page.Items[0].PriceCents != 199 {
		t.Fatalf("page %v %v", page, err)
	}

	if harness.Transport.Requests()[0].Header("x-apikey") != "" {
		t.Fatal("the leaflet call must not carry a key")
	}

	if len(harness.Clock.Sleeps()) != 3 {
		t.Fatalf("sleeps %v", harness.Clock.Sleeps())
	}

	missing := lidltest.NewHarness(t).SeedMissingLeaflet()

	if _, err = missing.Client.Leaflets().Get(ctx, "hah-wk50-2026"); !errors.Is(err, lidl.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	empty := lidltest.NewHarness(t).SeedStores()

	if got, err := empty.Client.Stores().Near(ctx, 52, 4); err != nil || len(got) != 0 {
		t.Fatalf("expected no stores, got %v %v", got, err)
	}
}

func TestExtraOptionsReplaceTheDefaults(t *testing.T) {
	t.Parallel()

	harness := lidltest.NewHarness(t, lidl.WithStoresAPIKey(""), lidl.WithRequestInterval(0))

	if harness.Client.Config().StoresAPIKey != "" || harness.Client.Config().RequestInterval != 0 {
		t.Fatal("options must apply last")
	}
}

func TestEveryFactoryBuildsSomethingTheClientMaps(t *testing.T) {
	t.Parallel()

	harness := lidltest.NewHarness(t)
	ctx := context.Background()

	harness.SeedPage(lidltest.ProductPage(11150915, "Avocado"))

	product, err := harness.Client.Catalogue().Product(ctx, "/p/avocado/p11150915")
	if err != nil || product.ID != 11150915 || product.InStoreOnly != true {
		t.Fatalf("product %v %v", product, err)
	}

	harness.SeedPage(lidltest.StorePage("Amsterdam"))

	page, err := harness.Client.Stores().Page(ctx, "/s/nl-NL/winkel/amsterdam/hemonylaan-25a/")
	if err != nil || page.Name == nil || len(page.OpeningHours) != 1 {
		t.Fatalf("store page %v %v", page, err)
	}

	tile := lidltest.Tile(5, lidltest.TileOptions{Title: "Banaan & co", LidlPlusPrice: 0.5, OldPrice: 2})
	harness.SeedPage(lidltest.CategoryPage("T", tile))

	category, err := harness.Client.Catalogue().Category(ctx, "/h/groenten-fruit/h10071012")
	if err != nil || category.Items[0].LidlPlus == nil || *category.Items[0].URL != "https://www.lidl.nl/p/banaan-co/p5" {
		t.Fatalf("category %v %v", category, err)
	}
}
