# gojiberry

[![CI](https://github.com/elaous/gojiberry/actions/workflows/ci.yml/badge.svg)](https://github.com/elaous/gojiberry/actions/workflows/ci.yml)
![coverage](https://img.shields.io/badge/coverage-89.0%25-97CA00)

Go packages for building a collaborative document editor and its server: a ready-made component library written in
[Xangô](https://github.com/elaous/xango) markup, a canvas text engine, offline-first sync (`crdt`, `syncserver`), document
storage (`docstore`, `docfile`), sign-in (`auth`), and speech, translation and braille proxies.

## Licence

Free software under the **GNU Affero General Public License, version 3** ([LICENSE](LICENSE)). If you run a changed version for
other people over a network, the AGPL asks you to offer them its source. The project asks for credit ([NOTICE](NOTICE)), and
a **commercial licence** is available for use the AGPL does not fit ([COMMERCIAL.md](COMMERCIAL.md)). Contributions are
accepted on the terms in [CONTRIBUTING.md](CONTRIBUTING.md); [docs/licence.md](docs/licence.md) says what is and is not settled.


## Xangô

The `.xg` files here (the components, the examples) are written in [Xangô](https://github.com/elaous/xango), a
JSX-style renderer for Go with its own repository (the `xango` runtime, the `xgc` compiler, the `domrt` browser
runtime). Gojiberry pins `xgc` as a Go tool in `go.mod`: `go generate ./...` (`make generate`) runs
`go tool xgc .`. To move to another Xangô release, run
`go get github.com/elaous/xango@vX.Y.Z && go mod tidy && make generate` and commit the regenerated `.xg.go` files.

## Getting Started

Requires Go 1.26+. Add the module to your project:

```sh
go get github.com/elaous/gojiberry@latest
```

To work against a local checkout instead, add a `replace` directive, as the separate-module examples under
`examples/` do:

```
# your-project/go.mod
require github.com/elaous/gojiberry v0.1.3
replace github.com/elaous/gojiberry => /path/to/gojiberry
```

A minimal program that renders a component to HTML on the server:

```go
package main

import (
	"log"
	"os"

	"github.com/elaous/gojiberry/components"
	"github.com/elaous/xango"
)

func main() {
	page := components.RadioGroup(components.RadioGroupProps{
		Name:     "plan",
		Options:  []components.RadioOption{{Value: "free", Label: "Free"}, {Value: "pro", Label: "Pro"}},
		Selected: "free",
	})
	if err := xango.Render(os.Stdout, page); err != nil {
		log.Fatal(err)
	}
}
```

The same component mounts in the browser from a WASM build with `domrt.Mount`/`Update`. How to write `.xg`
components and render them is in the [Xangô README](https://github.com/elaous/xango#readme).

## Packages

| Package | What it does |
| --- | --- |
| [`components`](docs/component-library.md) | Ready-made UI components (buttons, dialogs, tables, pickers, ...) for server and WASM pages |
| [`canvas`](docs/packages.md#canvas) | Components drawn on an HTML `<canvas>`: text flow, pages, tables, images, editing features |
| [`buffer`](docs/packages.md#buffer) | `GapBuffer[T]`, a generic gap buffer for text editing |
| [`crdt`](docs/packages.md#crdt) | Offline-first sync engine: a last-writer-wins register per document block |
| [`syncserver`](docs/packages.md#syncserver) | HTTP relay for CRDT ops and presence (`cmd/syncserver`) |
| [`docfile`, `saver`, `transfer`](docs/packages.md#docfile-saver-transfer) | The document model, saving to named targets, import and export |
| [`docstore`](docs/packages.md#docstore) | Storage-agnostic document server and adapters: memory, files, SQLite, Postgres, MongoDB, S3/MinIO, blob (`cmd/docstore`) |
| [`auth`](docs/packages.md#auth) | OpenID Connect sign-in with bearer-token sessions |
| [`fonts`](docs/packages.md#fonts), [`fontserver`](docs/packages.md#fontserver) | Finding and loading fonts; a font server for local files and Google Fonts (`cmd/fontserver`) |
| [`translate/server`](docs/packages.md#translateserver), [`voice/server`](docs/packages.md#voiceserver), [`braille/server`](docs/packages.md#brailleserver) | Translation (DeepL), speech (Piper, whisper.cpp) and braille (liblouis) proxies |
| [`devreload`, `devwatch`](docs/packages.md#devreload-and-devwatch) | Dev-mode watch, rebuild, restart and reload loop (`cmd/xgdev`) |

The full descriptions are in [docs/packages.md](docs/packages.md); the API is in each package's doc comments.

## Component library

`components` has over thirty components, from `Button`, `Tabs` and `Dropdown` to `Modal`, `DataTable` and
`Theme`. None of them import `domrt` or `syscall/js`, so one component works in a server-rendered page and in a
WASM page. The catalogue, with notes on each, is in [docs/component-library.md](docs/component-library.md), and a
live gallery is [`examples/wasm-components-demo`](docs/examples.md#exampleswasm-components-demo).

## Documentation

- [Packages](docs/packages.md), [component library](docs/component-library.md) and [examples](docs/examples.md)
- [Features of the editor](docs/features.md), with a picture of each, and [how to try each](docs/feature-testing.md)
- [Canvas status](docs/canvas-todo.md) and [using xango with the canvas](docs/xango-canvas.md)
- [Saving, importing and fonts](docs/saving.md)
- [Configuration](docs/configuration.md) of the servers, and [who may call them](docs/server-access.md)
- [Deploying a wasm app](docs/deploy.md)
- [Development](docs/development.md), the [testing workflow](docs/testing-workflow.md) and the
  [browser-test helpers](docs/e2e-helpers.md)
- [Roadmap](docs/roadmap.md) and its [status](docs/status.md)
- [Limits register](docs/limits-register.md)
- [Licence and credits](docs/licence.md)
- [docs/README.md](docs/README.md): notes on the generated API dumps and a list of some design pages

## Development

```sh
make check     # generate, gofmt, vet, test and lint, native and GOOS=js GOARCH=wasm, every nested module
make lint      # golangci-lint, pinned in tools/go.mod (make wasm-lint for the wasm build)
make coverage  # native test suite with a coverage profile
```

CI is manual; the checks run locally before each push. Opt in to the pre-push lint hook with
`git config core.hooksPath .githooks`. Everything else (coverage badge, benchmarks, profiles, wasm builds) is in
[docs/development.md](docs/development.md) and [docs/testing-workflow.md](docs/testing-workflow.md).

## Known limitations

The limits no code change here removes are in the [limits register](docs/limits-register.md); unfinished work is
in the [roadmap backlog](docs/roadmap.md#backlog-from-the-limits-review). `DataTable` and `Grid` render every row
(no virtualization): see [docs/component-library.md](docs/component-library.md#datatable-dataview-and-grid).
