package lidl

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
	"github.com/NiekNijland/lidl-go/internal/retryafter"
)

const (
	maxPageRedirects  = 2
	maxRetryAfter     = 2 * time.Second
	defaultRetryAfter = time.Second
	connectionBackoff = 250 * time.Millisecond
	jsonAccept        = "application/json"
	htmlAccept        = "text/html"
	scriptAccept      = "text/javascript"
)

// pageKind selects the Accept header and the expected content type of a page request.
type pageKind int

const (
	pageHTML pageKind = iota
	pageScript
)

func (k pageKind) accept() string {
	if k == pageScript {
		return scriptAccept
	}

	return htmlAccept
}

func (k pageKind) contentTypePart() string {
	if k == pageScript {
		return "javascript"
	}

	return "html"
}

// exchanger is the resilience layer around one Transport. Everything is a read: GET only, request
// spacing across all hosts, bounded retries, no redirects for APIs, a validated redirect policy for
// pages, status mapping and bot challenge detection. It can only request URLs its callers build from
// the configured base URLs plus fixed paths.
type exchanger struct {
	transport Transport
	clock     Clock
	cfg       Config
	gate      chan struct{}
	lastEnd   time.Time
	hasLast   bool
}

func newExchanger(transport Transport, clock Clock, cfg Config) *exchanger {
	return &exchanger{transport: transport, clock: clock, cfg: cfg, gate: make(chan struct{}, 1)}
}

type attemptResult struct {
	response     *Response
	transportErr error
	stop         *Error
}

// once performs one transport call, spaced from the end of the previous exchange. Calls of one
// client are serialised so the spacing holds for concurrent callers too.
func (e *exchanger) once(ctx context.Context, request *Request) attemptResult {
	if ctx.Err() != nil {
		return attemptResult{stop: cancelled(ctx)}
	}

	select {
	case e.gate <- struct{}{}:
	case <-ctx.Done():
		return attemptResult{stop: cancelled(ctx)}
	}

	defer func() { <-e.gate }()

	if err := e.pace(ctx); err != nil {
		return attemptResult{stop: err}
	}

	response, err := e.transport.Do(ctx, request)
	e.lastEnd = e.clock.Now()
	e.hasLast = true

	return attemptResult{response: response, transportErr: err}
}

func (e *exchanger) pace(ctx context.Context) *Error {
	interval := e.cfg.RequestInterval
	if interval <= 0 || !e.hasLast {
		return nil
	}

	if wait := interval - e.clock.Now().Sub(e.lastEnd); wait > 0 {
		return e.sleep(ctx, wait)
	}

	return nil
}

func (e *exchanger) sleep(ctx context.Context, wait time.Duration) *Error {
	if err := e.clock.Sleep(ctx, wait); err != nil {
		return connectionFailure(errors.Join(ctx.Err(), err))
	}

	return nil
}

// exchange performs one read with spacing and retries. It returns the final response of any status;
// only a failure to get a response is an error.
func (e *exchanger) exchange(ctx context.Context, rawURL, accept string, extra ...Header) (*Response, error) {
	headers := append([]Header{{Name: "Accept", Value: accept}, {Name: "User-Agent", Value: e.cfg.UserAgent}}, extra...)
	request := &Request{Method: http.MethodGet, URL: rawURL, Headers: headers}
	attempts := e.cfg.attempts()

	for attempt := 1; ; attempt++ {
		result := e.once(ctx, request)

		switch {
		case result.stop != nil:
			return nil, result.stop
		case result.transportErr != nil:
			if failure := e.transportFailure(ctx, result.transportErr, attempt, attempts); failure != nil {
				return nil, failure
			}
		default:
			wait, retry := e.retryWait(result.response, attempt, attempts)
			if !retry {
				return result.response, nil
			}

			if err := e.sleep(ctx, wait); err != nil {
				return nil, err
			}
		}
	}
}

// transportFailure decides after a failed transport call: nil means "retry", after sleeping.
func (e *exchanger) transportFailure(ctx context.Context, cause error, attempt, attempts int) *Error {
	switch {
	case errors.Is(cause, ErrResponseTooLarge):
		return tooLarge(0)
	case ctx.Err() != nil:
		return cancelled(ctx)
	case attempt >= attempts:
		return connectionFailure(nil)
	}

	return e.sleep(ctx, connectionBackoff*time.Duration(attempt))
}

func (e *exchanger) retryWait(response *Response, attempt, attempts int) (time.Duration, bool) {
	transient := response.Status >= http.StatusInternalServerError || response.Status == http.StatusTooManyRequests
	if !transient || attempt >= attempts {
		return 0, false
	}

	after, has := e.retryAfter(response)
	if has && after > maxRetryAfter {
		return 0, false
	}

	if !has {
		return defaultRetryAfter, true
	}

	return after, true
}

func (e *exchanger) retryAfter(response *Response) (time.Duration, bool) {
	seconds, ok := retryafter.Parse(response.Header("retry-after"), e.clock.Now())
	if !ok {
		return 0, false
	}

	return time.Duration(seconds) * time.Second, true
}

// failure maps a non-success response to an Error.
func (e *exchanger) failure(response *Response) *Error {
	after, has := e.retryAfter(response)

	return httpFailure(response.Status, after, has)
}

func (e *exchanger) assertSuccessful(response *Response) error {
	if response.Status < http.StatusOK || response.Status >= http.StatusMultipleChoices {
		return e.failure(response)
	}

	return nil
}

