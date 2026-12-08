# AGENTS.md

Unofficial, anonymous, read-only Go client for Lidl Netherlands (`lidl.nl`, the leaflet service, the stores gateway), package `lidl`, fakes in `lidltest`. It is the Go member of three packages (PHP, Go, Rust) that share one behaviour; the shared Lidl spec (including its Clarifications section) binds all three and the PHP package is the behavioural reference. No login, no writes, no search, no paging, no arbitrary URL fetch.

- Run `scripts/check.sh` (`FULL=1` adds the coverage floor of 85%). It must exit 0 with zero findings.
- Lints are strict (see `.golangci.yml`, from the go-strong baseline). Do not lower the configuration; use `//nolint:name // specific reason` sparingly.
- Every request goes through the unexported `exchanger` in `httpclient.go`, which owns spacing, retries, status mapping, the page redirect policy and challenge detection. Never bypass it. Time only goes through `Clock`; never call `time.Sleep` in library code.
- Page paths are validated against the fixed patterns in `input.go` before any request. They are what keeps the client inside `robots.txt`. Do not loosen them and do not add query strings, `/user-api/`, search or paging.
- The store API key is discovered from the public store search script, cached in memory only and sent as `x-apikey` to the stores gateway and nowhere else. Never write a real key into code, tests, fixtures, docs or logs; tests use `test-key-000000000000000000000000`. Keep `String` and `GoString` of `Client`, `Config`, `Request`, `Response` and `Header` redacting.
- Do not work around blocks: a 403 or a challenge is `access_denied` and is never retried.
- Goldens in `golden/` are canonical JSON and are byte-diffed against the other ports. Change them only for an intended behaviour change (`LIDL_UPDATE_GOLDEN=1 go test -run Golden .`). Fixtures in `testdata/` are real public captures: never edit or re-record them.
- Numbers that Lidl writes as decimals keep their upstream literal (`Number`); prices are integer cents.
- Error messages are fixed strings from the spec and never contain response bodies, headers, the key or URLs with secrets. Do not chain transport errors, only context errors.
- Offline tests only: no default test may call the network. Live tests are behind the `live` build tag and `LIDL_LIVE_TESTS=1`, anonymous and read-only; stop on any challenge.
- No comments beyond doc comments, no em-dashes. Do not name other projects or sites as a source or credit in code or docs.
