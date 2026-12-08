# Changelog

All notable changes to this project are documented in this file. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-08

### Added

- Unofficial, anonymous, read-only client for Lidl Netherlands: `Leaflets()` (the main folder of an ISO week by time, by date string or by slug, with pages, alt text, key words, linked products and related folders), `Stores()` (nearby search by coordinates or postal code, one store by object number, store page details), `Catalogue()` (category pages and product pages) and `Offers()` (Lidl Plus prices and markdowns derived from the category tiles).
- Store API key discovery from the public site, cached in memory per client, rediscovered once after a rejection; optional `WithStoresAPIKey`.
- Page path guards that keep every request inside what `robots.txt` allows; no arbitrary URL fetch.
- Resilience: bounded read retries, `Retry-After` handling (seconds and HTTP dates), request spacing (`WithRequestInterval`), no redirects from APIs, a small redirect policy for pages, bot challenges are reported and never retried.
- A single error type, `*Error`, with a `Reason`, optional HTTP status and `RetryAfter`, and one sentinel per reason for `errors.Is`.
- Pluggable `Transport` (`net/http` by default), `Clock` and `Geocoder` (PDOK by default).
- `lidltest` package with a fake transport, clock, harness and response factories.
- Canonical JSON encoding (`CanonicalJSON`) and `golden/` files shared byte for byte with the other language ports, fuzz targets and opt-in live tests behind the `live` build tag.
