package lidl_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
)

func get(t *testing.T, transport lidl.Transport, ctx context.Context, rawURL string, headers ...lidl.Header) (*lidl.Response, error) { //nolint:revive // test helper
	t.Helper()

	return transport.Do(ctx, &lidl.Request{Method: "GET", URL: rawURL, Headers: headers})
}

func TestHTTPTransportSendsHeadersAndReadsTheBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen-Agent", r.Header.Get("User-Agent"))
		w.Header().Set("X-Seen-Accept", r.Header.Get("Accept"))
		w.Header().Set("X-Seen-Key", r.Header.Get("X-Apikey"))
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	transport := lidl.NewHTTPTransport(5*time.Second, time.Second)
	response, err := get(t, transport, context.Background(), server.URL+"/x?q=1",
		lidl.Header{Name: "User-Agent", Value: "test-agent"}, lidl.Header{Name: "Accept", Value: "application/json"}, lidl.Header{Name: "X-Apikey", Value: "k"})

	mustNoError(t, err)
	equal(t, response.Status, 200)
	equal(t, string(response.Body), `{"ok":true}`)
	equal(t, response.Header("x-seen-agent"), "test-agent")
	equal(t, response.Header("X-Seen-Accept"), "application/json")
	equal(t, response.Header("x-seen-key"), "k")
	equal(t, response.Header("Content-Type"), "application/json")

	cookies := 0

	for _, header := range response.Headers {
		if header.Name == "Set-Cookie" {
			cookies++
		}
	}

	equal(t, cookies, 2)
	contains(t, transport.String(), "5s")
}

func TestHTTPTransportDecodesGzip(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			t.Error("gzip must be negotiated")
		}

		var buffer bytes.Buffer

		writer := gzip.NewWriter(&buffer)
		_, _ = writer.Write([]byte("compressed body"))
		_ = writer.Close()

		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(buffer.Bytes())
	}))
	defer server.Close()

	response, err := get(t, lidl.NewHTTPTransport(5*time.Second, time.Second), context.Background(), server.URL)

	mustNoError(t, err)
	equal(t, string(response.Body), "compressed body")
}

func TestHTTPTransportNeverFollowsRedirects(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)

		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/target", http.StatusFound)

			return
		}

		_, _ = w.Write([]byte("target"))
	}))
	defer server.Close()

	response, err := get(t, lidl.NewHTTPTransport(5*time.Second, time.Second), context.Background(), server.URL+"/start")

	mustNoError(t, err)
	equal(t, response.Status, 302)
	equal(t, response.Header("Location"), "/target")
	equal(t, hits.Load(), int32(1))
}

func TestHTTPTransportKeepsNoCookies(t *testing.T) {
	t.Parallel()

	var sawCookie atomic.Bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			sawCookie.Store(true)
		}

		http.SetCookie(w, &http.Cookie{Name: "session", Value: "abc"}) //nolint:gosec // test server cookie
	}))
	defer server.Close()

	transport := lidl.NewHTTPTransport(5*time.Second, time.Second)

	for range 3 {
		_, err := get(t, transport, context.Background(), server.URL)
		mustNoError(t, err)
	}

	equal(t, sawCookie.Load(), false)
}

func TestHTTPTransportStopsAtTheSizeLimit(t *testing.T) {
	t.Parallel()

	var size atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("a"), int(size.Load())))
	}))
	defer server.Close()

	transport := lidl.NewHTTPTransport(10*time.Second, time.Second)

	size.Store(lidl.MaxResponseBytes)

	response, err := get(t, transport, context.Background(), server.URL)
	mustNoError(t, err)
	equal(t, len(response.Body), lidl.MaxResponseBytes)

	size.Store(lidl.MaxResponseBytes + 1)

	_, err = get(t, transport, context.Background(), server.URL)

	if !errors.Is(err, lidl.ErrResponseTooLarge) {
		t.Fatalf("expected ErrResponseTooLarge, got %v", err)
	}
}

