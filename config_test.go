package lidl_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
	"github.com/NiekNijland/lidl-go/lidltest"
)

func TestDefaultConfigHasTheDocumentedValues(t *testing.T) {
	t.Parallel()

	config := lidl.DefaultConfig()

	equal(t, config.UserAgent, "lidl-go/0.1.0 (+https://github.com/NiekNijland/lidl-go)")
	equal(t, config.Timeout, 20*time.Second)
	equal(t, config.ConnectTimeout, 5*time.Second)
	equal(t, config.ReadAttempts, 2)
	equal(t, config.RequestInterval, 500*time.Millisecond)
	equal(t, config.StoresAPIKey, "")
	equal(t, config.LeafletsBaseURL, "https://endpoints.leaflets.schwarz")
	equal(t, config.StoresBaseURL, "https://live.api.schwarz")
	equal(t, config.WebsiteBaseURL, "https://www.lidl.nl")
	equal(t, config.GeocoderBaseURL, "https://api.pdok.nl")
	equal(t, lidl.Version, "0.1.0")
	mustNoError(t, config.Validate())
}

func TestNewAppliesOptionsAndTrimsTrailingSlashes(t *testing.T) {
	t.Parallel()

	client, err := lidl.New(
		lidl.WithUserAgent("app/2 (+mailto:me@example.com)"),
		lidl.WithTimeout(30*time.Second),
		lidl.WithConnectTimeout(2*time.Second),
		lidl.WithReadAttempts(3),
		lidl.WithRequestInterval(time.Second),
		lidl.WithStoresAPIKey("abcdefgh"),
		lidl.WithLeafletsBaseURL("http://localhost:1/"),
		lidl.WithStoresBaseURL("http://localhost:2//"),
		lidl.WithWebsiteBaseURL("http://localhost:3/"),
		lidl.WithGeocoderBaseURL("http://localhost:4/"),
	)
	mustNoError(t, err)

	config := client.Config()
	equal(t, config.UserAgent, "app/2 (+mailto:me@example.com)")
	equal(t, config.Timeout, 30*time.Second)
	equal(t, config.ConnectTimeout, 2*time.Second)
	equal(t, config.ReadAttempts, 3)
	equal(t, config.RequestInterval, time.Second)
	equal(t, config.LeafletsBaseURL, "http://localhost:1")
	equal(t, config.StoresBaseURL, "http://localhost:2")
	equal(t, config.WebsiteBaseURL, "http://localhost:3")
	equal(t, config.GeocoderBaseURL, "http://localhost:4")
}

func TestWithConfigReplacesEverything(t *testing.T) {
	t.Parallel()

	config := lidl.DefaultConfig()
	config.ReadAttempts = 3

	client, err := lidl.New(lidl.WithConfig(config))
	mustNoError(t, err)
	equal(t, client.Config().ReadAttempts, 3)
}

func TestInvalidConfigurationIsRejectedWithExactMessages(t *testing.T) {
	t.Parallel()

	const baseMessage = " base URL must be an http(s) URL without credentials, query or fragment."

	cases := []struct {
		name    string
		option  lidl.Option
		message string
	}{
		{"empty agent", lidl.WithUserAgent(""), "The user agent must be a non-empty single line."},
		{"multi-line agent", lidl.WithUserAgent("a\nb"), "The user agent must be a non-empty single line."},
		{"control agent", lidl.WithUserAgent("a\x7fb"), "The user agent must be a non-empty single line."},
		{"short timeout", lidl.WithTimeout(999 * time.Millisecond), "Timeouts must be at least one second."},
		{"short connect timeout", lidl.WithConnectTimeout(0), "Timeouts must be at least one second."},
		{"negative interval", lidl.WithRequestInterval(-time.Millisecond), "The request interval must be between 0 and 60000 milliseconds."},
		{"long interval", lidl.WithRequestInterval(60*time.Second + time.Millisecond), "The request interval must be between 0 and 60000 milliseconds."},
		{"short key", lidl.WithStoresAPIKey("short"), "The stores API key must be 8 to 200 printable characters without spaces."},
		{"key with space", lidl.WithStoresAPIKey("abcd efgh"), "The stores API key must be 8 to 200 printable characters without spaces."},
		{"long key", lidl.WithStoresAPIKey(strings.Repeat("a", 201)), "The stores API key must be 8 to 200 printable characters without spaces."},
		{"key with control", lidl.WithStoresAPIKey("abcdefgh\n"), "The stores API key must be 8 to 200 printable characters without spaces."},
		{"ftp leaflets", lidl.WithLeafletsBaseURL("ftp://x.example"), "The leaflets" + baseMessage},
		{"credentials stores", lidl.WithStoresBaseURL("https://u:p@x.example"), "The stores" + baseMessage},
		{"query website", lidl.WithWebsiteBaseURL("https://x.example?a=1"), "The website" + baseMessage},
		{"empty query website", lidl.WithWebsiteBaseURL("https://x.example?"), "The website" + baseMessage},
		{"fragment geocoder", lidl.WithGeocoderBaseURL("https://x.example#a"), "The geocoder" + baseMessage},
		{"no host", lidl.WithGeocoderBaseURL("https://"), "The geocoder" + baseMessage},
		{"relative", lidl.WithLeafletsBaseURL("x.example"), "The leaflets" + baseMessage},
		{"space", lidl.WithLeafletsBaseURL("https://x .example"), "The leaflets" + baseMessage},
		{"control", lidl.WithLeafletsBaseURL("https://x.example/\x01"), "The leaflets" + baseMessage},
		{"unparsable", lidl.WithLeafletsBaseURL("http://[::1"), "The leaflets" + baseMessage},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client, err := lidl.New(test.option)

			apiErr := expectReason(t, err, lidl.ReasonConfiguration)
			equal(t, apiErr.Message, test.message)

			if client != nil {
				t.Fatal("no client expected")
			}
		})
	}
}

