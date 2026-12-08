//go:build live

package lidl_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
)

const (
	livePause    = 2 * time.Second
	liveInterval = 1500 * time.Millisecond
	liveTimeout  = 3 * time.Minute
)

func liveClient(t *testing.T) *lidl.Client {
	t.Helper()

	if os.Getenv("LIDL_LIVE_TESTS") != "1" {
		t.Skip("set LIDL_LIVE_TESTS=1 to run the live tests")
	}

	client, err := lidl.New(lidl.WithRequestInterval(liveInterval))
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}

	return client
}

// stopOnBlock ends the whole run when Lidl answers with a block or a challenge.
func stopOnBlock(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		return
	}

	if errors.Is(err, lidl.ErrAccessDenied) || errors.Is(err, lidl.ErrRateLimited) {
		t.Fatalf("Lidl blocked or limited the request, stopping: %v", err)
	}
}

func TestLive(t *testing.T) { //nolint:paralleltest // the steps run in order against one client and one request budget
	client := liveClient(t)

	ctx, cancel := context.WithTimeout(context.Background(), liveTimeout)
	defer cancel()

	var firstProduct string

	steps := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"leaflets current", func(t *testing.T) {
			t.Helper()

			leaflet, err := client.Leaflets().Current(ctx, time.Time{})
			stopOnBlock(t, err)
			mustNoError(t, err)

			if len(leaflet.Pages) == 0 || leaflet.Slug == "" {
				t.Fatalf("unexpected folder %+v", leaflet.Slug)
			}

			t.Logf("folder %s with %d pages and %d products", leaflet.Slug, len(leaflet.Pages), len(leaflet.Products))
		}},
		{"stores near Amsterdam (key discovery)", func(t *testing.T) {
			t.Helper()

			stores, err := client.Stores().Near(ctx, 52.3676, 4.9041, lidl.RadiusKm(5), lidl.Limit(3))
			stopOnBlock(t, err)
			mustNoError(t, err)

			if len(stores) == 0 {
				t.Fatal("expected stores near Amsterdam")
			}

			t.Logf("nearest store %s %s", stores[0].ID, stores[0].Name)
		}},
		{"stores by postal code", func(t *testing.T) {
			t.Helper()

			stores, err := client.Stores().ByPostalCode(ctx, "1012 JS", lidl.Limit(2))
			stopOnBlock(t, err)
			mustNoError(t, err)

			if len(stores) == 0 {
				t.Fatal("expected stores for 1012 JS")
			}
		}},
		{"store page", func(t *testing.T) {
			t.Helper()

			page, err := client.Stores().Page(ctx, "/s/nl-NL/winkel/amsterdam/hemonylaan-25a/")
			stopOnBlock(t, err)
			mustNoError(t, err)

			if page.Name == nil {
				t.Fatal("expected a store name")
			}
		}},
		{"catalogue category", func(t *testing.T) {
			t.Helper()

			page, err := client.Catalogue().Category(ctx, groentenFruit)
			stopOnBlock(t, err)
			mustNoError(t, err)

			if len(page.Items) == 0 {
				t.Fatal("expected tiles")
			}

			for index := range page.Items {
				if page.Items[index].URL != nil {
					firstProduct = *page.Items[index].URL

					break
				}
			}

			t.Logf("%d tiles, first %q", len(page.Items), page.Items[0].Title)
		}},
		{"catalogue product", func(t *testing.T) {
			t.Helper()

			if firstProduct == "" {
				t.Skip("no product url from the category")
			}

			product, err := client.Catalogue().Product(ctx, firstProduct)
			stopOnBlock(t, err)
			mustNoError(t, err)

			if product.ID == 0 || product.Title == "" {
				t.Fatalf("unexpected product %+v", product)
			}
		}},
		{"offers over two categories", func(t *testing.T) {
			t.Helper()

			offers, err := client.Offers().Current(ctx, kaasZuivel, "/h/vers-brood/h10096088")
			stopOnBlock(t, err)
			mustNoError(t, err)

			t.Logf("%d offers", len(offers))
		}},
		{"category slug redirect", func(t *testing.T) {
			t.Helper()

			page, err := client.Catalogue().Category(ctx, "/h/groenten-en-fruit/h10071012")
			stopOnBlock(t, err)
			mustNoError(t, err)

			t.Logf("redirect followed, %d tiles", len(page.Items))
		}},
		{"unknown category id is not found", func(t *testing.T) {
			t.Helper()

			_, err := client.Catalogue().Category(ctx, "/h/groenten-fruit/h99999999")
			stopOnBlock(t, err)
			requireReason(t, err, lidl.ReasonNotFound)
		}},
	}

	for _, step := range steps { //nolint:paralleltest // the steps run in order against one client and one request budget
		time.Sleep(livePause)
		t.Run(step.name, step.run)
	}
}
