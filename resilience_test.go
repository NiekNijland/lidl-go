package lidl_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

const flyerOK = `{"success":true,"flyer":{"id":"x"}}`

func leafletOK() lidltest.Reply {
	return lidltest.JSON(200, flyerOK)
}

func getLeaflet(h *lidltest.Harness) error {
	_, err := h.Client.Leaflets().Get(context.Background(), "hah-wk50-2026")

	return err
}

func getCategory(h *lidltest.Harness) error {
	_, err := h.Client.Catalogue().Category(context.Background(), groentenFruit)

	return err
}

func sleeps(t *testing.T, h *lidltest.Harness, want ...time.Duration) {
	t.Helper()

	got := h.Clock.Sleeps()
	if len(want) == 0 && len(got) == 0 {
		return
	}

	if !slices.Equal(got, want) {
		t.Fatalf("sleeps %v, want %v", got, want)
	}
}

func ms(values ...int) []time.Duration {
	durations := make([]time.Duration, 0, len(values))
	for _, value := range values {
		durations = append(durations, time.Duration(value)*time.Millisecond)
	}

	return durations
}

func TestAPIRequestsArePlainGetsWithAnHonestUserAgent(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.SeedLeaflet(lidltest.Flyer("x", "t"))

	mustNoError(t, getLeaflet(h))

	request := h.Transport.Requests()[0]
	equal(t, request.Method, "GET")
	equal(t, request.URL, "https://endpoints.leaflets.schwarz/v4/flyer?flyer_identifier=hah-wk50-2026")
	equal(t, request.Header("Accept"), "application/json")
	equal(t, request.Header("User-Agent"), "lidl-go/0.1.0 (+https://github.com/NiekNijland/lidl-go)")
	equal(t, request.Header("Cookie"), "")
	equal(t, request.Header("Authorization"), "")
	equal(t, len(request.Headers), 2)
}

func TestPageRequestsAskForHTML(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithUserAgent("my-app/1.0"))
	h.SeedPage(lidltest.CategoryPage("Groente"))

	mustNoError(t, getCategory(h))

	request := h.Transport.Requests()[0]
	equal(t, request.URL, "https://www.lidl.nl/h/groenten-fruit/h10071012")
	equal(t, request.Header("Accept"), "text/html")
	equal(t, request.Header("User-Agent"), "my-app/1.0")
}

func TestRequestsAreSpacedAcrossHostsWithTheExactSleepSequence(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(leafletOK(), lidltest.HTML(200, lidltest.CategoryPage("A")), leafletOK())

	mustNoError(t, getLeaflet(h))
	mustNoError(t, getCategory(h))
	mustNoError(t, getLeaflet(h))

	sleeps(t, h, ms(500, 500)...)
}

func TestTheIntervalCanBeDisabledOrChanged(t *testing.T) {
	t.Parallel()

	off := newHarness(t, lidl.WithRequestInterval(0))
	off.Transport.Queue(leafletOK(), leafletOK())
	mustNoError(t, getLeaflet(off))
	mustNoError(t, getLeaflet(off))
	sleeps(t, off)

	custom := newHarness(t, lidl.WithRequestInterval(1200*time.Millisecond))
	custom.Transport.Queue(leafletOK(), leafletOK())
	mustNoError(t, getLeaflet(custom))
	mustNoError(t, getLeaflet(custom))
	sleeps(t, custom, ms(1200)...)
}

func TestTimeSpentInARequestCountsTowardsTheInterval(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(
		leafletOK(),
		lidltest.ReplyFunc(func(*lidl.Request) (*lidl.Response, error) {
			h.Clock.Advance(200 * time.Millisecond)

			return lidl.NewResponse(200, flyerOK).WithHeader("Content-Type", "application/json"), nil
		}),
		leafletOK(),
	)

	for range 3 {
		mustNoError(t, getLeaflet(h))
	}

	sleeps(t, h, ms(500, 500)...)

	h.Clock.Advance(5 * time.Second)
	h.Transport.Queue(leafletOK())
	mustNoError(t, getLeaflet(h))
	sleeps(t, h, ms(500, 500)...)
}

