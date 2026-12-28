# Contributing to KillPort

Start with the [code of conduct](CODE_OF_CONDUCT.md). Use the bug report or
feature request form for public discussions. Follow [SECURITY.md](SECURITY.md)
to report a vulnerability privately.

## Set up a checkout

Use Git and Go 1.26 or later. Fork the repository, clone your fork using its
GitHub clone URL and open a terminal at the repository root. Start a branch
from an up-to-date `main`.

```sh
git switch -c improve-list-output
go version
go mod download
go mod verify
```

The Go module is `github.com/Ricrdoss/KillPort`. Keep that import path
when working in a fork. The commands below work without Make.
For linting, use the golangci-lint v2 release pinned in
[CI](.github/workflows/ci.yml).

## Run and build

```sh
go run ./cmd/killport
go run ./cmd/killport list --port 3000
go run ./cmd/killport list --json
go build -trimpath -o bin/ ./cmd/killport
```

The interactive view requires a terminal. Use `killport config path` to locate
your optional [settings](README.md#configuration). Test exit codes with the
built binary, since `go run` wraps nonzero program exits.

On Linux or macOS run `./bin/killport version`. On Windows run
`.\bin\killport.exe version`. Development builds can report `dev` and `unknown`
for release metadata. See the [release guide](packaging/README.md) for
snapshots, checksums and packaging templates.

## Code conventions

- Keep OS calls in `internal/platform`. Preserve the distinction between
  socket discovery, optional process metadata and termination checks.
- Share application behavior through `internal/service`. Keep Cobra and
  Bubble Tea focused on input and presentation.
- Pass contexts through blocking work. Preserve error categories when
  wrapping errors so CLI exit codes remain predictable.
- Treat process data as untrusted. Keep arguments out of logs, escape
  terminal control characters and never execute a discovered command.
- Use `gofmt`, document exported APIs and add focused tests. Explain new
  dependencies and include module file changes when necessary.

## Test and lint

Run these checks at the repository root. `gofmt -l .` should print nothing.
Format changed Go files with `gofmt -w` followed by their paths.

```sh
gofmt -l .
go mod tidy -diff
go vet ./...
golangci-lint run ./...
go test ./...
go test -race ./...
go build ./...
```

The race detector requires a supported platform, cgo and a compatible C
compiler. If a check cannot run locally, explain why in your pull request
and check the relevant CI results.

### Platform checks

- Run `go test -count=1 -v ./tests/integration` to check discovery of a
  temporary loopback listener owned by the test. IPv6 can be skipped if the
  host has no IPv6 loopback.
- For parser changes, add sanitized fixtures covering malformed records,
  shared ports and both address families. Test parsers on any host.
- For stop behavior, inject a fake provider and terminator. Cover declined
  confirmation, PID reuse, lost ownership, permission failures and timeouts.
  Never signal an unrelated process or assume a fixed port is safe to use.
- For UI changes, test filtering, resizing, long commands and confirmation
  prompts. Check that quitting restores the terminal.

CI runs on Linux, macOS and Windows. Identify which systems you actually
tested. A cross-build checks compilation only. See the
[platform notes](README.md#supported-platforms) for native dependencies and
termination limits.

## Open a pull request

1. Keep commits focused and use short, imperative subjects such as
   `Preserve IPv6 endpoints during refresh`. Explain the reason for
   non-obvious changes in the commit body.
2. Update the [README](README.md) and
   [unreleased changes](CHANGELOG.md#unreleased) when behavior changes.
   Document any impact on CLI or JSON consumers.
3. Review the diff for credentials, personal paths and raw process listings.
   Redact screenshots and logs before attaching them.
4. Open a pull request against `main`. Link the issue if applicable, describe
   the motivation and summarize tests, platform coverage and remaining risks.
   Follow up on review comments and CI failures.