func TestBoundaryValuesAreAccepted(t *testing.T) {
	t.Parallel()

	for _, option := range []lidl.Option{
		lidl.WithTimeout(time.Second),
		lidl.WithConnectTimeout(time.Second),
		lidl.WithRequestInterval(0),
		lidl.WithRequestInterval(60 * time.Second),
		lidl.WithStoresAPIKey("abcdefgh"),
		lidl.WithStoresAPIKey(strings.Repeat("a", 200)),
		lidl.WithWebsiteBaseURL("http://[::1]:8080/"),
		lidl.WithGeocoderBaseURL("https://geo.example/prefix"),
	} {
		_, err := lidl.New(option)
		mustNoError(t, err)
	}
}

func TestTheStoreKeyNeverAppearsInPrintedValues(t *testing.T) {
	t.Parallel()

	const key = "SECRET-key-0123456789abcdefghij"

	client, err := lidl.New(lidl.WithStoresAPIKey(key))
	mustNoError(t, err)

	config := client.Config()
	request := &lidl.Request{Method: "GET", URL: "https://live.api.schwarz/x?q=1012JS", Headers: []lidl.Header{{Name: "x-apikey", Value: key}, {Name: "Accept", Value: "a"}}}
	response := lidl.NewResponse(200, key).WithHeader("X-ApiKey", key)

	values := []any{client, config, &config, request, request.Headers[0], request.Headers, response, response.Headers}

	for _, value := range values {
		for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
			text := fmt.Sprintf(format, value)
			notContains(t, text, key)
			notContains(t, text, "1012JS")
		}
	}

	contains(t, config.String(), "StoresAPIKey: [redacted]")
	contains(t, lidl.DefaultConfig().String(), "StoresAPIKey: none")
	contains(t, request.String(), "x-apikey")
	equal(t, request.Header("X-APIKEY"), key)
	equal(t, request.Path(), "/x")
	equal(t, request.Query().Get("q"), "1012JS")
	equal(t, response.Header("x-apikey"), key)
	equal(t, config.GoString(), config.String())
	equal(t, client.GoString(), client.String())
	equal(t, request.GoString(), request.String())
	equal(t, response.GoString(), response.String())
	equal(t, request.Headers[0].GoString(), request.Headers[0].String())
	equal(t, request.Headers[1].String(), "Accept: a")
}

func TestBadURLsInRequestsAreHandledByTheAccessors(t *testing.T) {
	t.Parallel()

	request := &lidl.Request{Method: "GET", URL: "http://[::1"}

	equal(t, request.Path(), "")
	equal(t, len(request.Query()), 0)
}

func TestAClientIsUsableThroughItsAccessors(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	if h.Client.Geocoder() == nil {
		t.Fatal("expected the default geocoder")
	}

	custom := fixedGeocoder{}
	client, err := lidl.New(lidl.WithGeocoder(custom))
	mustNoError(t, err)

	if _, ok := client.Geocoder().(fixedGeocoder); !ok {
		t.Fatal("expected the custom geocoder")
	}

	_ = lidltest.FakeStoresAPIKey
}