func TestConnectionErrorsAreRetriedAfter250MsTimesTheAttempt(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(3), lidl.WithRequestInterval(0))
	h.Transport.On(lidltest.LeafletPath, lidltest.Fail(lidltest.ErrConnection), lidltest.Fail(lidltest.ErrConnection), leafletOK())

	mustNoError(t, getLeaflet(h))
	sleeps(t, h, ms(250, 500)...)
	equal(t, len(h.Transport.Requests()), 3)
}

func TestRetryDelaysCountTowardsTheRequestInterval(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(3))
	h.Transport.On(lidltest.LeafletPath,
		lidltest.Fail(lidltest.ErrConnection),
		lidltest.Respond(lidl.NewResponse(503, "").WithHeader("Retry-After", "2")),
		leafletOK(),
	)

	mustNoError(t, getLeaflet(h))
	sleeps(t, h, ms(250, 250, 2000)...)
}

func TestExhaustedConnectionErrorsFailWithTheConnectionReason(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	h.Transport.On(lidltest.LeafletPath, lidltest.Fail(lidltest.ErrConnection), lidltest.Fail(lidltest.ErrConnection))

	apiErr := expectReason(t, getLeaflet(h), lidl.ReasonConnection)

	equal(t, apiErr.Message, "Cannot reach Lidl. Check connectivity before trying again.")
	equal(t, apiErr.Status, 0)
	sleeps(t, h, ms(250)...)

	if errors.Is(apiErr, lidltest.ErrConnection) {
		t.Fatal("the transport error must not be chained")
	}
}

func TestReadAttemptsAreClampedBetweenOneAndThree(t *testing.T) {
	t.Parallel()

	one := newHarness(t, lidl.WithReadAttempts(0), lidl.WithRequestInterval(0))
	one.Transport.Always(lidltest.LeafletPath, lidltest.Fail(lidltest.ErrConnection))
	requireReason(t, getLeaflet(one), lidl.ReasonConnection)
	equal(t, len(one.Transport.Requests()), 1)

	three := newHarness(t, lidl.WithReadAttempts(9), lidl.WithRequestInterval(0))
	three.Transport.Always(lidltest.LeafletPath, lidltest.Fail(lidltest.ErrConnection))
	requireReason(t, getLeaflet(three), lidl.ReasonConnection)
	equal(t, len(three.Transport.Requests()), 3)
	sleeps(t, three, ms(250, 500)...)
}

func TestTransientStatusesAreRetriedWithTheRetryAfterRule(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(3), lidl.WithRequestInterval(0))
	h.Transport.On(lidltest.LeafletPath,
		lidltest.Respond(lidl.NewResponse(503, "")),
		lidltest.Respond(lidl.NewResponse(429, "").WithHeader("Retry-After", "2")),
		leafletOK(),
	)

	mustNoError(t, getLeaflet(h))
	sleeps(t, h, ms(1000, 2000)...)
}

func TestRetryAfterMayBeAnHTTPDateMeasuredWithTheClock(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	h.Clock.SetNow(time.Date(2026, time.September, 14, 12, 0, 0, 0, time.UTC))
	h.Transport.On(lidltest.LeafletPath,
		lidltest.Respond(lidl.NewResponse(503, "").WithHeader("Retry-After", "Mon, 14 Sep 2026 12:00:02 GMT")),
		leafletOK(),
	)

	mustNoError(t, getLeaflet(h))
	sleeps(t, h, ms(2000)...)
}

func TestARetryAfterOfZeroSleepsZeroAndAnUnreadableOneSleepsTheDefault(t *testing.T) {
	t.Parallel()

	zero := newHarness(t, lidl.WithRequestInterval(0))
	zero.Transport.On(lidltest.LeafletPath, lidltest.Respond(lidl.NewResponse(503, "").WithHeader("Retry-After", "0")), leafletOK())
	mustNoError(t, getLeaflet(zero))
	sleeps(t, zero, 0)

	junk := newHarness(t, lidl.WithRequestInterval(0))
	junk.Transport.On(lidltest.LeafletPath, lidltest.Respond(lidl.NewResponse(503, "").WithHeader("Retry-After", "soon")), leafletOK())
	mustNoError(t, getLeaflet(junk))
	sleeps(t, junk, ms(1000)...)
}

