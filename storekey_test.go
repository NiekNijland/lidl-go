package lidl_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

const (
	discoveredKey = "fake00discovered00key0000000000a"
	rotatedKey    = "fake00rotated0000key00000000000b"
	indexPath     = "/s/nl-NL/winkel/"
	scriptPath    = "/s/storesearch-frontend/26_23_4/entry/index.js"
	emptyItems    = `{"items":[]}`
)

func discovering(t *testing.T, opts ...lidl.Option) *lidltest.Harness {
	t.Helper()

	return newHarness(t, append([]lidl.Option{lidl.WithStoresAPIKey("")}, opts...)...)
}

func indexReply() lidltest.Reply {
	return lidltest.HTML(200, `<html><head><link href="/s/storesearch-frontend/26_23_4/base.css"></head></html>`)
}

func scriptReply(key string) lidltest.Reply {
	return lidltest.Script(200, "const e={headers:{`x-apikey`,`"+key+"`,\"Content-Type\":\"application/json\"}};")
}

func unauthorized() lidltest.Reply {
	return lidltest.JSON(401, readFixtureText("stores-error-401.json"))
}

func readFixtureText(name string) string {
	content, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // test fixture path
	if err != nil {
		return ""
	}

	return string(content)
}

func nearAmsterdam(h *lidltest.Harness, latitude, longitude float64) ([]lidl.Store, error) {
	return h.Client.Stores().Near(context.Background(), latitude, longitude)
}

func TestTheKeyIsDiscoveredFromThePublicJavaScriptAndCached(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.Transport.On(indexPath, indexReply())
	h.Transport.On(scriptPath, scriptReply(discoveredKey))
	h.Transport.On(lidltest.StoresPath, lidltest.JSON(200, emptyItems), lidltest.JSON(200, emptyItems))

	_, err := nearAmsterdam(h, 52, 4)
	mustNoError(t, err)
	_, err = nearAmsterdam(h, 52.1, 4.1)
	mustNoError(t, err)

	const base = "https://live.api.schwarz/odj/stores-api/v2/myapi/stores-frontend/stores?limit=10&offset=0&country_code=NL&type=STORE&expand=GENERAL_HOURS&nearby="

	want := []string{
		"https://www.lidl.nl/s/nl-NL/winkel/",
		"https://www.lidl.nl/s/storesearch-frontend/26_23_4/entry/index.js",
		base + "52%2C4%3A5",
		base + "52.1%2C4.1%3A5",
	}

	if !slices.Equal(h.Transport.URLs(), want) {
		t.Fatalf("urls %v, want %v", h.Transport.URLs(), want)
	}

	requests := h.Transport.Requests()
	equal(t, requests[2].Header("x-apikey"), discoveredKey)
	equal(t, requests[3].Header("x-apikey"), discoveredKey)
	equal(t, requests[0].Header("Accept"), "text/html")
	equal(t, requests[1].Header("Accept"), "text/javascript")
	equal(t, requests[0].Header("x-apikey"), "")
	sleeps(t, h, ms(500, 500, 500)...)
}

func TestASuppliedKeyIsUsedAsIsAndNothingIsDiscovered(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedStores()

	_, err := nearAmsterdam(h, 52, 4)

	mustNoError(t, err)
	equal(t, len(h.Transport.Requests()), 1)
	equal(t, h.Transport.Requests()[0].Header("x-apikey"), lidltest.FakeStoresAPIKey)
}

func TestDiscoveryOnlyRunsForStoreCallsThatNeedAKey(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.SeedLeaflet(lidltest.Flyer("x", "t"))
	h.SeedPage(lidltest.CategoryPage("x"))
	h.SeedPage(lidltest.StorePage("Amsterdam"))
	h.SeedPage(lidltest.ProductPage(11150915, "Avocado"))

	ctx := context.Background()
	_, err := h.Client.Leaflets().Get(ctx, "hah-wk50-2026")
	mustNoError(t, err)
	_, err = h.Client.Catalogue().Category(ctx, groentenFruit)
	mustNoError(t, err)
	_, err = h.Client.Stores().Page(ctx, "/s/nl-NL/winkel/amsterdam/hemonylaan-25a/")
	mustNoError(t, err)
	_, err = h.Client.Catalogue().Product(ctx, "/p/avocado-ready-to-eat/p11150915")
	mustNoError(t, err)

	equal(t, len(h.Transport.Requests()), 4)

	for _, url := range h.Transport.URLs() {
		notContains(t, url, "storesearch")
		equal(t, strings.HasSuffix(url, "/winkel/"), false)
	}
}

