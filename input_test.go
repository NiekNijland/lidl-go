package lidl_test

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

func TestHostileCategoryPathsAreRejected(t *testing.T) {
	t.Parallel()

	hostile := []string{
		"https://www.lidl.nl@evil.example/h/groenten-fruit/h10071012",
		"https://www.lidl.nl/h/groenten-fruit/h10071012?offset=48",
		"https://www.lidl.nl",
		"/q/search?q=melk",
		"/user-api/profile",
		"/h/../user-api/h10071012",
		"/h/a%2Fb/h10071012",
		"/h/groenten fruit/h10071012",
		`/h/groenten\fruit/h10071012`,
		"/p/avocado-ready-to-eat/p11150915",
		"/s/nl-NL/winkel/amsterdam/hemonylaan-25a/",
		"/h/groenten-fruit/h10071012\x00",
		"\n/h/groenten-fruit/h10071012",
		"/H/groenten-fruit/h10071012",
		"/h/groenten-fruit/H10071012",
		"/h/groenten-fruit/h1007",
		"/h/groenten-fruit/h10071012345",
		"/h//h10071012",
		"HTTPS://www.lidl.nl/h/groenten-fruit/h10071012",
		"https://WWW.lidl.nl/h/groenten-fruit/h10071012",
	}

	for _, path := range hostile {
		h := newHarness(t)

		_, err := h.Client.Catalogue().Category(context.Background(), path)

		requireReason(t, err, lidl.ReasonInvalidArgument)
		equal(t, len(h.Transport.Requests()), 0)
	}
}

func TestValidPathsAndURLsAreNormalisedToThePath(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"/h/groenten-fruit/h10071012":                    "/h/groenten-fruit/h10071012",
		"https://www.lidl.nl/h/groenten-fruit/h10071012": "/h/groenten-fruit/h10071012",
		"/h/a/h12345": "/h/a/h12345",
		"/h/" + strings.Repeat("a", 100) + "/h1234567890":    "/h/" + strings.Repeat("a", 100) + "/h1234567890",
		"https://www.lidl.nl/h/kaas-zuivel-eieren/h10095761": "/h/kaas-zuivel-eieren/h10095761",
	}

	for input, want := range cases {
		h := newHarness(t)
		h.SeedPage(lidltest.CategoryPage("X"))

		_, err := h.Client.Catalogue().Category(context.Background(), input)

		mustNoError(t, err)
		equal(t, h.Transport.Requests()[0].Path(), want)
	}
}

func TestValidProductPaths(t *testing.T) {
	t.Parallel()

	for _, path := range []string{avocadoProduct, "https://www.lidl.nl" + avocadoProduct, "/p/a/p123456", "/p/a/p123456789012"} {
		h := newHarness(t)
		h.SeedPage(lidltest.ProductPage(11150915, "Avocado"))

		_, err := h.Client.Catalogue().Product(context.Background(), path)

		mustNoError(t, err)
	}
}

func TestStorePageBoundaries(t *testing.T) {
	t.Parallel()

	for _, path := range []string{storePage, "/s/nl-NL/winkel/a/b", "/s/nl-NL/winkel/" + strings.Repeat("a", 80) + "/" + strings.Repeat("b", 80) + "/"} {
		h := newHarness(t)
		h.SeedPage(lidltest.StorePage("X"))

		_, err := h.Client.Stores().Page(context.Background(), path)

		mustNoError(t, err)
	}

	h := newHarness(t)

	_, err := h.Client.Stores().Page(context.Background(), "/s/nl-NL/winkel/"+strings.Repeat("a", 81)+"/b/")

	requireReason(t, err, lidl.ReasonInvalidArgument)
}

func TestBoundsOfCoordinatesRadiusAndLimit(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	h.Transport.Always(lidltest.StoresPath, lidltest.JSON(200, emptyItems))

	ctx := context.Background()

	for _, point := range [][2]float64{{90, 180}, {-90, -180}, {0, 0}} {
		_, err := h.Client.Stores().Near(ctx, point[0], point[1], lidl.RadiusKm(1), lidl.Limit(250))

		mustNoError(t, err)
	}

	for _, invalid := range [][2]float64{{91, 0}, {0, 181}, {-91, 0}, {0, -181}} {
		_, err := h.Client.Stores().Near(ctx, invalid[0], invalid[1])

		requireReason(t, err, lidl.ReasonInvalidArgument)
	}

	_, err := h.Client.Stores().Near(ctx, 52, 4, lidl.RadiusKm(-1))
	requireReason(t, err, lidl.ReasonInvalidArgument)

	infinite := math.Inf(1)
	_, err = h.Client.Stores().Near(ctx, infinite, 4)
	requireReason(t, err, lidl.ReasonInvalidArgument)
	_, err = h.Client.Stores().Near(ctx, 4, -infinite)
	requireReason(t, err, lidl.ReasonInvalidArgument)
}

func TestCategoryListsAreNormalised(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	h.SeedPage(lidltest.CategoryPage("A"))
	h.SeedPage(lidltest.CategoryPage("B"))

	_, err := h.Client.Offers().Current(context.Background(), "/h/a/h12345", "https://www.lidl.nl/h/b/h12346")

	mustNoError(t, err)

	if !slices.Equal(h.Transport.URLs(), []string{"https://www.lidl.nl/h/a/h12345", "https://www.lidl.nl/h/b/h12346"}) {
		t.Fatalf("urls %v", h.Transport.URLs())
	}
}
