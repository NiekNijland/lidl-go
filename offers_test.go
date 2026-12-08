package lidl_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

func offerIDs(offers []lidl.Offer) []int {
	ids := make([]int, 0, len(offers))
	for index := range offers {
		ids = append(ids, offers[index].ID)
	}

	return ids
}

func TestOffersSplitLidlPlusMarkdownAndPlainItems(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("A",
		lidltest.Tile(1, lidltest.TileOptions{Title: "Plain", Price: 1}),
		lidltest.Tile(2, lidltest.TileOptions{Title: "Plus", Price: 2, LidlPlusPrice: 1.5, Highlight: "-25%"}),
		lidltest.Tile(3, lidltest.TileOptions{Title: "Markdown", Price: 3, OldPrice: 4}),
		lidltest.Tile(4, lidltest.TileOptions{Title: "Both", Price: 3, LidlPlusPrice: 2, OldPrice: 4, Highlight: "Deal"}),
		lidltest.Tile(5, lidltest.TileOptions{Title: "Higher old price", Price: 3, OldPrice: 2}),
	))

	offers, err := h.Client.Offers().Current(context.Background(), groentenFruit)

	mustNoError(t, err)

	if !slices.Equal(offerIDs(offers), []int{2, 3, 4}) {
		t.Fatalf("ids %v", offerIDs(offers))
	}

	equal(t, offers[0].Kind, lidl.OfferKindLidlPlus)
	equal(t, offers[0].PriceCents, 150)
	equal(t, *offers[0].PreviousPriceCents, 200)
	equal(t, *offers[0].DiscountPercent, 25)
	equal(t, offers[0].CategoryPath, groentenFruit)
	equal(t, *offers[0].ValidUntil, "2026-12-13T22:59:59Z")
	equal(t, *offers[0].Packaging, "2 Stk.")
	equal(t, offers[1].Kind, lidl.OfferKindMarkdown)
	equal(t, offers[1].PriceCents, 300)
	equal(t, *offers[1].PreviousPriceCents, 400)
	equal(t, *offers[1].DiscountPercent, 25)
	equal(t, offers[1].ValidFrom == nil, true)
	equal(t, offers[2].Kind, lidl.OfferKindLidlPlus)
	equal(t, offers[2].PriceCents, 200)
	equal(t, *offers[2].PreviousPriceCents, 300)
	equal(t, *offers[2].DiscountPercent, 33)
	equal(t, string(lidl.OfferKindLidlPlus), "lidl_plus")
	equal(t, string(lidl.OfferKindMarkdown), "markdown")
}

func TestALidlPlusPackagingFallsBackToTheTilePackaging(t *testing.T) {
	t.Parallel()

	plain := tile(1, map[string]any{"lidlPlus": []any{map[string]any{"price": map[string]any{"price": 0.5}}}})
	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("A", plain))

	offers, err := h.Client.Offers().Current(context.Background(), groentenFruit)

	mustNoError(t, err)
	equal(t, *offers[0].Packaging, "2 Stk.")
	equal(t, offers[0].ValidFrom == nil, true)
}

func TestAZeroRegularPriceGivesNoComputedPercentage(t *testing.T) {
	t.Parallel()

	free := tile(1, map[string]any{
		"price":    map[string]any{"price": 0},
		"lidlPlus": []any{map[string]any{"price": map[string]any{"price": 0.5}, "highlightText": "Deal"}},
	})
	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("A", free))

	offers, err := h.Client.Offers().Current(context.Background(), groentenFruit)

	mustNoError(t, err)
	equal(t, offers[0].DiscountPercent == nil, true)
	equal(t, *offers[0].PreviousPriceCents, 0)
}

func TestCategoriesAreFetchedInOrderAndTheFirstCategoryWinsDuplicates(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("A", lidltest.Tile(1, lidltest.TileOptions{Title: "One", Price: 1, LidlPlusPrice: 0.5})))
	h.SeedPage(lidltest.CategoryPage("B",
		lidltest.Tile(1, lidltest.TileOptions{Title: "One again", Price: 1, LidlPlusPrice: 0.4}),
		lidltest.Tile(2, lidltest.TileOptions{Title: "Two", Price: 1, LidlPlusPrice: 0.5}),
	))

	offers, err := h.Client.Offers().Current(context.Background(), groentenFruit, "https://www.lidl.nl"+kaasZuivel)

	mustNoError(t, err)
	equal(t, len(offers), 2)
	equal(t, offers[0].Title, "One")
	equal(t, offers[1].Title, "Two")
	equal(t, offers[0].CategoryPath, groentenFruit)
	equal(t, offers[1].CategoryPath, kaasZuivel)

	if !slices.Equal(h.Transport.URLs(), []string{"https://www.lidl.nl" + groentenFruit, "https://www.lidl.nl" + kaasZuivel}) {
		t.Fatalf("urls %v", h.Transport.URLs())
	}

	sleeps(t, h, ms(500)...)
}

