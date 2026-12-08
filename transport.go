package lidl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	// MaxResponseBytes is the largest response body the client accepts.
	MaxResponseBytes = 8_000_000

	maxIdleConns        = 10
	idleConnTimeout     = 90 * time.Second
	tlsHandshakeTimeout = 10 * time.Second
	apiKeyHeader        = "x-apikey"
)

// Header is one HTTP header.
type Header struct {
	Name  string
	Value string
}

// String shows the value of harmless headers and hides the store API key.
func (h Header) String() string {
	if strings.EqualFold(h.Name, apiKeyHeader) {
		return h.Name + ": " + redacted
	}

	return h.Name + ": " + h.Value
}

// GoString is the same as String.
func (h Header) GoString() string {
	return h.String()
}

// Request is a single GET request handed to a Transport.
type Request struct {
	// Method is the HTTP method, always GET.
	Method string
	// URL is the absolute request URL including the query string.
	URL string
	// Headers are the request headers in order. One of them can be the store API key.
	Headers []Header
}

// String shows the method, the path and the header names only, because headers can carry the store API
// key and the query string can carry a postal code.
func (r *Request) String() string {
	names := make([]string, 0, len(r.Headers))
	for _, header := range r.Headers {
		names = append(names, header.Name)
	}

	return fmt.Sprintf("lidl.Request{%s %s headers: [%s]}", r.Method, r.Path(), strings.Join(names, " "))
}

// GoString is the same as String.
func (r *Request) GoString() string {
	return r.String()
}

// Path returns the URL path without the host and the query string.
func (r *Request) Path() string {
	parsed, err := url.Parse(r.URL)
	if err != nil {
		return ""
	}

	return parsed.Path
}

// Query returns the decoded query parameters.
func (r *Request) Query() url.Values {
	parsed, err := url.Parse(r.URL)
	if err != nil {
		return nil
	}

	return parsed.Query()
}

// Header returns the first header value with the given name (case insensitive), or "".
func (r *Request) Header(name string) string {
	return findHeader(r.Headers, name)
}

// Response is a response returned by a Transport.
type Response struct {
	// Status is the HTTP status code.
	Status int
	// Headers are the response headers; repeated headers appear multiple times.
	Headers []Header
	// Body is the response body.
	Body []byte
}

// NewResponse creates a response with the given status and body and no headers.
func NewResponse(status int, body string) *Response {
	return &Response{Status: status, Body: []byte(body)}
}

// WithHeader adds a header and returns the response.
func (r *Response) WithHeader(name, value string) *Response {
	r.Headers = append(r.Headers, Header{Name: name, Value: value})

	return r
}

// String shows the status, the header names and the body length only.
func (r *Response) String() string {
	names := make([]string, 0, len(r.Headers))
	for _, header := range r.Headers {
		names = append(names, header.Name)
	}

	return fmt.Sprintf("lidl.Response{%d headers: [%s] body: %d bytes}", r.Status, strings.Join(names, " "), len(r.Body))
}

// GoString is the same as String.
func (r *Response) GoString() string {
	return r.String()
}

// Header returns the first header value with the given name (case insensitive), or "".
func (r *Response) Header(name string) string {
	return findHeader(r.Headers, name)
}

func findHeader(headers []Header, name string) string {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return header.Value
		}
	}

	return ""
}

// Transport performs a single HTTP GET without following redirects.
//
// The client handles retries, spacing and the redirect policy itself, so implementations must
// return 3xx and error statuses as they are, and must not keep cookies. A failure to obtain any
// response (connection, timeout, TLS) is returned as an error whose text carries no URL or secret.
// A transport that stops reading a body after MaxResponseBytes returns ErrResponseTooLarge.
type Transport interface {
	// Do sends the request.
	Do(ctx context.Context, req *Request) (*Response, error)
}

// HTTPTransport is the default Transport backed by net/http. It does not follow redirects, keeps
// no cookies and lets net/http negotiate gzip.
type HTTPTransport struct {
	client  *http.Client
	timeout time.Duration
}

// NewHTTPTransport creates a transport with a total request timeout and a connect timeout.
func NewHTTPTransport(timeout, connectTimeout time.Duration) *HTTPTransport {
	dialer := &net.Dialer{Timeout: connectTimeout, KeepAlive: idleConnTimeout}

	return &HTTPTransport{
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				DialContext:         dialer.DialContext,
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        maxIdleConns,
				IdleConnTimeout:     idleConnTimeout,
				TLSHandshakeTimeout: tlsHandshakeTimeout,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		timeout: timeout,
	}
}

// String describes the transport.
func (t *HTTPTransport) String() string {
	return "lidl.HTTPTransport{timeout: " + t.timeout.String() + "}"
}

// Do sends the request.
func (t *HTTPTransport) Do(ctx context.Context, req *Request) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	httpRequest, err := http.NewRequestWithContext(ctx, req.Method, req.URL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", urlCause(err))
	}

	for _, header := range req.Headers {
		httpRequest.Header.Add(header.Name, header.Value)
	}

	httpResponse, err := t.client.Do(httpRequest)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", urlCause(err))
	}

	defer func() { _ = httpResponse.Body.Close() }()

	payload, err := io.ReadAll(io.LimitReader(httpResponse.Body, MaxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", urlCause(err))
	}

	if len(payload) > MaxResponseBytes {
		return nil, ErrResponseTooLarge
	}

	return &Response{Status: httpResponse.StatusCode, Body: payload, Headers: sortedHeaders(httpResponse.Header)}, nil
}

func sortedHeaders(headers http.Header) []Header {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}

	sort.Strings(names)

	result := make([]Header, 0, len(names))

	for _, name := range names {
		for _, value := range headers[name] {
			result = append(result, Header{Name: name, Value: value})
		}
	}

	return result
}

// urlCause drops the URL that net/http puts in its errors, which can hold a postal code.
func urlCause(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}

	return err
}