func TestALongRetryAfterIsReturnedAndNeverSlept(t *testing.T) {
	t.Parallel()

	for status, reason := range map[int]lidl.Reason{429: lidl.ReasonRateLimited, 503: lidl.ReasonUpstream} {
		h := newHarness(t)
		h.Transport.On(lidltest.LeafletPath, lidltest.Respond(lidl.NewResponse(status, "").WithHeader("Retry-After", "3")))

		apiErr := expectReason(t, getLeaflet(h), reason)

		equal(t, apiErr.RetryAfter, 3*time.Second)
		equal(t, apiErr.HasRetryAfter, true)
		equal(t, apiErr.Status, status)
		sleeps(t, h)
		equal(t, len(h.Transport.Requests()), 1)
	}
}

func TestStatusesThatKeepFailingStopAfterTheAttempts(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithRequestInterval(0))
	h.Transport.Always(lidltest.LeafletPath, lidltest.Respond(lidl.NewResponse(500, "secret body")))

	apiErr := expectReason(t, getLeaflet(h), lidl.ReasonUpstream)

	equal(t, apiErr.Message, "Lidl request failed (HTTP 500).")
	equal(t, apiErr.HasRetryAfter, false)
	equal(t, len(h.Transport.Requests()), 2)
	sleeps(t, h, ms(1000)...)
	notContains(t, apiErr.Error(), "secret")
}

func TestAccessDeniedIsNeverRetriedAndSaysBypassingIsNotSupported(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(3))
	h.Transport.Always(lidltest.LeafletPath, lidltest.Respond(lidl.NewResponse(403, "blocked")))

	apiErr := expectReason(t, getLeaflet(h), lidl.ReasonAccessDenied)

	equal(t, apiErr.Message, "Lidl denied the request (HTTP 403). Bypassing bot protection is not supported.")
	equal(t, apiErr.Status, 403)
	equal(t, len(h.Transport.Requests()), 1)
	sleeps(t, h)
}

func TestAPIStatusMapping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status int
		reason lidl.Reason
	}{
		{"401 is not authentication here", 401, lidl.ReasonUpstream},
		{"400", 400, lidl.ReasonUpstream},
		{"404", 404, lidl.ReasonNotFound},
		{"302", 302, lidl.ReasonRedirect},
		{"301", 301, lidl.ReasonRedirect},
		{"418", 418, lidl.ReasonUpstream},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, lidl.WithRequestInterval(0))
			h.Transport.Always(lidltest.LeafletPath, lidltest.Respond(lidl.NewResponse(test.status, "")))

			apiErr := expectReason(t, getLeaflet(h), test.reason)

			equal(t, apiErr.Status, test.status)
			equal(t, len(h.Transport.Requests()), 1)
		})
	}
}

func TestAPIRedirectsAreNeverFollowed(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.Redirect(302, "https://endpoints.leaflets.schwarz/v4/flyer?flyer_identifier=other"), leafletOK())

	apiErr := expectReason(t, getLeaflet(h), lidl.ReasonRedirect)

	equal(t, apiErr.Message, "Lidl redirected an API request. Redirects are not followed.")
	equal(t, len(h.Transport.Requests()), 1)
}

func TestJSONEndpointsThatAnswerWithOtherContentAreAccessDenied(t *testing.T) {
	t.Parallel()

	for _, reply := range []lidltest.Reply{
		lidltest.HTML(200, "<title>Just a moment...</title>"),
		lidltest.Respond(lidl.NewResponse(200, "{}").WithHeader("Content-Type", "text/plain")),
		lidltest.Respond(lidl.NewResponse(200, "{}")),
	} {
		h := newHarness(t)
		h.Transport.On(lidltest.LeafletPath, reply)

		apiErr := expectReason(t, getLeaflet(h), lidl.ReasonAccessDenied)

		equal(t, apiErr.Message, "Lidl returned a challenge or unexpected content (HTTP 200). Bypassing bot protection is not supported.")
		equal(t, len(h.Transport.Requests()), 1)
	}
}

