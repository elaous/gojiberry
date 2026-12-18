---
name: seal-fixtures
description: Use to build sealed-video fixtures (sealed clip, tamper variants, sidecar, optional 1 GiB sparse file) and serve them from a local CORS static server for the verifier page tests, or to start and stop that server by hand. Applies to verifier e2e tests and the account area tests.
---

# Seal fixtures

Fixtures are made at test time. Never commit seal's source, binaries or any file over 1 MB.

## Requirements

- `SEAL_SRC`: path to a seal checkout (builds `seal` and the test-only `testtsa`).
- `ffmpeg`, `python3`, `go`.
- When one is missing the script exits 3 so callers can skip.

## Commands

All take an output directory `OUT`:

```
SEAL_SRC=/path/to/seal scripts/fixtures.sh all [--big] OUT     # build, then start
SEAL_SRC=/path/to/seal scripts/fixtures.sh build [--big] OUT
scripts/fixtures.sh start OUT                                   # prints the base URL
scripts/fixtures.sh stop OUT
```

`build` seals two 3 s test clips under `OUT/store`, writes the tamper variants under `OUT/t/<variant>/<sha>/`
(every bundle file flipped, truncated or removed, plus a receipt change that MUST still pass), the alias, bare,
wrong-header and wrong-sidecar routes, and `OUT/fixtures.json`. `--big` adds a 1 GiB sparse file sealed with 4 MiB
chunks.

## fixtures.json

`base`, `sha`, `sha2`, `fingerprint`, `discovery[]` (name, url, method, manual pointers), `wrong_pointer[]`,
`variants[]` (name, file, url, `expect` pass or fail, `check` that MUST fail) and `big` when built.

## Server

`scripts/serve.go` serves `OUT` with CORS, the six `x-amz-meta-evidence-*` headers (under `/store/` only), Range
and a route override table. Dot files are never served. `stop` ends only the process recorded in `OUT/server.pid`.

## Use in tests

Call `fixtures.sh all` from the test, read `fixtures.json`, open the page with `?v=<base><url>`. See
`verifier/e2e_test.go`.
