# Generated API docs

Plain-text `go doc -all` output for each public package, regenerate with:

```sh
go doc -all ./components > docs/components.txt
go doc -all ./devreload > docs/devreload.txt
go doc -all ./devwatch > docs/devwatch.txt
```

The API dumps of `xango` and `domrt` live in the xango repository,
[github.com/elaous/xango](https://github.com/elaous/xango).

Hand-written notes:

- `packages.md` -- the main packages in depth.
- `component-library.md` -- the catalogue of the `components` UI library.
- `examples.md` -- the runnable demos under `examples/` and how to run each.
- `development.md` -- make targets, lint, coverage and the README coverage badge, benchmarks, git hooks.
- `testing-workflow.md` -- when and how the checks run (CI is manual), and the tests that need a service.
- `limits-register.md` -- the limits no code change in this repository removes.
- `xango-canvas.md` -- how xango (function props, generic components, a
  possible `canvas/xango` renderer) can drive the canvas components.
- `deploy.md` -- deploying a wasm app: precompressed `.gz`/`.br`, the `application/wasm` type,
  cache headers, and nginx, Caddy and Go server settings.
- `e2e-helpers.md` -- how another module imports and runs the browser-test helpers `e2etest` and `screenreader`.
- `features.md` -- every feature of the editor with a picture and a few lines (the pictures come from OpenDocs, which regenerates them); `feature-testing.md` -- how to try each by hand and which test covers it.
