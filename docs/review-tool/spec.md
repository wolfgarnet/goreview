# Review tool — Living Spec

## Goal
A standalone desktop tool for reviewing code changes, AI-generated ones in
particular, with more context than GitHub's review view gives. Each changed
file is shown whole, with unchanged code folded around the changes and
opened on demand. Every change can be checked off as reviewed, and those
checks survive restarts and new commits: when the author pushes a fix, only
the changes that actually changed need reviewing again. Notes on changes
export as Markdown, to hand back to the author (human or AI). It works on any
git repository, not only pixelmaster.

## Non-goals
- Side-by-side layout. Unified, whole-file view only, for now.
- Syntax colours for languages other than Go.
- Posting review comments to GitHub. Export goes to Markdown; the reviewer
  pastes it where it belongs.
- Editing code. The tool is read-only.

## Assumptions & constraints
- Built on ebiten and the `wolfgarnet/ebitenui` fork (`pixelmaster` branch),
  pinned in `go.mod` by the same `replace` pixelmaster uses. No dependency on
  pixelmaster itself.
- Text is drawn straight with ebiten `text/v2` in a custom widget
  (`codeview.CodeView`); ebitenui's `TextArea` lays out the whole text and
  cannot colour tokens, so it is not used for code.
- Only visible rows are drawn, so file length costs nothing per frame.
- Git is the source of diffs, run as a subprocess (`git diff -U1000000`, so
  each file is one hunk holding the whole file).
- Measured on pixelmaster: 60 commits (247 files, 77k lines) load and colour
  in about 100 ms. Loading must stay well under a second for ranges like that.

## Affected areas
- `diff/` — running git, parsing unified diffs.
- `syntax/` — Go token colouring.
- `review/` — the review model: files, changes, checks.
- `codeview/` — the CodeView widget, row folding, theme.
- `cmd/codereview/` — the app: window, file list, wiring.
- New in later phases: a state store (phase 1), navigation index (phase 6),
  GitHub fetch (phase 8).

## Phases
- [x] **Phase 0 — Prototype**: whole-file diff, Go colours, folding,
  checkbox per change, navigation across files, file list with progress.
  State in memory only. (c43fc39)
- [ ] **Phase 1 — Remembered checks that survive new commits**: give each
  change a content identity and save checks per repository, so reopening the
  tool or reviewing a new revision unchecks only changes that differ.
- [ ] **Phase 2 — Reload**: `r` re-runs git diff in place, keeps checks, and
  flags changes that are new since the last load.
- [ ] **Phase 3 — Notes and export**: a note on any change; export every note
  as Markdown with file and line references.
- [ ] **Phase 4 — Select and copy**: drag to select text, copy to the system
  clipboard.
- [ ] **Phase 5 — Search in file**: `/` to search, step through matches. Key
  clash with `n`/`N` (change navigation) to be settled in the phase.
- [ ] **Phase 6 — Code navigation**: go to definition and find callers, into
  files the diff does not touch, shown read-only in the same view with a back
  stack. Go only, via `go/packages`.
- [ ] **Phase 7 — Commit by commit**: pick one commit of the range and review
  only its changes.
- [ ] **Phase 8 — GitHub pull requests**: `codereview pr <number>` fetches a
  pull request's diff through `gh`.

## Design notes

### Shape (phase 0)
- `diff.File` holds every line of a changed file in order, each `Context`,
  `Added` or `Removed`, with old and new line numbers.
- A `review.Change` is a maximal run of added and removed lines — the unit
  that is reviewed. A replaced line is one change, not two.
- Colours: the old and the new file are rebuilt from the diff lines and each
  tokenized as a whole, then every line takes the spans of its side. Whole-file
  tokenizing keeps raw strings and block comments right across lines.
- Folding is display only: `codeview.BuildRows` turns lines into rows, keeping
  `Context` (6) unchanged lines next to each change and folding longer runs of
  at least `Minimum` (4) lines into one fold row. Opened folds live on the
  `review.File`, so a file keeps them when the reviewer leaves and returns.
- Mouse and keys are polled in `CodeView.Update` against the widget's rect,
  not routed through ebitenui's widget events. Fine while nothing overlays the
  view; revisit if a popup (notes, search) needs to take input first.
- The file list is a stock ebitenui `List`; `UpdateEntry` refreshes one file's
  progress label without rebuilding the list.

### Change identity (phase 1, proposed)
- Identity = hash of the change's own lines (kind and text) plus a few
  unchanged lines either side, so the same edit in the same place keeps its
  identity when line numbers shift, and an identical edit elsewhere does not
  share it.
- Checks are stored per repository, not per range: a change reviewed once is
  reviewed in any range that contains it.

## Open questions
- Phase 1: does the identity include the file path? Including it means a
  rename re-opens every change in the file; leaving it out risks two files
  with the same edit sharing a check.
- Phase 1: where does state live — inside `.git/` (never committed, lost
  with the clone) or in the user's config directory keyed by repository path?
- Phase 1: pruning — stored hashes for changes no longer in any diff grow
  forever. Expire by age, or keep (they are tiny)?
- Phase 5: which keys for search, given `n`/`N` already step through changes.

## Revision history
- v1 (2026-12-06) — initial spec; phase 0 (prototype) landed as c43fc39.