func TestARejectedDiscoveredKeyIsForgottenRediscoveredAndTheCallRetriedOnce(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.Transport.On(indexPath, indexReply(), indexReply())
	h.Transport.On(scriptPath, scriptReply(discoveredKey), scriptReply(rotatedKey))
	h.Transport.On(lidltest.StoresPath, unauthorized(), lidltest.JSON(200, `{"items":[]}`))

	_, err := nearAmsterdam(h, 52, 4)

	mustNoError(t, err)

	requests := h.Transport.Requests()
	equal(t, len(requests), 6)
	equal(t, requests[2].Header("x-apikey"), discoveredKey)
	equal(t, requests[5].Header("x-apikey"), rotatedKey)

	h.Transport.On(lidltest.StoresPath, lidltest.JSON(200, emptyItems))
	_, err = nearAmsterdam(h, 52, 4)
	mustNoError(t, err)
	equal(t, h.Transport.Requests()[6].Header("x-apikey"), rotatedKey)
}

func TestAKeyThatIsStillRejectedAfterRediscoveryIsUnavailable(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.Transport.On(indexPath, indexReply(), indexReply())
	h.Transport.On(scriptPath, scriptReply(discoveredKey), scriptReply(rotatedKey))
	h.Transport.On(lidltest.StoresPath, unauthorized(), unauthorized())

	_, err := nearAmsterdam(h, 52, 4)

	apiErr := expectReason(t, err, lidl.ReasonKeyUnavailable)
	equal(t, apiErr.Message, "The Lidl store API key was rejected after rediscovery. Supply stores_api_key.")
	equal(t, apiErr.Status, 401)
	equal(t, len(h.Transport.Requests()), 6)
	notContains(t, fmt.Sprintf("%+v %v", apiErr, err), discoveredKey)
	notContains(t, apiErr.Error(), rotatedKey)
}

func TestA401OnASuppliedKeyIsAnAuthenticationErrorWithoutRediscovery(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Always(lidltest.StoresPath, unauthorized())

	_, err := nearAmsterdam(h, 52, 4)

	apiErr := expectReason(t, err, lidl.ReasonAuthentication)
	equal(t, apiErr.Message, "Lidl rejected the supplied store API key.")
	equal(t, apiErr.Status, 401)
	equal(t, len(h.Transport.Requests()), 1)
	notContains(t, apiErr.Error(), lidltest.FakeStoresAPIKey)
}

func TestA401WithoutTheKeyMarkerIsAPlainUpstreamError(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.Transport.On(indexPath, indexReply())
	h.Transport.On(scriptPath, scriptReply(discoveredKey))
	h.Transport.On(lidltest.StoresPath, lidltest.JSON(401, `{"errorResponse":{"info":"Other"}}`))

	_, err := nearAmsterdam(h, 52, 4)

	apiErr := expectReason(t, err, lidl.ReasonUpstream)
	equal(t, apiErr.Status, 401)
	equal(t, len(h.Transport.Requests()), 3)
}

func TestDiscoveryFailsWithKeyUnavailableWhenAStepFindsNothing(t *testing.T) {
	t.Parallel()

	steps := map[string][2]lidltest.Reply{
		"no version":         {lidltest.HTML(200, "<html>nothing</html>"), lidltest.Respond(lidl.NewResponse(500, ""))},
		"wrong version":      {lidltest.HTML(200, "storesearch-frontend/26.23.4/"), lidltest.Respond(lidl.NewResponse(500, ""))},
		"no key":             {indexReply(), lidltest.Script(200, "x-apikey is mentioned but no value follows")},
		"short key":          {indexReply(), scriptReply("tooshort")},
		"other characters":   {indexReply(), scriptReply("fake00discovered00key-000000000a")},
		"index gone":         {lidltest.HTML(404, ""), lidltest.Respond(lidl.NewResponse(500, ""))},
		"script gone":        {indexReply(), lidltest.Respond(lidl.NewResponse(404, ""))},
		"redirected to gone": {lidltest.HTML(200, `storesearch-frontend/1_2_3/`), lidltest.Respond(lidl.NewResponse(404, ""))},
	}

	for name, step := range steps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := discovering(t)
			h.Transport.On(indexPath, step[0])
			h.Transport.On(scriptPath, step[1])
			h.Transport.On("/s/storesearch-frontend/1_2_3/entry/index.js", step[1])

			_, err := nearAmsterdam(h, 52, 4)

			apiErr := expectReason(t, err, lidl.ReasonKeyUnavailable)
			equal(t, apiErr.Message, "The Lidl store API key could not be found. Supply stores_api_key.")
			equal(t, len(h.Transport.RequestsTo(lidltest.StoresPath)), 0)
		})
	}
}

func TestOtherDiscoveryFailuresKeepTheirOwnReason(t *testing.T) {
	t.Parallel()

	blocked := discovering(t)
	blocked.Transport.On(indexPath, lidltest.Respond(lidl.NewResponse(403, "<html></html>").WithHeader("Content-Type", "text/html")))
	apiErr := expectReason(t, errOf(nearAmsterdam(blocked, 52, 4)), lidl.ReasonAccessDenied)
	contains(t, apiErr.Message, "Bypassing bot protection is not supported.")

	down := discovering(t, lidl.WithRequestInterval(0))
	down.Transport.Always(indexPath, lidltest.Fail(lidltest.ErrConnection))
	requireReason(t, errOf(nearAmsterdam(down, 52, 4)), lidl.ReasonConnection)

	wrongType := discovering(t)
	wrongType.Transport.On(indexPath, indexReply())
	wrongType.Transport.On(scriptPath, lidltest.HTML(200, "<html></html>"))
	requireReason(t, errOf(nearAmsterdam(wrongType, 52, 4)), lidl.ReasonAccessDenied)
}

