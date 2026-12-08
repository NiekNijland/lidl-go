// Package lidl is an unofficial, anonymous, read-only client for Lidl Netherlands (lidl.nl). It is
// not affiliated with Lidl or the Schwarz Group.
//
// It reads the weekly folder (leaflet) with pages, alt text and key words, stores with opening hours
// (nearby search, postal code search, one store, store page details), the in-store catalogue category
// pages, product pages and a derived "current offers" list. There is no login, no Lidl Plus, no
// search, no paging, no write and no way to fetch an arbitrary URL: page paths are checked against
// fixed patterns that stay inside what robots.txt allows.
//
// The client is polite by construction: requests are spaced (500 ms by default), reads retry in a
// bounded way, and a 403 or a bot challenge is reported as ReasonAccessDenied and never retried or
// worked around. The store API needs a public key that Lidl embeds in its own website; the client
// finds it once per client and keeps it in memory only, and it never appears in an error, in printed
// output or on disk.
//
// Everything that touches the outside world (Transport, Clock, Geocoder) is injectable, and the
// lidltest package ships fakes and factories so tests never need the network. Every method takes a
// context first. All results encode to JSON with camelCase keys in declaration order; CanonicalJSON
// writes the form used by the golden files.
package lidl
