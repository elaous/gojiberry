# Packages

The main packages of `github.com/elaous/gojiberry`, in more depth than the [README](../README.md). The exact API of
each package is in its doc comments (`go doc github.com/elaous/gojiberry/<package>`); plain-text dumps of some are
listed in [docs/README.md](README.md). The ready-made UI components are in
[component-library.md](component-library.md), and runnable demos in [examples.md](examples.md).

Several packages below are small HTTP servers with a binary under `cmd/`. Who may call each of them (CORS
included) is set by its `guard.Guard` (any origin by default): see [server-access.md](server-access.md). Each
section below names a server's own environment variables; how configuration and secrets work in general is in
[configuration.md](configuration.md).

The `.xg` files in this repository (the components, the examples) are written in Xangô, a JSX-style renderer for
Go. Xangô has its own repository, [github.com/elaous/xango](https://github.com/elaous/xango), which holds the
`xango` runtime, the `xgc` compiler, the `domrt` browser runtime, `xango/gio`, the VS Code extension and the
language documentation; it was extracted from this repository. Where these docs name `xango` or `domrt/...`
packages, they are `github.com/elaous/xango` and `github.com/elaous/xango/domrt/...`.

## `buffer`

`GapBuffer[T]`, the text-editing data structure
classic Emacs (among others) uses: O(1) amortized `InsertAt`/
`DeleteAt` at a moving edit point, paying an O(distance) memmove only
when that point jumps somewhere new (a click, Ctrl+Home) rather than
on every single keystroke the way a plain slice's
`append(a[:i], append(new, a[i:]...)...)` does regardless of where
`i` is. Generic specifically so a real document can pair each
character with its own formatting in one buffer instead of two
parallel slices that could drift out of sync (see
`examples/canvas-editor-app/model.go`'s `char` type, which does
exactly this). Verified against a plain-slice reference
implementation through 5,000 random insert/delete/read operations
(`TestAgainstNaiveReference`) and benchmarked against that same naive
approach for the realistic case -- typing 1,000 characters in the
middle of an already-100,000-character document -- at roughly 200x
faster (`go test ./buffer/... -bench=.`).

## `crdt`

The offline-first sync engine: a last-writer-wins
register per document block, keyed by ID. Each replica (a phone, a
laptop, a sync server) mutates its own copy freely while offline via
`Doc.Put`/`Doc.Delete`; `Doc.Drain()` returns only the Ops written
since the last sync (the delta a metered connection actually sends),
and `Doc.Apply(ops...)` merges received Ops in, converging to the
same state on every replica regardless of delivery order or
duplication. `Doc.Snapshot()` returns the full current state instead,
for onboarding a brand-new replica with nothing to diff against yet.

## `syncserver`

The decoupled backend half: a thin HTTP relay
(`POST /ops` to push a delta, `GET /ops` for a full snapshot) that is
itself just another CRDT replica, so it never needs bespoke
conflict-resolution logic clients must trust. Alongside the real
document Ops, `POST /presence` lets a replica broadcast its own
ephemeral cursor position/display identity (`Presence` — replica,
name, color, plus a client-defined block ID/offset this package
never interprets), and `GET /presence?replica=X` returns every
*other* live replica's own last-broadcast one, excluding the
caller's own; entries older than `presenceTTL` (10s, several sync
ticks' worth of grace) are pruned lazily on read rather than by a
background sweep. Unlike an Op, a Presence is never merged into
`doc` or persisted — a peer's cursor a few seconds ago is noise, not
state worth keeping. Every deployment detail
— listen address, region label, merge strategy — comes from
`GOJIBERRY_SYNC_ADDR` / `GOJIBERRY_SYNC_REGION` /
`GOJIBERRY_SYNC_STRATEGY` (`"lww"`, the default, or `"char-crdt"` —
see `syncserver.ConfigFromEnv`), so the same binary (`cmd/syncserver`)
can be pointed at any operator's own infrastructure, running either
merge strategy, without a rebuild. `Config.Strategy` must match
whatever strategy every client uses: a `MergeCharCRDT` client relayed
through a `MergeLWW` server doesn't just lose the fine-grained merge,
it silently empties the block's `Content` outright
(`TestMergeCharCRDTServerConvergesConcurrentEdits` is the regression
test for exactly that). Every response also carries permissive CORS
headers, with OPTIONS preflight requests short-circuited before
reaching the routes at all — a client's own static assets are almost
never served from this relay's own origin, so without this a
browser's `fetch()` would refuse every request before `handleOps`
ever saw it.

## `fontserver`

A small standalone "font CDN," the same
environment-configured, CORS-open, single-binary shape as
`syncserver` (`cmd/fontserver`). It serves two font sources behind
one HTTP API: a local directory of `.ttf`/`.otf` files (`Repo.Scan`
walks `GOJIBERRY_FONTSERVER_DIR`, reads each file's sfnt `name`
table for its family/subfamily, and derives a CSS-style numeric
weight and italic flag from the subfamily string, e.g. `"Bold
Italic"` → `700, true` — `GET /local/fonts` for the resulting
manifest, `GET /local/files/{path}` for the bytes, `POST
/local/rescan` to pick up files added after startup without a
restart), and a cached, proxied view of the Google Fonts Developer
API (`GET /google/fonts`) — proxied so the API key
(`GOJIBERRY_FONTSERVER_GOOGLE_KEY`) never reaches the browser, and
cached (`GOJIBERRY_FONTSERVER_GOOGLE_CACHE_TTL`, default 24h) so a
picker re-querying it doesn't hit Google on every keystroke. With no
key configured, or on a fetch failure, `/google/fonts` still returns
`200` with an empty family list rather than an error — the same
graceful-degradation posture the editor's own Lora `<link>` already
takes when a web font fails to load, so a font picker built against
this endpoint works identically whether or not a deployment has
opted into the online catalog. `Repo.Open` only ever serves a path
its last `Scan` actually produced, rather than trusting a
traversal-cleaned path alone, so a request like
`/local/files/../../etc/passwd` is rejected outright rather than
merely normalized. `GET /local/symbols?family={name}` (`cmap.go`)
answers a different question than `/local/fonts`: not "what families
exist" but "what characters does this specific one actually have a
glyph for" -- it reads that family's own representative variant
(`Repo.VariantPath`, the lightest non-italic-preferred one) and
parses its `cmap` table (`sfntCmapRanges`, alongside `sfntNames`'
`name`-table parser, both sharing `findSfntTable`'s table-directory
walk), returning a sorted, merged list of inclusive rune ranges
rather than a flat list of individual codepoints -- the `cmap`
table itself is already range-encoded (format 4/12's own segments),
so this is both the natural parse output and a compact wire format,
even for a CJK font with tens of thousands of glyphs. Understands
subtable formats 4 (segment mapping, BMP-only, what most Windows/
Unicode subtables use -- including walking an *indirect* segment's
own `glyphIdArray` to correctly split out individual "holes" rather
than assuming a whole declared segment is populated), 12 (segmented
coverage, full Unicode range), and 0 (a legacy 256-glyph Mac table);
`cmapPreferredSubtable` scores every subtable by platform/encoding
(full-Unicode Windows/Unicode subtables first, then BMP-only, then
Symbol-encoded dingbat fonts like Wingdings/Webdings -- whose own
codepoints already sit in the `cmap` at their real Private Use Area
positions, no extra offsetting needed -- then the legacy Mac table
last) and picks the best-scoring one that's *also* in a format we
can actually decode, rather than failing outright on an
undecodable-but-otherwise-preferred subtable. This is what powers
OnDesign's special-character picker browsing a font's own real
symbol repertoire (as opposed to the fixed curated table it ships
with) -- see that repo's own README for the client-side half.
`/local/symbols` only ever reads a file `Repo.Scan` already found on
disk -- Google Fonts (or any other *remote* font registry) has no
file to read locally, so symbol-browsing a family from one of those
isn't supported yet: that would need fontserver to itself fetch and
decompress the actual font binary (WOFF2, not the raw sfnt this
parser reads) just to reach its `cmap`, real additional work tracked
as known future scope rather than built here. Similarly, "Google
Fonts" is really just the one remote web-font registry this server
happens to speak today, not the only one that could exist --
`fetchGoogleFontsAPI`'s own `func(apiKey string) ([]googleFont,
error)` shape is already a plugin point in spirit; making that
literal (a small registry interface a deployment could register
additional remote catalogs against, the same way `docstore`'s
`RegisterAdapter` lets a deployment add a storage backend without
touching this package) is also future work, not done here.

## `fonts`

Finding fonts: a `Repository` lists the families
one source offers (`WebSafe`, `Static`, `Local` -- a directory of
.ttf/.otf files, `Server` -- a gojiberry `fontserver` (its local
fonts or Google Fonts catalog), `BrowserLocal` -- the fonts installed
on the user's machine via the Local Font Access API), `Multi` merges
them, `Cached` remembers the answer, and `Search`/`CSSFamily`/
`FontFaceCSS` help a UI use the result. Used by the new `components`
`FontSelector` (searchable, previews each font in itself, filters by
source, remembers recents) and `StyleEditor` (edits a `canvas.Format`:
font, size, weight, bold/italic/underline/strike/super/subscript,
colors, with a live preview). Demo: `examples/wasm-style-editor-demo`.

`fonts.Library`: fonts added from the `FontSelector` are downloaded into
a store (any docstore backend) the first time the document uses them, then
loaded from there. See [docs/saving.md](saving.md#lazy-fonts).

## `docfile`, `saver`, `transfer`

Saving canvas documents. `docfile.Document`
mirrors the editor's content (text runs, paragraph formats, columns, breaks,
named styles, fonts) and writes as JSON, protobuf text or protobuf binary
(`docfile.Schema()` prints the `.proto`). `saver.Saver` pairs a format with
named targets, each a `docstore.Adapter`: Postgres, **SQLite** (new,
pure Go), S3/MinIO, local files, memory, `docstore.NewHTTPAdapter` (a
docstore server in front of any of those, for a WASM client) or
`docstore.NewBrowserAdapter` (localStorage). `components.Saver` is the form
and `saver.Session` its state. `transfer.Registry` is the seam for
importers and exporters (Markdown and plain text built in), with
`components.Transfer` for the buttons. See [docs/saving.md](saving.md).

## `docstore`

A storage-agnostic document persistence server. The
backends that need a cloud or database client (Postgres, MongoDB, S3 and
MinIO, the Go CDK blob) live in the nested module
`docstore/backends` (`.../backends/postgres`, `mongo`, `s3`, `blob`, and
`.../backends/all` to register them all), so the main module, and every
browser build, link none of those SDKs; `docstore/backends/cmd/docstore`
is the server with all of them (the Docker image builds that one), while
`cmd/docstore` has memory, files and SQLite. The
`Adapter` interface (`Save`/`Load`/`List`/`Delete`, keyed by document
ID) is implemented six ways: `MemoryAdapter` (in-process, the
zero-dependency default), `LocalFSAdapter` (one file per document,
base64url-encoded ID as the filename), `postgres.Adapter` (one
`documents` table, created on first connect if missing),
`mongo.Adapter` (one `documents` collection, `_id` set directly to
the document ID), `s3.Adapter` (one object per document, built
against a narrow `s3API` interface so its key-prefixing and
pagination logic has native tests against an in-memory fake with no
live bucket required), and `blob.Adapter` (task #174's own concrete
deliverable: one blob per document, built directly on
[go-cloud](https://gocloud.dev)'s `*blob.Bucket` -- a *portable
client library*, not an infra-provisioning tool, opened by URL
scheme (`"file:///..."`, `"s3://..."`, `"gs://..."`, `"mem://"` for
tests, whichever driver package a given binary blank-imports) rather
than one hand-written adapter per cloud, the way `s3.Adapter` itself
is; registered as `"blob"`, alongside `"s3"`/`"minio"`, not in place
of them, so an existing deployment configured for either keeps
working unchanged). Each backend is a self-contained plugin, not
a case in some central switch: it defines its own JSON-tagged config
type (`postgres.Config{DSN}`, `mongo.Config{URI, DB}`,
`s3.Config{Bucket, Prefix, Endpoint, ForcePathStyle}`,
`LocalFSConfig{Dir}`, `blob.Config{URL, Prefix}`) and registers itself
under a name via `RegisterAdapter` (the same self-registration
convention `database/sql.Register`/`image.RegisterFormat` use) from
its own `init()`. `s3.Adapter` is registered under two names, `"s3"`
and `"minio"` -- the identical adapter and config either way,
`"minio"` only differing in which way `ForcePathStyle` defaults (on,
since MinIO doesn't support AWS's own virtual-hosted-style addressing
by default) so a deployer pointing at a self-hosted MinIO instance
doesn't need to know that AWS-vs-MinIO distinction exists at all to
configure it correctly. `Config` (the server's own config) and
`BuildAdapter` never reference any backend-specific field at all --
just `Backend` (the registered name) and `BackendConfig`
(`json.RawMessage`, that backend's own config blob, opaque to
everyone but the backend itself) -- so adding a new backend is
purely additive: a new file registering a new name, zero changes to
`docstore.go`, `server.go`, or any existing backend. `Server` exposes
whichever `Adapter` `BuildAdapter` constructs over plain HTTP
(`PUT`/`GET`/`DELETE /docs/{id}`, `GET /docs` for a metadata listing,
`GET /health`, `GET /quota` for how much storage is left -- an
optional `QuotaReporter` interface (`Usage(ctx) (Quota, error)`)
an `Adapter` implements if and only if it has a real, checkable
answer, `handleQuota` reporting `{"available":false}` rather than a
wrong or made-up number for one that doesn't; today only
`LocalFSAdapter` does, via the underlying disk's own free space
(`syscall.Statfs`, Linux-only -- `diskusage_linux.go`/
`diskusage_other.go`), with `Postgres`/`MongoDB`/`S3`/`Memory`/`Blob`
left unimplemented since none has a generic, queryable notion of
"quota" this package could answer for them -- go-cloud's own
`*blob.Bucket` has no such concept either, being a portable client
library over whichever backend it's opened against, not a
provisioning/billing API), with the same environment-
configured, CORS-open,
single-binary shape as `syncserver`/`fontserver` --
`GOJIBERRY_DOCSTORE_BACKEND` names the backend,
`GOJIBERRY_DOCSTORE_BACKEND_CONFIG` carries its JSON config directly
(e.g. `GOJIBERRY_DOCSTORE_BACKEND=postgres
GOJIBERRY_DOCSTORE_BACKEND_CONFIG='{"dsn":"postgres://..."}'`), so
`cmd/docstore` is one binary that switches its real storage
technology without a rebuild. This is the piece a browser client talks to for any backend
it cannot itself speak (a browser has no Postgres/MongoDB/S3 wire
protocol, and no filesystem beyond its own sandboxed storage) — a
client's own choice of storage adapter only ever needs to know
whether it's talking to `LocalStorage`, `IndexedDB`, or this one HTTP
API, never which concrete backend the server operator picked behind
it. Postgres is tested with `sqlmock` and MongoDB's tests run against a
live server when `TEST_MONGO_URI` is set (they skip loudly without it;
CI has a MongoDB service container and fails on a skip, and
[testing-workflow.md](testing-workflow.md) has a no-Docker recipe); every other adapter,
and the HTTP server itself, is exercised with real, no-live-service-
required native tests. Optionally mounts `auth`'s own `/auth/*`
Sign-in-with-OIDC routes alongside `/docs/*` — see `auth` below;
off by default. Also optionally enforces a per-document ACL
(`acl.go`) once one's been set via `PUT /docs/{id}/acl` — an
`Owner` email plus a `Grants` map (email → `editor`/`viewer`),
stored as an ordinary document of its own under a reserved `acl:`
key through the exact same `Adapter` every real document already
goes through, so no backend needs its own code to support it.
`GET /docs/{id}/acl` (Owner-only) and `PUT` (bootstraps ownership on
first use — whatever `Owner` the request body claims is always
overwritten with the caller's own identity, never trusted from the
client) sit alongside the enforcement itself: every `GET`/`PUT`/
`DELETE /docs/{id}` checks that document's own ACL, if any, against
the caller's bearer token. A document nobody has ever shared this
way is completely unaffected — enforcement, and `/docs/{id}/acl`
itself, are no-ops without an `auth.Manager` configured at all,
since without one no request can ever resolve to a real identity to
check an ACL against in the first place.

## `auth`

A minimal OpenID Connect login flow ("Sign in with
Google/Microsoft/any OIDC-compliant provider") for servers in this
repo that need to know who a request is from. One generic
`Manager`/`Config`/`Provider` implementation driven entirely by an
issuer URL plus a client ID/secret — Google, Microsoft/Azure AD,
Okta, Auth0, or any other OIDC-compliant provider all work through
the same code, no per-provider branching. `User` carries only `ID`
(`"{provider}:{sub}"`, so two providers' subject claims can never
collide), `Email` (set only when the ID token says
`email_verified: true`, or the provider sets `AssumeEmailVerified`;
`VerifiedEmail` says so), and `Name` — no picture/locale/etc. Sessions are
bearer tokens (`Authorization: Bearer <token>`), not cookies: this
repo's HTTP servers already answer CORS with a wildcard
`Access-Control-Allow-Origin`, which a credentialed cookie-based
session can't safely ride along with, and a bearer token sidesteps
that entirely while matching how a browser client already keeps
everything else (documents, local config) in its own storage rather
than a server-set cookie. `Manager.Routes()` mounts `GET
/auth/providers` (list configured providers), `GET
/auth/{provider}/login` (redirect to that provider's own consent
screen, with a server-generated, single-use, 10-minute CSRF `state`
value), `GET /auth/{provider}/callback` (exchanges the code, verifies
the ID token via `go-oidc`, mints a 30-day-default session, and
redirects back to the caller-supplied `ReturnTo` with the session
token in the URL fragment — `#auth_token=...`, never a query
parameter, so it never lands in server access logs), `GET /auth/me`
(resolve the current bearer token to a `User`, or 401), and `POST
/auth/logout`. `docstore` is the first consumer — set
`GOJIBERRY_DOCSTORE_AUTH_PROVIDERS` (a JSON array of providers) and
`GOJIBERRY_DOCSTORE_AUTH_BASE_URL` and its `/auth/*` routes mount
automatically alongside `/docs/*`; leave `AUTH_PROVIDERS` unset (the
default) and docstore behaves exactly as it did before this package
existed. Identity only — resolving a bearer token to a `User` is as
far as this package goes; document ownership/sharing/permissions on
top of that identity is a separate layer, `docstore`'s own `acl.go`
(OnDesign's task #140 — see that repo's `docs/CHANGELOG.md` for the
full writeup).

## `translate/server`

A small translation proxy, the same
environment-configured, CORS-open, single-binary shape as
`syncserver`/`fontserver`/`docstore` (`cmd/translateserver`). One
route, `POST /translate` (`{"text","targetLang","sourceLang"}` →
`{"translatedText","detectedSourceLanguage"}`), forwards to DeepL's HTTP API
(a small client in `translate/server/deepl.go`, no SDK) — the
API key (`GOJIBERRY_TRANSLATESERVER_DEEPL_KEY`) lives only in this
server-to-DeepL request, never reaching the browser, the same reason
`fontserver` proxies the Google Fonts API instead of handing its own
key out. With no key configured, `/translate` reports `503` rather
than refusing to start at all — the same graceful-degradation
posture `fontserver`'s own `handleGoogleFonts` takes with no Google
key. The real DeepL client is reached through a narrow `translator`
interface (`TranslateText`), so tests inject a fake instead of
hitting the network, the same "swappable network call" shape
`fontserver`'s own `fetchGoogleFonts` field already established.
DeepL only for now; a second provider would slot in behind that same
interface without touching the HTTP layer at all.

## `voice/server`

A small standalone speech proxy, the same
environment-configured, CORS-open, single-binary shape as
`syncserver`/`fontserver`/`translate/server` (`cmd/voiceserver`), but
for a different reason than `translate/server`'s DeepL key: Piper
(text-to-speech) and a whisper.cpp-compatible CLI (speech-to-text)
are both genuinely local, offline tools with no API key or network
call involved at all — this package exists purely because neither
one speaks HTTP on its own, execing each as a subprocess per request
instead (`POST /speak` pipes text into Piper's own stdin and reads
the WAV it writes to a temp `--output_file`; `POST /transcribe`
writes an uploaded WAV to a temp file and reads back whatever a
whisper.cpp-compatible `-otxt` run writes). `Server.speak`/
`Server.transcribe` are swappable func fields, the same shape
`translate/server`'s own `translator` interface and `fontserver`'s
own `fetchGoogleFonts` field already established, so tests cover the
full HTTP surface without needing real Piper/whisper installs.
Either `GOJIBERRY_VOICESERVER_PIPER_BINARY`/`_WHISPER_BINARY` left
unset reports `503` on its own route rather than refusing to start
at all, the same graceful-degradation posture every server here
takes with something unconfigured.

## `braille/server`

The same environment-configured, CORS-open,
single-binary shape as `voice/server` (`cmd/brailleserver`), and for
the same underlying reason: [liblouis](https://liblouis.io), the
standard open-source engine for real contracted (Grade 2) or
uncontracted (Grade 1) braille transcription, is a C library that
speaks no HTTP of its own, so this package execs its `lou_translate`
CLI as a subprocess per request (`POST /translate` pipes text into
`lou_translate`'s own stdin and reads the ASCII-braille text it
writes to stdout — liblouis's own default output encoding, and
already BRF's own on-the-wire representation, so no further
re-encoding is needed downstream). `Server.translate` is a
swappable func field, the same shape `voice/server`'s own
`speak`/`transcribe` fields establish, so tests cover the full HTTP
surface without needing a real liblouis install.
`GOJIBERRY_BRAILLESERVER_LOU_TRANSLATE_BINARY` left unset reports
`503` on `/translate` rather than refusing to start at all;
`GOJIBERRY_BRAILLESERVER_TABLE` picks the default liblouis
translation table (`en-us-g2.ctb`, contracted Grade 2 US English,
out of the box), overridable per request via the JSON body's own
`table` field.

## `devreload` and `devwatch`

The two halves of xango's dev-mode
hot-reload loop, generalized out of `examples/canvas-app`'s own
hand-rolled version so any xango server can opt in with a few lines
instead of re-deriving it. `devreload` is the browser-side half:
`Reloader.Wrap(html)` injects a small script that polls
`Reloader.Handler()`'s endpoint and reloads the tab once the served
version differs from the one the page was rendered with; a nil
`*Reloader` makes both calls no-ops, so production code needs no
separate devMode branch. `devwatch` is the process-supervision half:
`devwatch.Run(Config{...})` watches a source tree, and on a relevant
change (debounced, with `.xg.go`/VCS metadata always skipped via
`DefaultIgnore`) reruns the project's own `Rebuild` and restarts a
managed server subprocess — not real hot module replacement (a
compiled binary is one opaque unit), just a fast watch/rebuild/
restart/reload cycle, the same tradeoff `examples/canvas-app`'s own
version already made. `cmd/xgdev` is a generic CLI front end for
projects with no Go code of their own to wire `devwatch.Run` into:
`go run github.com/elaous/gojiberry/cmd/xgdev -build "..." -- ./myserver`.
`examples/canvas-app`'s `cmd/devwatch`/`cmd/devserver` now use both
packages directly, verified via a real watch/rebuild/restart cycle
against the running app (a file change triggers a real rebuild, a
real process restart, and the served `/__dev/version` genuinely
changes) as well as a real headless-Chromium/Postgres run.

## `canvas`

Components drawn on an HTML `<canvas>` rather
than built from DOM. Every component has a view mode (read-only, the
default) and an edit mode (`SetMode`); layout, hit-testing, editing
state and drawing are plain Go behind a small `Painter` interface so
they're unit-tested natively, and only the browser glue
(`Stage.Bind`, `LoadImage`) is js/wasm. A `Stage` draws several
components on one canvas and routes mouse/keyboard events to them.
- `TableView` — Obsidian-style table: click-to-edit cells, Tab/Enter/
  arrow navigation, `+` bars to add a column/row, grips above columns
  and left of rows (and a 2x2 icon for the table) that select and open
  a context menu (insert, move, sort, duplicate, delete, clear).
- `Menu` — a canvas context menu (no view/edit modes).
- `TextFlow` — flows text into a page of a given width/height using
  font family/size/weight/style and line height, in one or more
  columns (a width per column plus a gap); in edit mode, drag the grip
  above a gap to resize the neighbouring columns. Can flow around
  `Obstacle`s.
- `Image` — a bitmap with a crop (clip), opacity (alpha) and a
  text-wrap-around mode; in edit mode a toolbar picks Move (left/right
  drag, snapping to 5), Clip, Alpha or Wrap, and the `TextFlow` it is
  attached to re-wraps live.
- `FloatingText` — a text box anchored at x, y with a width and height
  that text wraps around like an `Image`, but whose own text is
  editable (caret, selection, typing, per-character bold/italic/size).
- `ScrollView` — a scroll container (no edit mode): a width x height
  viewport onto larger canvas objects, clipped like CSS `overflow`,
  scrolled by wheel or scrollbar, with the vertical and horizontal
  scroll lockable. Components inside it work unchanged.
- `PageSet` — pages as sheets (margins, border, shadow, like Google
  Docs) with per-page headers, footers and page numbers; each page's
  header/footer/number config is "same as the previous page" or new.
- `TextFlow` also flows continuously across a `PageSet`: its content is
  a stream of `Chars` (text + `Format`), `ColumnConfig` (column widths
  and gap, kept until the next one) and `Break` (user page or column
  break); the layout adds natural page breaks when text overflows.

Also: `TextFlow.Transform` turns a `Source` string into the content
stream (`canvas.Markdown` is the first: headings, bold/italic, strike,
underline, highlight, `^super^`/`~sub~`, code, links, lists, tables,
rules, images and `\pagebreak`/`\columnbreak`/`\columns N`
directives); inline objects (tables, rules, inline `Image`s) sit in
the text and are fitted to the column and page; floating `Image`s and
`FloatingText` take a page `Anchor`; headers and footers are editable
by double-click (per page: same as previous, or new) and page numbers
are selectable, with a settings menu.

Editing: `FloatingText` has color and highlight palettes, code-editor
auto-closing of quotes/brackets, word auto-completion, and key
bindings (`Keymap`, e.g. Ctrl+B, Ctrl+Alt+C / Ctrl+Alt+V to copy and
paste a format). Text in a `TextFlow` can be selected (drag or double
click) and copied; copying a format takes the minimum common
formatting of the selection, shared across components through the
`Stage`'s `FormatClipboard`. A `TableView` can float like an image
(page `Anchor`, `Wrap`, drag its icon to move it).

`.xg` components can be generic and take function props with markup:
`<components.List[Person] items={people} item={func(p Person) xango.Node { return <b>{p.Name}</b> }} />`
(see `examples/generic-list-demo`).

`canvas/xango` (import path `github.com/elaous/gojiberry/canvas/xango`) draws an xango tree on a canvas (`<canvas.Canvas>`,
`<canvas.TextFlow pages={func(page xango.Node, n int) xango.Node {...}}>`,
`<canvas.Header>`, `<canvas.Footer>`, `<canvas.PageNumber>`), updating the
live components in place on each render: see [xango-canvas.md](xango-canvas.md) and
`examples/canvas-xango-demo`. What is still to do is in [canvas-todo.md](canvas-todo.md).

Editing capabilities are *features* registered with the Stage
(`canvas.Registry`, `canvas.Feature`): multi-cursor (Ctrl/Cmd+click,
Ctrl/Cmd+D, Ctrl/Cmd+Shift+L, Alt+Shift+I), line operations (Alt+Up/Down
move, Alt+Shift+Up/Down copy, Ctrl/Cmd+Shift+K delete) and Markdown copy
and paste (Ctrl/Cmd+Shift+C / V), page and column breaks (Ctrl/Cmd+Enter,
with Shift). The `TextFlow` is editable in edit mode, and
the [OpenDocs](https://github.com/elaous/opendocs) editor registers everything -- the xango canvas
tree, the features, the style editor and font selector -- in one editor. Each registers commands and default key
chords; leave one out of `Stage.Features` (or `<canvas.Canvas features=...>`)
to switch it off, or add your own. The status of everything built and what
is left is in [canvas-todo.md](canvas-todo.md).

Demos, each with a chromedp e2e test run by `go test` (skipped when
no Chromium is found): `examples/canvas-table-demo`,
`examples/canvas-flow-demo`, `examples/canvas-image-demo`,
`examples/canvas-scroll-demo`, `examples/canvas-document-demo`,
`examples/canvas-xango-demo` (run one with
`make -C examples/<name> run`). The full editor, with every feature on, is
[OpenDocs](https://github.com/elaous/opendocs).