func TestHTTPTransportErrorsCarryNoURL(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	address := server.URL
	server.Close()

	_, err := get(t, lidl.NewHTTPTransport(2*time.Second, time.Second), context.Background(), address+"/secret/path?q=1012JS")

	if err == nil {
		t.Fatal("expected a connection error")
	}

	notContains(t, err.Error(), "secret")
	notContains(t, err.Error(), "1012JS")
	notContains(t, err.Error(), address)

	_, err = get(t, lidl.NewHTTPTransport(2*time.Second, time.Second), context.Background(), "http://bad host/secret")

	if err == nil {
		t.Fatal("expected a request error")
	}

	notContains(t, err.Error(), "secret")
}

func TestHTTPTransportHonoursContextAndTimeout(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))

	defer server.Close()
	defer close(release)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := get(t, lidl.NewHTTPTransport(5*time.Second, time.Second), ctx, server.URL)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	started := time.Now()
	_, err = get(t, lidl.NewHTTPTransport(100*time.Millisecond, time.Second), context.Background(), server.URL)

	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected a deadline error, got %v", err)
	}

	if time.Since(started) > 3*time.Second {
		t.Fatal("the timeout did not apply")
	}
}

func TestHTTPTransportFailsWhenTheBodyBreaks(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("short"))
	}))
	defer server.Close()

	_, err := get(t, lidl.NewHTTPTransport(2*time.Second, time.Second), context.Background(), server.URL)

	if err == nil {
		t.Fatal("expected a read error")
	}
}

func TestTheClientWorksAgainstARealHTTPServer(t *testing.T) {
	t.Parallel()

	var agent atomic.Value

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent.Store(r.Header.Get("User-Agent"))

		switch r.URL.Path {
		case "/v4/flyer":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"flyer":{"id":"abc","title":"Folder"}}`))
		case "/h/groenten-fruit/h10071012":
			http.Redirect(w, r, "/h/groenten-en-fruit/h10071012", http.StatusMovedPermanently)
		case "/h/groenten-en-fruit/h10071012":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html><h1>Groente</h1></html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := lidl.New(
		lidl.WithLeafletsBaseURL(server.URL), lidl.WithWebsiteBaseURL(server.URL), lidl.WithRequestInterval(0),
		lidl.WithUserAgent("it-test/1"),
	)
	mustNoError(t, err)

	leaflet, err := client.Leaflets().Get(context.Background(), "hah-wk50-2026")
	mustNoError(t, err)
	equal(t, *leaflet.Title, "Folder")
	equal(t, agent.Load().(string), "it-test/1")

	page, err := client.Catalogue().Category(context.Background(), groentenFruit)
	mustNoError(t, err)
	equal(t, *page.Title, "Groente")

	_, err = client.Leaflets().Get(context.Background(), "hah-wk49-2026")
	mustNoError(t, err)
}

func TestSystemClockSleepsAndHonoursCancellation(t *testing.T) {
	t.Parallel()

	var clock lidl.SystemClock

	before := time.Now()
	mustNoError(t, clock.Sleep(context.Background(), 10*time.Millisecond))

	if time.Since(before) < 10*time.Millisecond {
		t.Fatal("slept too short")
	}

	if clock.Now().Before(before) {
		t.Fatal("Now went backwards")
	}

	mustNoError(t, clock.Sleep(context.Background(), 0))
	mustNoError(t, clock.Sleep(context.Background(), -time.Second))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := clock.Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestResponseHelpers(t *testing.T) {
	t.Parallel()

	response := lidl.NewResponse(204, "").WithHeader("A", "1").WithHeader("a", "2")

	equal(t, response.Header("A"), "1")
	equal(t, response.Header("missing"), "")
	equal(t, response.String(), "lidl.Response{204 headers: [A a] body: 0 bytes}")
}
