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
- `store/` — the check store (phase 1).
- New in later phases: navigation index (phase 7), GitHub fetch (phase 9).

## Phases
- [x] **Phase 0 — Prototype**: whole-file diff, Go colours, folding,
  checkbox per change, navigation across files, file list with progress.
  State in memory only. (c43fc39)
- [x] **Phase 1 — Remembered checks that survive new commits**: give each
  change a content identity and save checks per repository, so reopening the
  tool or reviewing a new revision unchecks only changes that differ.
- [ ] **Phase 2 — Context by code unit, and a config file**: keep the
  enclosing code unit visible around each change instead of a fixed six
  lines — the whole Go declaration, the enclosing JSON object or array
  (widened while small), an indentation block for other files — with size
  caps; every default overridable from an optional configuration file.
- [ ] **Phase 3 — Reload**: `r` re-runs git diff in place, keeps checks, and
  flags changes that are new since the last load.
- [ ] **Phase 4 — Notes and export**: a note on any change; export every note
  as Markdown with file and line references.
- [ ] **Phase 5 — Select and copy**: drag to select text, copy to the system
  clipboard.
- [ ] **Phase 6 — Search in file**: `/` to search, step through matches. Key
  clash with `n`/`N` (change navigation) to be settled in the phase.
- [ ] **Phase 7 — Code navigation**: go to definition and find callers, into
  files the diff does not touch, shown read-only in the same view with a back
  stack. Go only, via `go/packages`.
- [ ] **Phase 8 — Commit by commit**: pick one commit of the range and review
  only its changes.
- [ ] **Phase 9 — GitHub pull requests**: `codereview pr <number>` fetches a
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

### Change identity (phase 1)
- `review.Change.ID` = first 16 bytes of SHA-256, hex, over: the file path,
  then each line of the change with its kind (`+`/`-`), then up to 3
  (`identityContext`) unchanged lines either side. Line numbers are not
  hashed, so an edit keeps its identity when code above it grows or shrinks.
- The context stops at a neighbouring change: reworking one change does not
  reopen the change next to it.
- Consequence, accepted: a change whose surrounding lines change reopens,
  including when new code lands right next to it, or a change at the top of a
  file gets lines above it for the first time. Code next to an edit is part
  of what was reviewed.
- The path is hashed (decided v2): the same edit in two files is two reviews,
  and renaming a file reopens its changes.
- Two identical changes with identical context in one file share an id, and
  so one check. Rare; accepted.
- Checks are stored per repository, not per range: a change reviewed once is
  reviewed in any range that contains it. Full-context diffs make a change's
  context the file itself, so it hashes the same in every range.

### Check store (phase 1)
- `store.Store` behind the `review.Checks` interface (`Reviewed`, `Mark`).
  `review.Review.UseChecks` loads every change's check; `SetChecked` records
  it. The view sets the check even when recording fails, and shows "Not
  saved: …" in the footer until a later check saves cleanly.
- Location (decided v2): `codereview/checks.json` in git's *common*
  directory (`git rev-parse --git-common-dir`), so all worktrees of a clone
  share one set. Never committed; gone with the clone.
- Format: `{"version": 1, "reviewed": {"<id>": "<RFC 3339 time>"}}`. The time
  is unused, kept so expiry could be added without a format change.
- Every `Mark` rewrites the file through a temporary file and a rename, so a
  crash leaves the old checks, never half a file. Nothing to save on exit.
- An unreadable or corrupt file stops the tool at startup instead of being
  treated as empty: empty would overwrite every check on the next tick. A
  file of a newer format version is refused the same way.
- Nothing is ever pruned (decided v2): an id is about 70 bytes on disk.

### Context by code unit (phase 2, planned)
- A context provider per file type returns the line ranges that must stay
  visible around each change; `BuildRows` folds everything else as today
  (subject to the fold minimum). The fixed-lines rule becomes the last
  fallback, not the rule.
- **Go**: parse the old and the new source with `go/parser`; a change keeps
  the whole top-level declaration it touches (function or method, `type`,
  `var`/`const` block, imports), doc comment included. Old and new are both
  parsed so a deleted function shows whole too. A declaration over the cap
  (default 150 lines) shows its first line, its last line and fixed lines
  around the change, the gaps folded. Source that does not parse falls back.
- **JSON**: a bracket scan (string-aware) gives every `{}`/`[]` with its line
  range. Start at the innermost container around the change and widen one
  level at a time while the wider one stays under the cap (default 40
  lines); always keep the container's opening line, so its key shows.
  Detected by content, not extension, so `.pxlvl`/`.pxmap`/`.prefab` work.
- **Other files**: the indentation block — up to the nearest line above
  that is indented less, and down to where the indentation returns to it.
  Fixed lines if that yields nothing useful.
- Display only: a change's identity keeps its own three fixed lines, so
  wider context never reopens a reviewed change.
- Later, building on this: pin the enclosing unit's first line at the top of
  the view while scrolling through it.

### Configuration file (phase 2, planned)
- Optional; every setting has a built-in default, and a missing file is not
  an error. A file that does not parse stops the tool at startup with its
  path, like the check store.
- Settings start with: fold context and minimum, the Go declaration cap, the
  JSON container cap, tab width, font size, and file-name patterns mapped to
  a provider (e.g. `"*.pxmap": "json"`) for when content detection is wrong.

## Open questions
- Phase 2: where the configuration lives — per user, per repository, or
  both layered — and its format.
- Phase 6: which keys for search, given `n`/`N` already step through changes.

## Revision history
- v1 (2026-12-06) — initial spec; phase 0 (prototype) landed as c43fc39.
- v2 (2026-12-06) — phase 1: content-hash change ids (path + lines + 3
  context lines, stopping at neighbours); checks saved per repository in
  git's common dir, written atomically, corrupt file refused; no pruning.
  Three phase-1 open questions closed.
- v3 (2026-12-06) — new phase 2, context by code unit plus an optional
  configuration file; old phases 2–8 renumbered 3–9.