func TestJSONContentTypesWithParametersAreAccepted(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.Respond(lidl.NewResponse(200, flyerOK).WithHeader("content-type", "Application/JSON;charset=UTF-8")))

	mustNoError(t, getLeaflet(h))
}

func TestMalformedJSONBodiesAreInvalidResponses(t *testing.T) {
	t.Parallel()

	for _, body := range []string{"not json", "", "[1,2]", `"text"`, "null", "123", `{"a":1} x`, "false"} {
		h := newHarness(t)
		h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, body))

		requireReason(t, getLeaflet(h), lidl.ReasonInvalidResponse)
	}
}

func TestNonJSONBodiesCarryTheirStatus(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, "not json"))

	apiErr := expectReason(t, getLeaflet(h), lidl.ReasonInvalidResponse)

	equal(t, apiErr.Message, "Lidl returned a non-JSON response.")
	equal(t, apiErr.Status, 200)
}

func TestOversizedBodiesAreInvalidResponsesAndNeverRetried(t *testing.T) {
	t.Parallel()

	tooBig := strings.Repeat("a", lidl.MaxResponseBytes+1)

	api := newHarness(t)
	api.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, tooBig))
	apiErr := expectReason(t, getLeaflet(api), lidl.ReasonInvalidResponse)
	equal(t, apiErr.Message, "The Lidl response is too large.")

	page := newHarness(t)
	page.Transport.Queue(lidltest.HTML(200, tooBig))
	requireReason(t, getCategory(page), lidl.ReasonInvalidResponse)

	stopped := newHarness(t)
	stopped.Transport.On(lidltest.LeafletPath, lidltest.Fail(lidl.ErrResponseTooLarge), leafletOK())
	requireReason(t, getLeaflet(stopped), lidl.ReasonInvalidResponse)
	equal(t, len(stopped.Transport.Requests()), 1)
}

func TestABodyOfExactlyTheLimitIsAccepted(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	padding := strings.Repeat(" ", lidl.MaxResponseBytes-len(flyerOK))
	h.Transport.On(lidltest.LeafletPath, lidltest.JSON(200, flyerOK+padding))

	mustNoError(t, getLeaflet(h))
}

func TestBotChallengesOnHTMLResponsesAreAccessDeniedAndNotRetried(t *testing.T) {
	t.Parallel()

	pages := map[string]string{
		"cloudflare title":          "<html><head><title>Just a moment...</title></head><body></body></html>",
		"access denied title":       "<html><head><title>Access Denied</title></head></html>",
		"mixed case":                "<html><body><h1>ACCESS DENIED</h1></body></html>",
		"captcha in the body":       `<html><body><div class="g-recaptcha">Solve the CAPTCHA</div></body></html>`,
		"robot question":            "<html><body><p>Are you a robot?</p></body></html>",
		"script then visible text":  "<html><body><script>var a = 1;</script><p>Please wait, just a moment</p></body></html>",
		"unclosed script then text": "<html><body><script>var a = 1;<p>just a moment</p></body></html>",
	}

	for name, markup := range pages {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, lidl.WithReadAttempts(3))
			h.Transport.Queue(lidltest.HTML(200, markup), lidltest.HTML(200, "<title>ok</title>"))

			apiErr := expectReason(t, getCategory(h), lidl.ReasonAccessDenied)

			contains(t, apiErr.Message, "Bypassing bot protection is not supported.")
			equal(t, len(h.Transport.Requests()), 1)
		})
	}
}

