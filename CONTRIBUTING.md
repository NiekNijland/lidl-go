# Contributing

Contributions are welcome. Before opening a pull request run `scripts/check.sh` (set `FULL=1` for the coverage gate); see [docs/testing.md](docs/testing.md).

- Include a regression test for every bug fix and update the Markdown examples when the public API changes.
- Follow the go-strong house rules enforced by `.golangci.yml`: errors are values wrapped with `%w`, `context.Context` first, no package-level mutable state, no `init()`, no panics or printing in library code, doc comments on every exported identifier, external test packages with `t.Parallel()`.
- Where a linter is wrong for one spot use `//nolint:name // specific reason`; never lower the configuration.
- Keep `go.sum` committed if the module ever gets dependencies, so CI is reproducible.
- Keep the wire details exact, and stay anonymous and read-only. Do not add a login, a write, a search or paging request, or any way around a block or bot challenge. Page paths must stay inside the guard patterns.
- Behaviour is shared with the PHP and Rust packages. A change to a field name, error reason, validation bound or golden file has to be made in all three. `golden/` must stay byte-identical; change it only for an intended change, with `LIDL_UPDATE_GOLDEN=1 go test -run Golden .`, and say so in the pull request.
- Never commit the Lidl store API key, real personal data or credentials. Tests use fake keys such as `test-key-000000000000000000000000`. Fixtures are public captures and must not be edited or re-recorded in a pull request.
- Error messages must never contain the store key, response bodies, headers or URLs with secrets.
- Do not add comments that restate code, and no em-dashes in text.
