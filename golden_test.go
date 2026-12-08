package lidl_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

func assertGolden(t *testing.T, name string, value any) {
	t.Helper()

	actual, err := lidl.CanonicalJSON(value)
	if err != nil {
		t.Fatalf("encoding %s: %v", name, err)
	}

	path := filepath.Join("golden", name)

	if os.Getenv("LIDL_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, actual, 0o600); err != nil {
			t.Fatalf("writing golden %s: %v", name, err)
		}

		return
	}

	expected, err := os.ReadFile(path) //nolint:gosec // golden path
	if err != nil {
		t.Fatalf("reading golden %s: %v", name, err)
	}

	if !bytes.Equal(expected, actual) {
		t.Errorf("golden %s differs from the implementation output", name)
	}
}

func jsonHarness(t *testing.T, path, fixture string) *lidltest.Harness {
	t.Helper()

	h := newHarness(t)
	h.Transport.On(path, lidltest.JSON(200, readFixture(t, fixture)))

	return h
}

func pageHarness(t *testing.T, fixtures ...string) *lidltest.Harness {
	t.Helper()

	h := newHarness(t)

	for _, fixture := range fixtures {
		h.Transport.Queue(lidltest.HTML(200, readFixture(t, fixture)))
	}

	return h
}

func TestGoldenFiles(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	cases := []struct {
		golden string
		call   func(t *testing.T) (any, error)
	}{
		{"leaflet.json", func(t *testing.T) (any, error) {
			t.Helper()

			return jsonHarness(t, lidltest.LeafletPath, "flyer-hah-wk50-2026.json").Client.Leaflets().Get(ctx, "hah-wk50-2026")
		}},
		{"stores-near.json", func(t *testing.T) (any, error) {
			t.Helper()

			return jsonHarness(t, lidltest.StoresPath, "stores-nearby.json").Client.Stores().Near(ctx, 52.3676, 4.9041, lidl.RadiusKm(5), lidl.Limit(3))
		}},
		{"store.json", func(t *testing.T) (any, error) {
			t.Helper()

			return jsonHarness(t, lidltest.StoresPath, "store-single-NL00135.json").Client.Stores().Get(ctx, "NL00135")
		}},
		{"store-page.json", func(t *testing.T) (any, error) {
			t.Helper()

			return pageHarness(t, "store-page-amsterdam-hemonylaan-25a.html").Client.Stores().Page(ctx, "/s/nl-NL/winkel/amsterdam/hemonylaan-25a/")
		}},
		{"category-groenten-fruit.json", func(t *testing.T) (any, error) {
			t.Helper()

			return pageHarness(t, "category-groenten-fruit.html").Client.Catalogue().Category(ctx, groentenFruit)
		}},
		{"category-kaas-zuivel-eieren.json", func(t *testing.T) (any, error) {
			t.Helper()

			return pageHarness(t, "category-kaas-zuivel-eieren.html").Client.Catalogue().Category(ctx, kaasZuivel)
		}},
		{"category-nonfood.json", func(t *testing.T) (any, error) {
			t.Helper()

			return pageHarness(t, "category-nonfood-vershoudbakjes.html").Client.Catalogue().Category(ctx, "/h/vershoudbakjes-en-voorraadpotten/h10070711")
		}},
		{"product-food.json", func(t *testing.T) (any, error) {
			t.Helper()

			return pageHarness(t, "product-food-11150915.html").Client.Catalogue().Product(ctx, "/p/avocado-ready-to-eat/p11150915")
		}},
		{"product-nonfood.json", func(t *testing.T) (any, error) {
			t.Helper()

			return pageHarness(t, "product-nonfood-100395734.html").Client.Catalogue().Product(ctx, "/p/livarno-home-kunstkerstboom-180-cm/p100395734")
		}},
		{"offers.json", func(t *testing.T) (any, error) {
			t.Helper()

			h := pageHarness(t, "category-groenten-fruit.html", "category-kaas-zuivel-eieren.html")

			return h.Client.Offers().Current(ctx, groentenFruit, kaasZuivel)
		}},
		{"geocode.json", func(t *testing.T) (any, error) {
			t.Helper()

			return jsonHarness(t, lidltest.GeocoderPath, "pdok-postcode-1012JS.json").Client.Geocoder().Locate(ctx, "1012JS")
		}},
	}

	for _, test := range cases {
		t.Run(test.golden, func(t *testing.T) {
			t.Parallel()

			value, err := test.call(t)
			mustNoError(t, err)

			assertGolden(t, test.golden, value)
		})
	}
}