func TestACaptchaSiteKeyInAnInlineScriptIsNotAChallenge(t *testing.T) {
	t.Parallel()

	markup := `<html><head><title>Groente</title><script>window.cfg={friendlyCaptchaSitekey:"X"}</script>` +
		`<SCRIPT type="x">more captcha</SCRIPT ><style>.captcha{}</style></head><body><h1>Groente</h1></body></html>`
	h := newHarness(t)
	h.SeedPage(markup)

	page, err := h.Client.Catalogue().Category(context.Background(), groentenFruit)

	mustNoError(t, err)
	equal(t, *page.Title, "Groente")
}

func TestPagesWithAnotherContentTypeAreAccessDenied(t *testing.T) {
	t.Parallel()

	for _, reply := range []lidltest.Reply{
		lidltest.JSON(200, "<html></html>"),
		lidltest.Respond(lidl.NewResponse(200, "<html></html>")),
	} {
		h := newHarness(t)
		h.Transport.Queue(reply)

		requireReason(t, getCategory(h), lidl.ReasonAccessDenied)
	}
}

func TestPageRedirectsToACorrectedSlugAreFollowed(t *testing.T) {
	t.Parallel()

	for name, redirect := range map[string]lidltest.Reply{
		"absolute slug fix": lidltest.Redirect(301, "https://www.lidl.nl/h/groenten-en-fruit/h10071012"),
		"relative slug fix": lidltest.Redirect(302, "/h/groenten-en-fruit/h10071012"),
		"308":               lidltest.Redirect(308, "/h/groenten-en-fruit/h10071012"),
		"mixed case host":   lidltest.Redirect(301, "https://WWW.Lidl.nl/h/groenten-en-fruit/h10071012"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.Queue(redirect, lidltest.HTML(200, lidltest.CategoryPage("Groente", lidltest.Tile(1, lidltest.TileOptions{Title: "A", Price: 1}))))

			page, err := h.Client.Catalogue().Category(context.Background(), groentenFruit)

			mustNoError(t, err)
			equal(t, len(page.Items), 1)
			equal(t, page.URL, "https://www.lidl.nl/h/groenten-fruit/h10071012")
			equal(t, h.Transport.Requests()[1].URL, "https://www.lidl.nl/h/groenten-en-fruit/h10071012")
			sleeps(t, h, ms(500)...)
		})
	}
}

func TestTwoRedirectsAreFollowedAndAThirdIsNot(t *testing.T) {
	t.Parallel()

	hop := func(slug string) lidltest.Reply {
		return lidltest.Redirect(301, "/h/"+slug+"/h10071012")
	}

	two := newHarness(t)
	two.Transport.Queue(hop("b-b"), hop("c-c"), lidltest.HTML(200, lidltest.CategoryPage("Done")))
	page, err := two.Client.Catalogue().Category(context.Background(), groentenFruit)
	mustNoError(t, err)
	equal(t, *page.Title, "Done")

	three := newHarness(t)
	three.Transport.Queue(hop("b-b"), hop("c-c"), hop("d-d"), lidltest.HTML(200, lidltest.CategoryPage("Done")))
	apiErr := expectReason(t, getCategory(three), lidl.ReasonRedirect)
	equal(t, apiErr.Message, "Lidl returned too many redirects.")
	equal(t, apiErr.Status, 301)
	equal(t, len(three.Transport.Requests()), 3)
}

