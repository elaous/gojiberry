# Examples

Runnable demos under `examples/`. This page covers the main demos; the rest are listed at the end. Most of the
larger ones have a `Makefile` (`make run`; some also `test`, `wasm`, `serve`, `clean` or `bench`) that runs the
commands their section shows; read the `Makefile` to see what a target expands to, or run the commands by hand.
The canvas and style-editor demos' `Makefile`s are empty: use the commands in their section. `examples/canvas-app` and
`examples/collab-editor-app` are separate Go modules that `replace` `github.com/elaous/gojiberry` with this
checkout, so they depend on it the way a consumer would.
The packages they use are described in [packages.md](packages.md) and [component-library.md](component-library.md).

## Canvas demos

`examples/canvas-table-demo`, `examples/canvas-flow-demo`, `examples/canvas-image-demo`,
`examples/canvas-scroll-demo`, `examples/canvas-document-demo` and `examples/canvas-xango-demo` each show
components of the [`canvas`](packages.md#canvas) package and carry a chromedp e2e test run by `go test` (skipped
when no Chromium is found). `examples/wasm-style-editor-demo` shows the `fonts`-backed `FontSelector` and
`StyleEditor` and has the same kind of test. `go test ./examples/<name>/` builds the demo's `main.wasm` and runs
its test; to open one in a browser:

```
GOOS=js GOARCH=wasm go build -o examples/<name>/main.wasm ./examples/<name>/
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" examples/<name>/
cd examples/<name> && python3 -m http.server 8080
# open http://localhost:8080/
```

