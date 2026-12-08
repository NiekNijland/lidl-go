package lidl

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
)

// Reason classifies an Error.
type Reason string

// The reasons of an Error.
const (
	// ReasonAuthentication means Lidl rejected the store API key supplied by the caller (HTTP 401).
	ReasonAuthentication Reason = "authentication"
	// ReasonAccessDenied is HTTP 403, a challenge page or unexpected content. It is never retried.
	ReasonAccessDenied Reason = "access_denied"
	// ReasonNotFound is HTTP 404, or an unknown store, folder or postal code.
	ReasonNotFound Reason = "not_found"
	// ReasonRateLimited is HTTP 429.
	ReasonRateLimited Reason = "rate_limited"
	// ReasonUpstream is any other non-success HTTP status.
	ReasonUpstream Reason = "upstream"
	// ReasonConnection means no HTTP response arrived (DNS, connect, TLS, timeout, cancellation).
	ReasonConnection Reason = "connection"
	// ReasonTransport exists for parity with the other ports. This package never raises it.
	ReasonTransport Reason = "transport"
	// ReasonInvalidResponse means Lidl answered with an unexpected shape, a changed page or too much data.
	ReasonInvalidResponse Reason = "invalid_response"
	// ReasonInvalidArgument means the caller supplied an invalid value; nothing was sent.
	ReasonInvalidArgument Reason = "invalid_argument"
	// ReasonConfiguration means the client was configured with an invalid value.
	ReasonConfiguration Reason = "configuration"
	// ReasonRedirect means an API redirected, or a page redirected too often or to an unexpected place.
	ReasonRedirect Reason = "redirect"
	// ReasonKeyUnavailable means the store API key could not be found or was rejected after rediscovery.
	ReasonKeyUnavailable Reason = "key_unavailable"
)

const accessDeniedHint = "Bypassing bot protection is not supported."

// Error is the error type of this package. Messages never contain response bodies, headers, the store
// API key or URLs with secrets.
//
// Use errors.Is with the Err sentinels to test the reason, and errors.As to read the fields. A
// context error that interrupts a call is available through errors.Is(err, context.Canceled) and
// friends.
type Error struct {
	// Reason classifies the error.
	Reason Reason
	// Message is the human readable message.
	Message string
	// Status is the HTTP status of the failing response, 0 when there was none.
	Status int
	// RetryAfter is the Retry-After value of the answer; see HasRetryAfter.
	RetryAfter time.Duration
	// HasRetryAfter reports whether the answer carried a usable Retry-After value.
	HasRetryAfter bool
	// Cause is the underlying error, when there is one. It is not part of Message.
	Cause error
}

// Sentinels for errors.Is, one per Reason.
var (
	// ErrAuthentication matches ReasonAuthentication.
	ErrAuthentication = &Error{Reason: ReasonAuthentication}
	// ErrAccessDenied matches ReasonAccessDenied.
	ErrAccessDenied = &Error{Reason: ReasonAccessDenied}
	// ErrNotFound matches ReasonNotFound.
	ErrNotFound = &Error{Reason: ReasonNotFound}
	// ErrRateLimited matches ReasonRateLimited.
	ErrRateLimited = &Error{Reason: ReasonRateLimited}
	// ErrUpstream matches ReasonUpstream.
	ErrUpstream = &Error{Reason: ReasonUpstream}
	// ErrConnection matches ReasonConnection.
	ErrConnection = &Error{Reason: ReasonConnection}
	// ErrTransport matches ReasonTransport.
	ErrTransport = &Error{Reason: ReasonTransport}
	// ErrInvalidResponse matches ReasonInvalidResponse.
	ErrInvalidResponse = &Error{Reason: ReasonInvalidResponse}
	// ErrInvalidArgument matches ReasonInvalidArgument.
	ErrInvalidArgument = &Error{Reason: ReasonInvalidArgument}
	// ErrConfiguration matches ReasonConfiguration.
	ErrConfiguration = &Error{Reason: ReasonConfiguration}
	// ErrRedirect matches ReasonRedirect.
	ErrRedirect = &Error{Reason: ReasonRedirect}
	// ErrKeyUnavailable matches ReasonKeyUnavailable.
	ErrKeyUnavailable = &Error{Reason: ReasonKeyUnavailable}
	// ErrResponseTooLarge is what a Transport returns when a body exceeds the size limit and the
	// transfer was stopped. The client reports it as ReasonInvalidResponse and never retries it.
	ErrResponseTooLarge = errors.New("response too large")
)

// Error returns the message, or the reason for a sentinel.
func (e *Error) Error() string {
	if e.Message == "" {
		return string(e.Reason)
	}

	return e.Message
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error {
	return e.Cause
}

// Is reports whether target is an Error sentinel (an Error without a message) of the same reason.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	if !ok || other.Message != "" {
		return false
	}

	return other.Reason == e.Reason
}

// ReasonOf returns the reason of the first Error in the chain of err.
func ReasonOf(err error) (Reason, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target.Reason, true
	}

	return "", false
}

func invalidArgument(message string) *Error {
	return &Error{Reason: ReasonInvalidArgument, Message: message}
}

func configurationError(message string) *Error {
	return &Error{Reason: ReasonConfiguration, Message: message}
}

func malformed() *Error {
	return &Error{
		Reason:  ReasonInvalidResponse,
		Message: "Lidl returned an unexpected response shape. The upstream contract may have changed.",
	}
}

func layoutChanged() *Error {
	return &Error{Reason: ReasonInvalidResponse, Message: "The Lidl page layout changed."}
}

func notJSON(status int) *Error {
	return &Error{Reason: ReasonInvalidResponse, Message: "Lidl returned a non-JSON response.", Status: status}
}

func tooLarge(status int) *Error {
	return &Error{Reason: ReasonInvalidResponse, Message: "The Lidl response is too large.", Status: status}
}

func notFound(message string, status int) *Error {
	return &Error{Reason: ReasonNotFound, Message: message, Status: status}
}

func accessDenied(status int) *Error {
	message := "Lidl returned a challenge or unexpected content (HTTP " + strconv.Itoa(status) + "). " + accessDeniedHint
	if status == http.StatusForbidden {
		message = "Lidl denied the request (HTTP 403). " + accessDeniedHint
	}

	return &Error{Reason: ReasonAccessDenied, Message: message, Status: status}
}

func httpFailure(status int, retryAfter time.Duration, hasRetryAfter bool) *Error {
	switch {
	case status >= http.StatusMultipleChoices && status < http.StatusBadRequest:
		return &Error{Reason: ReasonRedirect, Message: "Lidl redirected an API request. Redirects are not followed.", Status: status}
	case status == http.StatusForbidden:
		return accessDenied(status)
	case status == http.StatusNotFound:
		return notFound("Lidl request failed (HTTP 404).", status)
	}

	reason := ReasonUpstream
	if status == http.StatusTooManyRequests {
		reason = ReasonRateLimited
	}

	return &Error{
		Reason:        reason,
		Message:       "Lidl request failed (HTTP " + strconv.Itoa(status) + ").",
		Status:        status,
		RetryAfter:    retryAfter,
		HasRetryAfter: hasRetryAfter,
	}
}

func connectionFailure(cause error) *Error {
	return &Error{
		Reason:  ReasonConnection,
		Message: "Cannot reach Lidl. Check connectivity before trying again.",
		Cause:   cause,
	}
}

func cancelled(ctx context.Context) *Error {
	return connectionFailure(ctx.Err())
}
