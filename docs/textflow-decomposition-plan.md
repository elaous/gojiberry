# TextFlow decomposition plan

`canvas.TextFlow` (`canvas/textflow.go`) is a god object. It holds about 100 fields and about 250 methods spread over about 40 files, so
every editor feature in `canvas/` connects to it. The knowledge graph shows it bridging about 30 communities (betweenness 0.055).

## Findings

- The struct mixes text, layout, vertical writing, columns, pages, footnotes, comments, remote cursors, completion, search, hover, drag,
  history and callbacks.
- The largest method files are `flowedit.go` (49 methods), `textflow_hit.go` (17), `flowauto.go` (14), `vertical.go` (13) and
  `flowselect.go` (13).
- `canvas/xango`, `collab`, `collab/xango` and `examples` depend on the concrete `*TextFlow`.
- Interfaces already exist for part of the surface: `Feature`, `EditTarget`, `CommentHost`, `ColumnsHost`, `FootnoteHost`, `StyleHost`,
  `PageEditor` and `BookmarkHost`.

## Consequences

- A feature change touches `TextFlow` or `flowedit.go`, so merge conflicts and review noise are likely.
- A feature cannot be tested without building a whole flow.
- Invariants between private fields are implicit, for example `edited` with `derived` and `derivedSrc`, `fnBands` with `fnLines`, and
  `vpage` with `vdrawing`.

## Plan

1. Baseline. `go test ./canvas/... ./collab/...` MUST pass before any change, and the bridge counts MUST be recorded with
   `graphify update .`.
2. Group fields. State MUST move into private sub-structs on `TextFlow`: `vertical`, `footnotes`, `completion`, `hover`, `search` and
   `history`. No method signature MAY change in this step.
3. Extract one feature per PR, in this order: footnotes, completion, comments and remote cursors, vertical writing. Each feature MUST own
   its state and MUST reach `TextFlow` only through its existing `*Host` interface.
4. Split `flowedit.go`. Selection, multi-cursor and pending-format state SHOULD move to an `editor` type that `TextFlow` delegates to.
5. Narrow external callers. `canvas/xango`, `collab` and `collab/xango` SHOULD depend on interfaces such as `EditTarget` instead of
   `*TextFlow`.
6. Add a guard. A test SHOULD fail when a `feature_*.go` file reads `TextFlow` fields directly.
7. After each PR, `graphify update .` MUST be run and the bridge count compared with the baseline.
8. A step that needs a public API break MUST be proposed separately and MUST NOT be folded into these PRs.

## Impact

- Each feature community depends on a small interface, so the fan-out of `TextFlow` shrinks.
- Features become testable on their own.
- The public API stays stable while `TextFlow` delegates.
- The cost is high because layout, hit-testing and the xango and collab adapters all touch the moved state. Small behaviour-neutral
  steps limit the risk.
