---
title: Resilience and politeness
weight: 5
---

Every request goes through one layer with the same rules as the other ports.

## Spacing

`RequestInterval` (default 500 ms, 0 disables) is the minimum time between two requests of one client, across all hosts. It is measured from the end of the previous exchange, so slow responses do not add extra waiting. `Offers().Current` with the 14 default categories therefore takes roughly 14 requests plus 13 pauses. Spacing is per client: share one client and cache results. Concurrent callers of one client are serialised, so the spacing holds for them too.

## Reads

Up to `ReadAttempts` attempts (default 2, clamped to 1 to 3):

- Connection errors are retried after `250 ms x attempt`.
- HTTP 429 and 5xx are retried only when `Retry-After` is absent or at most 2 seconds, sleeping the `Retry-After` value (default 1 second).
- A longer `Retry-After` is returned in `Error.RetryAfter` and never slept. `Retry-After` accepts seconds or an RFC 7231 HTTP date, measured against the injected clock.
- API redirects (folder service, stores gateway) are not followed: a 3xx is a `redirect` error. Page redirects are followed at most twice, within the guard pattern of the requested page.
- The store key is rediscovered at most once per call after a rejection ([Data sources](data-sources.md)).

## Blocks and challenges

A 403, a page that is not of the expected content type, or a page that looks like a bot challenge ("just a moment", "access denied", a captcha, "are you a robot" in the markup outside script and style blocks) fails with `access_denied` and the message "... Bypassing bot protection is not supported.". It is never retried and the client does not try to get around it. If you see it, stop, wait and reduce your volume.

## Limits

Bodies over 8,000,000 bytes are cut off while downloading and fail with `invalid_response`. `Timeout` (20 s) and `ConnectTimeout` (5 s) apply to every request of the default transport. Cancelling the context stops the call, also while it waits between requests.

## Errors

| Reason | Meaning |
|---|---|
| `authentication` | The supplied store API key was rejected (HTTP 401) |
| `access_denied` | HTTP 403, a wrong content type or an access challenge |
| `not_found` | HTTP 404, an unknown folder, store, page or postal code |
| `rate_limited` | HTTP 429 (see `RetryAfter`) |
| `upstream` | Any other non-2xx status |
| `connection` | The service could not be reached, or the call was cancelled |
| `transport` | Exists for parity; never raised by this package |
| `invalid_response` | Malformed upstream data, not JSON, a changed page layout, or a body that is too large |
| `invalid_argument` | Invalid caller input, raised before any I/O |
| `configuration` | Invalid `Config`, raised by `New` |
| `redirect` | An API redirected, or a page redirected too often or to an unexpected location |
| `key_unavailable` | The store API key could not be found or was rejected after rediscovery |

Messages are fixed English strings. They never contain response bodies, headers, the store key or URLs with secrets, and errors are never chained to transport errors (which can embed the request). The only chained cause is a context error.

## Sleeping

All sleeping goes through `Clock`. Tests use `lidltest.FakeClock` and assert exact sleep sequences ([Testing](testing.md)).

## Being a good neighbour

Use the client for personal, non-commercial purposes, cache what you fetch (the folder changes weekly, categories daily at most), keep the default spacing, and keep the honest `User-Agent` with a contact address.