func TestADuplicateThatIsNotAnOfferDoesNotShadowALaterOffer(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("A", lidltest.Tile(1, lidltest.TileOptions{Title: "Plain", Price: 1})))
	h.SeedPage(lidltest.CategoryPage("B", lidltest.Tile(1, lidltest.TileOptions{Title: "Deal", Price: 1, LidlPlusPrice: 0.5})))

	offers, err := h.Client.Offers().Current(context.Background(), groentenFruit, kaasZuivel)

	mustNoError(t, err)
	equal(t, len(offers), 1)
	equal(t, offers[0].Title, "Deal")
	equal(t, offers[0].CategoryPath, kaasZuivel)
}

func TestTheDefaultCategoriesAreFetchedWhenNoneAreGiven(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	h.Transport.Always(lidltest.StoresPath, lidltest.JSON(200, emptyItems))

	for range lidl.DefaultCategories() {
		h.SeedPage(lidltest.CategoryPage("X"))
	}

	offers, err := h.Client.Offers().Current(context.Background())

	mustNoError(t, err)
	equal(t, len(offers), 0)
	equal(t, offers != nil, true)
	equal(t, len(h.Transport.Requests()), 14)

	want := make([]string, 0, 14)
	for _, path := range lidl.DefaultCategories() {
		want = append(want, "https://www.lidl.nl"+path)
	}

	if !slices.Equal(h.Transport.URLs(), want) {
		t.Fatalf("urls %v", h.Transport.URLs())
	}
}

func TestTheDefaultCategoriesAreValidDistinctPathsAndACopy(t *testing.T) {
	t.Parallel()

	paths := lidl.DefaultCategories()
	equal(t, len(paths), 14)

	pattern := regexp.MustCompile(`^/h/[a-z0-9-]{1,100}/h\d{5,10}$`)
	seen := map[string]bool{}

	for _, path := range paths {
		equal(t, pattern.MatchString(path), true)
		equal(t, seen[path], false)

		seen[path] = true
	}

	paths[0] = "changed"
	equal(t, lidl.DefaultCategories()[0], groentenFruit)
}

func TestInvalidCategoryListsFailBeforeAnyIO(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	ctx := context.Background()

	repeated := slices.Repeat([]string{groentenFruit}, 21)
	distinct := make([]string, 0, 21)

	for index := range 21 {
		distinct = append(distinct, "/h/cat-"+strings.Repeat("a", index%3)+"/h"+string(rune('1'+index%9))+"2345"+string(rune('0'+index/9)))
	}

	cases := [][]string{
		{groentenFruit, groentenFruit},
		{groentenFruit, "https://www.lidl.nl" + groentenFruit},
		{"/h/a/h1"},
		{groentenFruit + "?x=1"},
		repeated,
	}

	for _, categories := range cases {
		_, err := h.Client.Offers().Current(ctx, categories...)

		requireReason(t, err, lidl.ReasonInvalidArgument)
	}

	_, err := h.Client.Offers().Current(ctx, distinct...)
	equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "Supply 1 to 20 category paths.")

	_, err = h.Client.Offers().Current(ctx, groentenFruit, groentenFruit)
	equal(t, expectReason(t, err, lidl.ReasonInvalidArgument).Message, "Category paths must be distinct.")

	equal(t, len(h.Transport.Requests()), 0)
}

func TestTwentyDistinctCategoriesAreAccepted(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	paths := make([]string, 0, 20)

	for index := range 20 {
		paths = append(paths, "/h/cat-"+string(rune('a'+index))+"/h"+string(rune('1'+index%9))+"23456")
		h.SeedPage(lidltest.CategoryPage("X"))
	}

	_, err := h.Client.Offers().Current(context.Background(), paths...)

	mustNoError(t, err)
	equal(t, len(h.Transport.Requests()), 20)
}

func TestAFailingCategoryFailsTheWholeCall(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedPage(lidltest.CategoryPage("A", lidltest.Tile(1, lidltest.TileOptions{Title: "One", Price: 1, LidlPlusPrice: 0.5})))
	h.Transport.Queue(lidltest.HTML(404, ""))

	offers, err := h.Client.Offers().Current(context.Background(), groentenFruit, kaasZuivel)

	requireReason(t, err, lidl.ReasonNotFound)
	equal(t, offers == nil, true)
}