// getJSON reads a JSON API endpoint (redirects are never followed) and returns its top-level object.
func (e *exchanger) getJSON(ctx context.Context, rawURL string, extra ...Header) (*jsontree.Object, error) {
	response, err := e.exchange(ctx, rawURL, jsonAccept, extra...)
	if err != nil {
		return nil, err
	}

	return e.decodeJSON(response)
}

func (e *exchanger) decodeJSON(response *Response) (*jsontree.Object, error) {
	if err := e.assertSuccessful(response); err != nil {
		return nil, err
	}

	if !strings.Contains(strings.ToLower(response.Header("content-type")), "json") {
		return nil, accessDenied(response.Status)
	}

	if len(response.Body) > MaxResponseBytes {
		return nil, tooLarge(response.Status)
	}

	data, err := jsontree.Parse(string(response.Body), jsontree.MaxDepth)
	if err != nil || data == nil {
		return nil, notJSON(response.Status)
	}

	return asObject(data)
}

// getPage reads one page of the website. Up to two redirects are followed, each only to the same
// origin and to a path that matches pattern again (a slug fix is allowed). HTML is checked for bot
// challenges.
func (e *exchanger) getPage(ctx context.Context, path string, pattern *regexp.Regexp, kind pageKind) (string, error) {
	for redirects := 0; ; redirects++ {
		response, err := e.exchange(ctx, e.cfg.WebsiteBaseURL+path, kind.accept())
		if err != nil {
			return "", err
		}

		if response.Status < http.StatusMultipleChoices || response.Status >= http.StatusBadRequest {
			return e.decodePage(response, kind)
		}

		if redirects == maxPageRedirects {
			return "", &Error{Reason: ReasonRedirect, Message: "Lidl returned too many redirects.", Status: response.Status}
		}

		next, ok := e.localPath(response.Header("location"), pattern)
		if !ok {
			return "", &Error{Reason: ReasonRedirect, Message: "Lidl redirected to an unexpected location.", Status: response.Status}
		}

		path = next
	}
}

func (e *exchanger) decodePage(response *Response, kind pageKind) (string, error) {
	if err := e.assertSuccessful(response); err != nil {
		return "", err
	}

	if !strings.Contains(strings.ToLower(response.Header("content-type")), kind.contentTypePart()) {
		return "", accessDenied(response.Status)
	}

	if len(response.Body) > MaxResponseBytes {
		return "", tooLarge(response.Status)
	}

	body := string(response.Body)
	if kind == pageHTML && looksLikeChallenge(body) {
		return "", accessDenied(response.Status)
	}

	return body, nil
}

// localPath returns the path of a redirect target when it stays on the configured website origin and
// matches the pattern.
func (e *exchanger) localPath(location string, pattern *regexp.Regexp) (string, bool) {
	if strings.HasPrefix(location, "/") && !strings.HasPrefix(location, "//") {
		return location, pattern.MatchString(location)
	}

	if hasForbiddenRedirectByte(location) {
		return "", false
	}

	origin, ok := e.websiteOrigin()
	if !ok {
		return "", false
	}

	rest, found := strings.CutPrefix(location, origin.scheme+"://")
	if !found {
		return "", false
	}

	host, path, _ := strings.Cut(rest, "/")
	path = "/" + path

	if !strings.EqualFold(host, origin.authority) || !pattern.MatchString(path) {
		return "", false
	}

	return path, true
}

type origin struct {
	scheme    string
	authority string
}

func (e *exchanger) websiteOrigin() (origin, bool) {
	scheme, rest, found := strings.Cut(e.cfg.WebsiteBaseURL, "://")
	if !found {
		return origin{}, false
	}

	authority, _, _ := strings.Cut(rest, "/")

	return origin{scheme: scheme, authority: authority}, true
}

func hasForbiddenRedirectByte(location string) bool {
	return strings.ContainsAny(location, "?#\\") || strings.IndexFunc(location, func(char rune) bool {
		return char <= ' ' || char == 0x7f
	}) >= 0
}

var (
	challengeStartPattern = regexp.MustCompile(`(?i)<(script|style)\b[^>]*>`)
	scriptEndPattern      = regexp.MustCompile(`(?i)</script\s*>`)
	styleEndPattern       = regexp.MustCompile(`(?i)</style\s*>`)
	challengeWords        = regexp.MustCompile(`(?i)just a moment|access denied|captcha|are you a robot`)
)

func closingTag(tag string) *regexp.Regexp {
	if tag == "script" {
		return scriptEndPattern
	}

	return styleEndPattern
}

// looksLikeChallenge reports a case-insensitive "just a moment", "access denied", "captcha" or "are
// you a robot" in the markup. Script and style blocks are ignored: real pages carry a captcha site
// key in their inline configuration.
func looksLikeChallenge(html string) bool {
	return challengeWords.MatchString(stripScriptsAndStyles(html))
}

func stripScriptsAndStyles(html string) string {
	var out strings.Builder

	missing := map[string]bool{}
	pos := 0

	for pos < len(html) {
		loc := challengeStartPattern.FindStringSubmatchIndex(html[pos:])
		if loc == nil {
			break
		}

		start := pos + loc[0]
		tag := strings.ToLower(html[pos+loc[2] : pos+loc[3]])
		afterStart := pos + loc[1]

		end := []int(nil)
		if !missing[tag] {
			end = closingTag(tag).FindStringIndex(html[afterStart:])
		}

		if end == nil {
			missing[tag] = true

			out.WriteString(html[pos : start+1])
			pos = start + 1

			continue
		}

		out.WriteString(html[pos:start])
		out.WriteByte(' ')

		pos = afterStart + end[1]
	}

	out.WriteString(html[pos:])

	return out.String()
}
