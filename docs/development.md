# Development

How to build, check, lint, measure and benchmark this repository. When and how the checks are run before a
push and after merges (CI is manual) is in [testing-workflow.md](testing-workflow.md); the steps before a
release are in [release-checklist.md](release-checklist.md).

## Make targets

The root `Makefile` wraps the repo-wide checks: `make check` regenerates every `*.xg.go` and runs
`gofmt`/`vet`/`test`/lint for both native and `GOOS=js GOARCH=wasm` and for every nested module; `make docs`
regenerates every `docs/*.txt` API dump; `make generate` runs `go generate ./...` (which runs `go tool xgc .`).
`make ci-local` runs the `make` steps of the CI workflow on this machine (see
[testing-workflow.md](testing-workflow.md#running-the-ci-steps-locally)). The examples have their own
`Makefile`s, described in [examples.md](examples.md). Read a `Makefile` to see precisely what a shortcut expands
to, or run the commands by hand if you would rather not use `make` at all.

## Lint

`make lint`/`make wasm-lint` run `golangci-lint` (pinned as the tool dependency of its own module,
`tools/go.mod`, so the linter's large dependency tree -- protobuf and prometheus among it -- stays out of the
library's module graph; the Makefile builds the binary from `tools/` and runs it from the repository root, so
nobody needs a separate global install) the same native-then-`GOOS=js GOARCH=wasm` way `vet`/`wasm-vet` already
do, both wired into `make check`. `js`/`wasm`-only code (`canvas` and the examples) is invisible to a native-only
pass, so `wasm-lint` covers what `lint` alone can't see; see `.golangci.yml`'s own doc comment for why that needs
a host-native `golangci-lint` binary with `GOOS`/`GOARCH` set in its own environment rather than `go tool`
directly (which would try to cross-compile the linter itself into wasm and then fail to execute it).
`examples/` is linted like the library (`.golangci.yml`). golangci-lint does not cross module boundaries, so
`make lint-modules` runs the same pinned binary inside each nested module (the examples with their own `go.mod`
included).

## Coverage

`make coverage` runs the native (non-`js`/`wasm`) test suite with a coverage profile and prints the
per-function summary; `make coverage-html` turns the same profile into `coverage.out.html`, a browsable,
per-line annotated report (both `coverage.out` and `coverage.out.html` are gitignored -- regenerate rather than
commit them). `js`/`wasm`-only files (`canvas` and the examples) have no native test suite to profile this way;
their own coverage is whatever their example's headless-browser verification exercises, which this doesn't
measure.

`make coverage-badge` rewrites the coverage badge at the top of [README.md](../README.md) from that same profile
via `.github/scripts/gen-coverage-badge.sh` -- a small, dependency-free shell script that reads
`go tool cover -func`'s own "total:" line and rewrites the badge line to a static `img.shields.io/badge/...` URL
(color thresholds matching shields.io's own convention for a percentage badge), no API token or external account
needed. `img.shields.io` renders without a signed-in GitHub session, which a self-hosted SVG served via
`raw.githubusercontent.com` did not while the repository was private. The badge MUST stay a single
`![coverage](<url>)` line in README.md, since the script replaces only that URL.

The CI workflow (`ci.yml`) is manual: its `make coverage-badge` step proves the generator works but commits
nothing. The badge is updated by hand at each full run (`make coverage-badge`, then commit README.md), as
[testing-workflow.md](testing-workflow.md) describes.

## Benchmarks and profiles

`make bench` runs every Go benchmark in the module: `buffer`'s own `GapBuffer`-vs-naive-slice benchmarks (fast,
native) and `examples/domrt-bench`'s own patch/patchChildren benchmarks (drives a real, wasm-built page through
a real headless Chromium via chromedp, skipping itself rather than failing if Chromium isn't set up -- see that
example's `Makefile` and [examples.md](examples.md#examplesdomrt-bench)). `make perf` is `bench`'s profiling
counterpart: the same benchmarks, but with a CPU and memory profile captured per package under `perf/` (Go's own
`-cpuprofile`/`-memprofile`, which only work against a single package per `go test` invocation, so this
discovers every benchmark-bearing package first rather than hardcoding the list) -- inspect a profile with
`go tool pprof -top perf/<name>.cpu.out`. `make perf-clean` removes `perf/`.

## Shipping a wasm app

`cmd/wasmdist` writes a precompressed `.gz` (and `.br`) beside each file of a built wasm app (the
[OpenDocs](https://github.com/elaous/opendocs) showcase builds with it), ready to upload to any static host or to
serve with `wasmserve`; [deploy.md](deploy.md) has the recipe and the cache and compression settings (no
credentials needed).

## Git hooks (lint before you push)

The checks run locally before each push (CI is manual), so a lint failure caught here saves a round trip. Opt
in once per clone:

```
git config core.hooksPath .githooks
```

This points git at `.githooks/pre-push` (checked into this repo, since `.git/hooks/` itself never is), which runs
`make lint` before any `git push` leaves your machine.