func TestOtherRedirectTargetsAreRefusedWithoutFollowingThem(t *testing.T) {
	t.Parallel()

	targets := map[string]string{ //nolint:gosec // hostile redirect targets under test
		"other host":             "https://evil.example/h/groenten-fruit/h10071012",
		"look-alike host":        "https://www.lidl.nl.evil.example/h/groenten-fruit/h10071012",
		"http":                   "http://www.lidl.nl/h/groenten-fruit/h10071012",
		"port":                   "https://www.lidl.nl:8443/h/groenten-fruit/h10071012",
		"explicit default port":  "https://www.lidl.nl:443/h/groenten-fruit/h10071012",
		"userinfo":               "https://user:pw@www.lidl.nl/h/groenten-fruit/h10071012",
		"empty userinfo":         "https://@www.lidl.nl/h/groenten-fruit/h10071012",
		"query":                  "https://www.lidl.nl/h/groenten-fruit/h10071012?offset=48",
		"empty query":            "https://www.lidl.nl/h/groenten-fruit/h10071012?",
		"relative query":         "/h/groenten-fruit/h10071012?offset=48",
		"fragment":               "https://www.lidl.nl/h/groenten-fruit/h10071012#x",
		"other path":             "https://www.lidl.nl/user-api/profile",
		"product path":           "/p/avocado/p11150915",
		"search":                 "https://www.lidl.nl/q/search?q=melk",
		"protocol relative":      "//www.lidl.nl/h/groenten-fruit/h10071012",
		"relative without slash": "h/groenten-fruit/h10071012",
		"empty":                  "",
		"no path":                "https://www.lidl.nl",
		"with a space":           "https://www.lidl.nl/h/groenten fruit/h10071012",
		"with a backslash":       `https://www.lidl.nl/h/groenten\fruit/h10071012`,
		"with a control char":    "https://www.lidl.nl/h/groenten\x00fruit/h10071012",
		"upper case scheme":      "HTTPS://www.lidl.nl/h/groenten-fruit/h10071012",
	}

	for name, location := range targets {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.Queue(lidltest.Redirect(302, location), lidltest.HTML(200, lidltest.CategoryPage("Never")))

			apiErr := expectReason(t, getCategory(h), lidl.ReasonRedirect)

			equal(t, apiErr.Message, "Lidl redirected to an unexpected location.")
			equal(t, apiErr.Status, 302)
			equal(t, len(h.Transport.Requests()), 1)
		})
	}
}

func TestARedirectWithoutALocationIsRefused(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(lidltest.Respond(lidl.NewResponse(302, "")))

	requireReason(t, getCategory(h), lidl.ReasonRedirect)
}

func TestRedirectTargetsMustMatchThePatternOfTheRequestedKind(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(lidltest.Redirect(302, groentenFruit))

	_, err := h.Client.Catalogue().Product(context.Background(), "/p/avocado-ready-to-eat/p11150915")

	requireReason(t, err, lidl.ReasonRedirect)
}

func TestARedirectToAMissingPageIsNotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(lidltest.Redirect(301, "/h/other/h10096153"), lidltest.HTML(404, "<title>Pagina niet gevonden</title>"))

	apiErr := expectReason(t, getCategory(h), lidl.ReasonNotFound)

	equal(t, apiErr.Message, "Page not found.")
	equal(t, apiErr.Status, 404)
}

func TestPageFailuresAreMappedLikeAPIFailures(t *testing.T) {
	t.Parallel()

	for status, reason := range map[int]lidl.Reason{403: lidl.ReasonAccessDenied, 429: lidl.ReasonRateLimited, 500: lidl.ReasonUpstream, 401: lidl.ReasonUpstream} {
		h := newHarness(t, lidl.WithReadAttempts(1))
		h.Transport.Queue(lidltest.HTML(status, "<title>x</title>"))

		apiErr := expectReason(t, getCategory(h), reason)

		equal(t, apiErr.Status, status)
	}
}

func TestRequestsCanOnlyReachTheConfiguredHosts(t *testing.T) {
	t.Parallel()

	h := newHarness(t,
		lidl.WithWebsiteBaseURL("http://localhost:8080/"),
		lidl.WithLeafletsBaseURL("http://localhost:8081"),
	)
	h.SeedPage(lidltest.CategoryPage("A"))
	h.SeedLeaflet(lidltest.Flyer("x", "t"))

	mustNoError(t, getCategory(h))
	mustNoError(t, getLeaflet(h))

	want := []string{"http://localhost:8080/h/groenten-fruit/h10071012", "http://localhost:8081/v4/flyer?flyer_identifier=hah-wk50-2026"}
	if !slices.Equal(h.Transport.URLs(), want) {
		t.Fatalf("urls %v, want %v", h.Transport.URLs(), want)
	}
}