func errOf[T any](_ T, err error) error { return err }

func TestTheScriptMayRedirectOnlyWithinItsOwnPattern(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.Transport.On(indexPath, indexReply())
	h.Transport.On(scriptPath, lidltest.Redirect(302, "/s/storesearch-frontend/26_24_0/entry/index.js"))
	h.Transport.On("/s/storesearch-frontend/26_24_0/entry/index.js", scriptReply(rotatedKey))
	h.Transport.On(lidltest.StoresPath, lidltest.JSON(200, emptyItems))

	_, err := nearAmsterdam(h, 52, 4)

	mustNoError(t, err)
	equal(t, h.Transport.Requests()[3].Header("x-apikey"), rotatedKey)

	evil := discovering(t)
	evil.Transport.On(indexPath, indexReply())
	evil.Transport.On(scriptPath, lidltest.Redirect(302, "https://evil.example/entry/index.js"))
	requireReason(t, errOf(nearAmsterdam(evil, 52, 4)), lidl.ReasonRedirect)

	other := discovering(t)
	other.Transport.On(indexPath, indexReply())
	other.Transport.On(scriptPath, lidltest.Redirect(302, "/s/storesearch-frontend/x/entry/index.js"))
	requireReason(t, errOf(nearAmsterdam(other, 52, 4)), lidl.ReasonRedirect)
}

func TestTheKeyNeverAppearsInDebugOutputOrErrorText(t *testing.T) {
	t.Parallel()

	const key = "k3y-ssssssssssssssssssssssssssss"

	h := newHarness(t, lidl.WithStoresAPIKey(key), lidl.WithReadAttempts(1))
	h.Transport.Always(lidltest.StoresPath, lidltest.Respond(lidl.NewResponse(500, "oops "+key)))

	_, err := nearAmsterdam(h, 52, 4)

	apiErr := expectReason(t, err, lidl.ReasonUpstream)

	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		notContains(t, fmt.Sprintf(format, apiErr), key)
		notContains(t, fmt.Sprintf(format, h.Client), key)
		notContains(t, fmt.Sprintf(format, h.Transport.Requests()[0]), key)
	}
}

func TestADiscoveredKeyIsNeverPrintedEither(t *testing.T) {
	t.Parallel()

	h := discovering(t)
	h.Transport.On(indexPath, indexReply())
	h.Transport.On(scriptPath, scriptReply(discoveredKey))
	h.Transport.On(lidltest.StoresPath, lidltest.JSON(200, emptyItems))

	_, err := nearAmsterdam(h, 52, 4)
	mustNoError(t, err)

	for _, format := range []string{"%v", "%+v", "%#v"} {
		notContains(t, fmt.Sprintf(format, h.Client), discoveredKey)
		notContains(t, fmt.Sprintf(format, h.Transport.Requests()[2]), discoveredKey)
		notContains(t, fmt.Sprintf(format, h.Transport.Requests()[2].Headers), discoveredKey)
	}

	contains(t, fmt.Sprintf("%+v", h.Transport.Requests()[2].Headers), "[redacted]")
}

func TestFixturesAndGoldensCarryNoStoreKey(t *testing.T) {
	t.Parallel()

	shape := regexp.MustCompile("x-apikey`,`[A-Za-z0-9]{32}")

	fixtures, err := filepath.Glob("testdata/*")
	mustNoError(t, err)

	goldens, err := filepath.Glob("golden/*")
	mustNoError(t, err)

	equal(t, len(fixtures) > 10, true)
	equal(t, len(goldens), 11)

	for _, file := range fixtures {
		content, err := os.ReadFile(file) //nolint:gosec // repository files
		mustNoError(t, err)
		equal(t, shape.Match(content), false)
	}

	for _, file := range goldens {
		content, err := os.ReadFile(file) //nolint:gosec // repository files
		mustNoError(t, err)
		notContains(t, strings.ToLower(string(content)), "apikey")
	}
}

func TestConcurrentStoreCallsDiscoverTheKeyOnce(t *testing.T) {
	t.Parallel()

	h := discovering(t, lidl.WithRequestInterval(0))
	h.Transport.On(indexPath, indexReply())
	h.Transport.On(scriptPath, scriptReply(discoveredKey))
	h.Transport.Always(lidltest.StoresPath, lidltest.JSON(200, emptyItems))

	const calls = 5

	done := make(chan error, calls)

	for range calls {
		go func() {
			_, err := nearAmsterdam(h, 52, 4)
			done <- err
		}()
	}

	for range calls {
		mustNoError(t, <-done)
	}

	equal(t, len(h.Transport.RequestsTo(indexPath)), 1)
	equal(t, len(h.Transport.RequestsTo(scriptPath)), 1)
}
