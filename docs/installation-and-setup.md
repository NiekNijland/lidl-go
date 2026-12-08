---
title: Installation and setup
weight: 2
---

```bash
go get github.com/NiekNijland/lidl-go
```

Go 1.24 or newer. No dependencies outside the standard library.

## Building a client

```go
client, err := lidl.New(
	lidl.WithUserAgent("my-app/1.0 (+https://example.com/contact)"),
	lidl.WithRequestInterval(time.Second),
)
```

`New` validates the options and fails with reason `configuration` before any I/O. A client is safe for concurrent use; its requests are serialised and spaced.

| Option | Default | Meaning |
|---|---|---|
| `WithUserAgent` | `lidl-go/0.1.0 (+https://github.com/NiekNijland/lidl-go)` | `User-Agent` of every request. Keep it honest; add a way to contact you. A non-empty single line |
| `WithTimeout` | 20s | Total timeout of a request, at least one second. Applies to the default transport |
| `WithConnectTimeout` | 5s | Connect timeout, at least one second. Applies to the default transport |
| `WithReadAttempts` | 2 | Attempts for reads, clamped to 1 to 3, never an error |
| `WithRequestInterval` | 500ms | Minimum time between two requests of one client (all hosts), 0 disables, at most 60 seconds |
| `WithStoresAPIKey` | empty | The store API key. When empty it is discovered from the public site once per client. 8 to 200 printable characters without spaces |
| `WithLeafletsBaseURL` | `https://endpoints.leaflets.schwarz` | Folder service (for tests and proxies); http or https, no credentials, query or fragment, no spaces; a trailing slash is removed |
| `WithStoresBaseURL` | `https://live.api.schwarz` | Stores gateway |
| `WithWebsiteBaseURL` | `https://www.lidl.nl` | Website pages and key discovery |
| `WithGeocoderBaseURL` | `https://api.pdok.nl` | PDOK Locatieserver for postal codes |
| `WithConfig` | | Replaces all of the above; start from `DefaultConfig()` |
| `WithTransport`, `WithClock`, `WithGeocoder` | | Injectables, see below and [Testing](testing.md) |

`Client.Config()` returns the effective configuration. Its `String` output hides the store key.

## The store API key

You normally do not need to do anything: the client finds the key Lidl's own store search page uses and keeps it in memory for the life of the client. If Lidl changes the page and discovery fails, calls that need the key fail with `key_unavailable`; then supply it yourself. See [Data sources](data-sources.md).

```go
client, err := lidl.New(lidl.WithStoresAPIKey(os.Getenv("LIDL_STORES_API_KEY")))
```

Keep the key out of source control. The package never writes it anywhere.

## HTTP transport

The default `HTTPTransport` is built on `net/http`: it never follows redirects, keeps no cookies, negotiates gzip, honours the proxy environment variables, stops reading after 8,000,000 bytes and strips URLs from its errors.

Implement `Transport` (`Do(ctx, *Request) (*Response, error)`) to use another client. It must perform exactly one GET, not follow redirects or retry, return error statuses as responses, and return an error without URLs or secrets in its text when no response arrived. A transport that stops reading a body at `MaxResponseBytes` returns `ErrResponseTooLarge`.

```go
client, err := lidl.New(lidl.WithTransport(myTransport))
```

## Clock

`Clock` (`Sleep(ctx, d)` and `Now()`) is the only way the client waits or reads the time. Replace it with `WithClock` in tests.

## Geocoder

`ByPostalCode` turns a postal code into coordinates with PDOK Locatieserver, an open Dutch government service. Inject your own `Geocoder` (`Locate(ctx, postalCode) (Coordinates, error)`) to use another service or a cache. It receives the normalised postal code (`1012JS`) and should return an `*Error` with reason `not_found` for an unknown one.