func TestRedirectsOnACustomOriginStayOnThatOrigin(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithWebsiteBaseURL("http://localhost:8080"))
	h.Transport.Queue(lidltest.Redirect(301, "http://localhost:8080/h/x-y/h10071012"), lidltest.HTML(200, lidltest.CategoryPage("A")))
	mustNoError(t, getCategory(h))

	other := newHarness(t, lidl.WithWebsiteBaseURL("http://localhost:8080"))
	other.Transport.Queue(lidltest.Redirect(301, "https://www.lidl.nl/h/x-y/h10071012"))
	requireReason(t, getCategory(other), lidl.ReasonRedirect)
}

func TestACancelledContextStopsTheCallAndKeepsTheContextError(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(leafletOK())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := h.Client.Leaflets().Get(ctx, "hah-wk50-2026")

	requireReason(t, err, lidl.ReasonConnection)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled in the chain, got %v", err)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestACancelledTransportCallDoesNotRetry(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithReadAttempts(3))
	ctx, cancel := context.WithCancel(context.Background())
	h.Transport.Queue(lidltest.ReplyFunc(func(*lidl.Request) (*lidl.Response, error) {
		cancel()

		return nil, context.Canceled
	}))

	_, err := h.Client.Leaflets().Get(ctx, "hah-wk50-2026")

	requireReason(t, err, lidl.ReasonConnection)
	equal(t, len(h.Transport.Requests()), 1)
	sleeps(t, h)
}

func TestCancellationAbortsTheSpacingSleep(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.Queue(leafletOK(), leafletOK())

	mustNoError(t, getLeaflet(h))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := h.Client.Leaflets().Get(ctx, "hah-wk50-2026")

	requireReason(t, err, lidl.ReasonConnection)
}

type failingClock struct{ *lidltest.FakeClock }

var errClockBroken = errors.New("clock broken")

func (failingClock) Sleep(context.Context, time.Duration) error { return errClockBroken }

func TestAFailingClockSleepIsAConnectionError(t *testing.T) {
	t.Parallel()

	h := newHarness(t, lidl.WithClock(failingClock{lidltest.NewFakeClock()}), lidl.WithReadAttempts(2))
	h.Transport.On(lidltest.LeafletPath, lidltest.Fail(lidltest.ErrConnection), leafletOK())

	err := getLeaflet(h)

	requireReason(t, err, lidl.ReasonConnection)

	if !errors.Is(err, errClockBroken) {
		t.Fatalf("expected the clock error in the chain, got %v", err)
	}
}

func TestConcurrentCallsAreSerialisedAndSpaced(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	const calls = 4

	for range calls {
		h.Transport.Queue(leafletOK())
	}

	done := make(chan error, calls)

	for range calls {
		go func() { done <- getLeaflet(h) }()
	}

	for range calls {
		mustNoError(t, <-done)
	}

	sleeps(t, h, ms(500, 500, 500)...)
}

func TestErrorsExposeReasonStatusAndRetryAfter(t *testing.T) {
	t.Parallel()

	err := &lidl.Error{Reason: lidl.ReasonRateLimited, Message: "m", Status: 429, RetryAfter: 7 * time.Second, HasRetryAfter: true}

	if !errors.Is(err, lidl.ErrRateLimited) || errors.Is(err, lidl.ErrUpstream) {
		t.Fatal("errors.Is must match the reason sentinel only")
	}

	reason, ok := lidl.ReasonOf(err)
	equal(t, ok, true)
	equal(t, reason, lidl.ReasonRateLimited)

	_, ok = lidl.ReasonOf(errors.New("plain"))
	equal(t, ok, false)

	equal(t, lidl.ErrNotFound.Error(), "not_found")
	equal(t, err.Error(), "m")

	if errors.Is(err, errClockBroken) || errors.Is(err, &lidl.Error{Reason: lidl.ReasonRateLimited, Message: "other"}) {
		t.Fatal("only message-less sentinels of the same reason match")
	}
}