`examples/generic-list-demo` renders a generic `.xg` component with a function prop to HTML
(`go run ./examples/generic-list-demo`). The full editor, with every feature on, is
[OpenDocs](https://github.com/elaous/opendocs).

## `examples/wasm-components-demo`

A gallery of every component in
`components` that draws something, each wired to real local state and mounted with
`domrt.Mount`/`Update`. `AccessibleText`, `Announcer`, `ContextProvider` and `TypingLive` draw nothing
visible and are left out; `coverage_test.go` fails when any other component is missing.

The layout, editing, review and file components (`layout.go`, `editor.go`, `review.go`, `files.go`) show
sample data in local state. `demos_test.go` checks that each of their sections draws, clicks their first
buttons, drives a few of them and runs axe
on `DocumentView`, which opens over the gallery because it is a whole page.

The controls in `main.xg` are verified against a real headless Chromium,
each driven through its actual
interactivity (clicking a tab/accordion header/carousel arrow/wizard
step, opening the dropdown and picking a multi-select option,
removing a chip, dragging the slider, setting the date/color inputs,
uploading a real file read back through `FileUploader` + the File
API, a real right-click opening `ContextMenu` at the actual click
position then closing it via an item selection and, separately, via
an outside click on its backdrop, hovering to reveal a `Tooltip` --
checked via its bubble's real computed opacity, not just DOM
presence, since it's always in the DOM -- confirming `Loader`
and both `Progress` variants are actually animating via their
computed `animation-name`, opening a `Modal` and closing it with a
real click on its backdrop (not the box itself, proving a click
inside the content can't accidentally trigger it), a `Dialog`
closed three different ways (Cancel, Save, backdrop) each setting a
distinct result, `Confirm`/`Alert` each checked for
`role="alertdialog"` plus both of their outcomes, a `Toast`
dismissed via its own close button, toggling `Checkbox`/`Switch` and
a multi-select `CheckboxGroup`, typing into an `OTPInput` and
confirming focus genuinely advances/retreats across its boxes via
`document.activeElement` (not just that the value changed), a
`Breadcrumbs` click checked to both fire its handler and, via
`PreventDefault`, not actually navigate the page, `Pagination`
checked for its ellipsis windowing at a large page count plus
jumping to a specific page, an `Avatar` checked in both its image and
initials-fallback form, typing into `Search` and picking a real
suggestion from the resulting list, and opening/closing both
`ImageZoom` (via its own backdrop) and `Popover` (via its own
backdrop, with the panel's content checked for real visibility), not
just a compile check:

```
go generate ./...
GOOS=js GOARCH=wasm go build -o examples/wasm-components-demo/main.wasm ./examples/wasm-components-demo/
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" examples/wasm-components-demo/
cp components/*.css examples/wasm-components-demo/
cd examples/wasm-components-demo && python3 -m http.server 8080
# open http://localhost:8080/
```

## `examples/canvas-app`

The big one: a bare-minimum Google-Docs-style
typing canvas tying together xango SSR pages (a CSS import for the
page's stylesheet, `@title`, and `@wasm` for the autosave client's bootstrap `<script>`
tags — neither page hand-writes either), a WASM autosave client
(`domrt.Mount`/`Update` plus `domrt/browser.FetchOpts` for the
debounced `PUT`), real Postgres
via `database/sql` (Docker Compose for local dev, schema managed with
[Atlas](https://atlasgo.io)'s versioned migrations), and
Encore-annotated handlers for the same business logic. `make run`
chains the whole thing together; `make watch` (`cmd/devwatch`)
rebuilds and restarts on every save and reloads the open tab
automatically, no true WASM hot-swapping but genuinely verified end
to end. It's a separate Go module
(`examples/canvas-app/go.mod`, `replace`-ing this repo) so it depends
on gojiberry the way an actual consumer would. See
`examples/canvas-app/README.md` for what's
genuinely verified here (the xango pages, the WASM client against a
real headless browser, the store against a real Postgres) versus
what's best-effort and unverified (the `//encore:api` handlers'
actual behavior under `encore run`, since this sandbox's network
policy blocked the Encore CLI installer).

## `examples/showcase-app`

Every capability of the library, on one page: the
full 37-component gallery, `domrt/browser`'s core wrappers plus DOM
extras (fetch/localStorage/window+document dimensions/scroll/style/
SVG/image loading/form submission/cookies/custom events/global error
capture/geolocation), the newer platform wrappers (IndexedDB/
MediaDevices/IntersectionObserver/ResizeObserver/drag-and-drop/
Clipboard), Canvas2D/WebGL, typed elements + the File API,
client-side routing, and a Web Worker round trip — each section
wired up exactly the way its original standalone demo did (the
sections are literally that code, consolidated), so nothing here is
a simplified restatement. Verified against a real headless Chromium,
section by section, the same real checks each standalone demo uses
(a genuine `IntersectionObserver` flip from off-screen to
intersecting once its element is actually scrolled into view in this
longer, merged page, unlike the standalone demo where it starts
already visible):

```
go generate ./...
GOOS=js GOARCH=wasm go build -o examples/showcase-app/main.wasm ./examples/showcase-app/
(cd examples/showcase-app/worker && GOOS=js GOARCH=wasm go build -o ../worker.wasm .)
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" examples/showcase-app/
cp components/*.css examples/showcase-app/
cd examples/showcase-app && python3 -m http.server 8080
# open http://localhost:8080/
```

## `examples/canvas-editor-app`

A document editor whose content is
drawn directly onto an HTML5 `<canvas>` via `domrt/html`'s
`Context2D`, the way Google Docs' own editor renders (not
`contenteditable`, not a `<textarea>` — see `examples/canvas-app`
above for the latter). `model.go` holds the document as a
`buffer.GapBuffer` of `char` (a rune paired with its own `Bold`/
`Italic` in one buffer, not two parallel slices — see
[`buffer`](packages.md#buffer)), so insert/delete/selection/format toggling stay O(1)
amortized even in a large document instead of an O(n) slice shift on
every keystroke; `layout.go` word-wraps it
against the canvas's own `MeasureTextWidth` so layout always matches
what's actually drawn, and hit-tests a click/drag position back to a
character index. Real keyboard input (including paste and IME
composition) comes from a visually-hidden `<input>` kept focused
behind the canvas: character insertion rides its native "input"
event (read the value, insert it, clear the field so the next
keystroke starts clean), while arrows/Backspace/Delete/Enter are
intercepted on "keydown" via two small additions this example
motivated — `Element.OnKeyDown`/`OnKeyUp` (a typed `KeyEvent`) and
`Element.OnMouseDown`/`OnMouseMove`/`OnMouseUp` (a typed
`MouseEvent`) — since xango.Event carries neither key nor position
information. A real, non-obvious gotcha surfaced building this:
clicking a non-focusable element like a bare canvas makes the
browser clear focus right after every mousedown handler returns,
silently undoing a same-handler call to focus the hidden input,
unless `MouseEvent.PreventDefault` is called first. Content
autosaves to `localStorage` as a run-length-encoded JSON array.

`linewise.go` adds VSCode-style commands on top of the same buffer:
Ctrl/Cmd+Left/Right jumps (and, with Shift, selects) by word boundary;
Alt+Up/Down moves the *logical* line under the cursor (a run
delimited by `'\n'`, deliberately distinct from `layout.go`'s
word-*wrapped* visual row — one logical line soft-wrapped across
three rows is still one line to this command); Shift+Alt+Down
duplicates it; Ctrl/Cmd+Shift+U/L upper/lowercases the current
selection. The canvas also now scrolls: `Element.OnWheel` (another
small addition this example motivated, alongside `domrt/html`'s new
`Selection`/`GetSelection` wrapper) drives a `scrollY` offset that
every draw call and hit-test subtracts/adds, clamped to the
document's actual content height, with the viewport auto-following
the cursor on every edit *except* a manual wheel-scroll or the caret
blink timer -- both call `redrawPreservingScroll` instead of
`redraw`, or the editor would snap back to the cursor on every single
repaint and manual scrolling would be impossible.

The document also supports full multi-cursor editing (VSCode's
Alt+Click to add a caret, Escape to collapse back to one): `model.go`
keeps a primary `Cursor`/`Anchor` plus `ExtraCursors []cursor`, and
every buffer-mutating command (`insert`, `backspace`, `delete`,
format/case toggling) fans out across all of them through
`forEachCursorDescending`, which processes cursors from highest
position to lowest so an edit never invalidates a not-yet-processed
cursor, then rebases every *already*-processed (higher) cursor by
each subsequent edit's length delta — miss that second half and
cursors above an edit silently drift by the wrong amount whenever two
cursors' selections differ in size (covered by
`TestMultiCursorReplaceDifferentLengthSelections`). Line/word commands
in `linewise.go` (move/duplicate line) aren't multi-cursor aware —
rather than risk silently corrupting other cursors' positions, they
collapse to just the primary first, a visible effect instead of a
latent bug. `model_test.go` covers the cursor model natively (no
browser needed) via a `//go:build !(js && wasm)` split: `model.go`/
`linewise.go` carry no build tag so `go test` can exercise them
directly, and `native_stub.go` supplies the `func main` other
platforms need since the real one (in `main.xg`) is wasm-only.

Verified against a real headless Chromium, via a committed test
(`canvas_editor_test.go`, driven by chromedp) —
not just ad hoc manual checking: typing, Backspace, Enter/line
breaks, click-to-position, Shift+Arrow and real mouse-drag selection,
Bold/Italic actually flipping the model's per-character format (not
just the button registering a click), move/duplicate-line actually
reordering the buffer's logical lines (not just the visual rows),
word-boundary selection landing on exact character offsets,
upper/lowercasing an actual selection, wheel-scrolling both
auto-following the cursor while typing past the viewport and clamping
correctly at both ends, and multi-cursor editing end to end
(Alt+Click adding a second caret, a single keystroke inserting at
both, Escape collapsing back to one):

```
go generate ./...
go test ./examples/canvas-editor-app/...
```

Or run it directly in a browser:

```
GOOS=js GOARCH=wasm go build -o examples/canvas-editor-app/main.wasm ./examples/canvas-editor-app/
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" examples/canvas-editor-app/
cd examples/canvas-editor-app && python3 -m http.server 8080
# open http://localhost:8080/
```

## `examples/collab-editor-app`

A live, multi-user document editor
demonstrating `components.Collab` paired with real real-time sync:
two or more browser tabs open on the same URL genuinely see each
other's edits, over a real WebSocket, with each tab's permissions
(edit/view/delete/share/comment) determined by its own role. It's a
separate Go module (like `examples/canvas-app`), `replace`-ing
`github.com/elaous/gojiberry` with the local checkout so it can
depend on [`github.com/coder/websocket`](https://github.com/coder/websocket)
(v1.8.15, the same module the root `go.mod` and `collab/hub` use)
without pulling that into the root module. `cmd/server` is a plain
`net/http` server: it serves `static/` and handles `/ws` — a small
in-memory hub that relays every edit to every *other* connected
client and remembers the document's current content so a client
joining later starts in sync instead of from a blank page.
`client/main.xg` opens `/ws` via `domrt/browser.Connect`, reads its
role from the page's own URL (`?role=owner`/`editor`/`viewer`), and
renders the shared document inside `components.Collab`. Every edit
sends the document's entire current text over the socket rather than
a diff or an operational transform — last edit wins on a genuine
simultaneous edit, a deliberate simplification well short of a real
product's OT/CRDT merging. Collab only gates the surrounding
affordances (Delete/Share only render for `CollabOwner`, both need
`CanEdit` for the document itself to accept input) — the client makes
a non-editor's `Textarea` genuinely `Disabled` itself, since Collab's
own read-only styling is cosmetic and can't reach into
caller-supplied `Content` to disable it (see `Collab`'s doc comment).
Verified against two (and three) simultaneous real headless-Chromium
browser contexts: role-based UI gating (owner sees Delete/Share,
viewer doesn't, viewer's textarea is genuinely `disabled` not just
visually muted), a live edit from one tab appearing in another purely
from the WebSocket broadcast, a late-joining third client receiving
the document's current state immediately instead of a blank page, an
edit from that third (editor) client propagating to both others, and
Delete clearing the document live everywhere:

```
cd examples/collab-editor-app
(cd ../.. && go tool xgc examples/collab-editor-app)
GOOS=js GOARCH=wasm go build -o static/main.wasm ./client/
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" static/
cp ../../components/base.css ../../components/button.css ../../components/textarea.css ../../components/collab.css static/
go run ./cmd/server
# open http://localhost:8096/?role=owner in one tab, ?role=editor or ?role=viewer in another
```

## `examples/block-editor`

The mobile-first, offline-first pitch end
to end: two replicas (a phone and a desktop) edit the same
block-based invoice fully offline, sync only their delta Ops through
`crdt.Doc`, and converge to identical state regardless of order —
then render it two ways from the same blocks: `Editor` (thumb-sized
editable inputs) and `Output` (the clean final document), proving
data capture and rendered output are decoupled components:

```
go generate ./...
go run ./examples/block-editor
go test ./examples/block-editor/...
```

Pair it with the sync relay to see the same Ops cross a real HTTP
boundary instead of an in-process `Drain`/`Apply` call:

```
GOJIBERRY_SYNC_ADDR=:8080 GOJIBERRY_SYNC_REGION=br-datacenter-1 go run ./cmd/syncserver
# add GOJIBERRY_SYNC_STRATEGY=char-crdt too if the client uses MergeCharCRDT
```

## `examples/domrt-bench`

Rendering benchmarks for
`domrt`'s `patch`/`patchChildren`: a wasm harness exposes
`window.runBench(scenario, n)`, running n update cycles of one of
four scenarios against a real mounted `domrt.Root` (a 100-item keyed
`<ul>`) and timing them with Go's own `time.Now`/`time.Since` inside
the wasm program itself, so browser-launch/subprocess overhead never
pollutes the measurement. `attrs-only` (same keys/order, only text
changes) and `keyed-reorder` (same keys, shuffled order every cycle)
both stay cheap -- neither creates or destroys a single DOM node, the
cheapest paths `patch`/`patchChildren` have. `append` (one new keyed
child added per cycle, so the list itself grows from 100 to 600 over
the run) and `full-replace` (a completely different 100-key set every
cycle, so nothing ever matches) both cost several times more, and
land close to each other in this run's own numbers -- `append`'s
cost is `patchChildren`'s cheap per-item positional-match path
applied to a steadily growing list (so its total cost across the run
is quadratic in iteration count), while `full-replace` pays a more
expensive per-item create/destroy cost against a constant, smaller
list every time; the two land in the same rough neighborhood by
coincidence of this benchmark's own parameters, not because the two
code paths cost the same per item.

```
cd examples/domrt-bench
make bench   # builds the wasm harness, then runs all four benchmarks
# or directly: go test -bench=. -benchtime=1x .
```

## Other demos

- `examples/canvas-view-demo`: a canvas view made with `canvas/xango`'s `NewView`, with a text copy beside it for
  screen readers; `go test` runs its browser test.
- `examples/terminal-demo`: a text-mode document manager and editor over `saver.Session`; see its
  [README](../examples/terminal-demo/README.md) (`go run ./examples/terminal-demo`).
- `examples/passkey-demo`: create an account with a passkey, sign in with it, add and remove passkeys; see its
  [README](../examples/passkey-demo/README.md) (`go run ./examples/passkey-demo/cmd/server`).
- `examples/people-keys-demo`: a host page for passkey, recovery and owner keys, sharing keys and the key directory
  (`auth/passkey/client`, `docstore/directoryclient`), served by `cmd/server`; `go test` runs its browser test.
- `examples/piper-runtime`: a JavaScript reference runtime that speaks the reader voices with Piper; see its
  [README](../examples/piper-runtime/README.md).
