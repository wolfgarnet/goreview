# Review tool — Living Spec

## Goal
A standalone desktop tool for reviewing code changes, AI-generated ones in
particular, with more context than GitHub's review view gives. Each changed
file is shown whole, with unchanged code folded around the changes and
opened on demand. Every change can be checked off as reviewed, and those
checks survive restarts and new commits: when the author pushes a fix, only
the changes that actually changed need reviewing again. Notes on changes
export as Markdown, to hand back to the author (human or AI). It works on any
git repository.

## Non-goals
- Syntax colours for languages other than Go.
- Side-by-side layout is its own spec: `docs/side-by-side/spec.md`.
- GitHub pull requests are their own spec: `docs/github/spec.md`.
- Posting review comments to GitHub. Export goes to Markdown; the reviewer
  pastes it where it belongs.
- Editing code. The tool is read-only.

## Assumptions & constraints
- Built on ebiten and the `wolfgarnet/ebitenui` fork, pinned by commit with a
  `replace` in `go.mod`.
- Text is drawn straight with ebiten `text/v2` in a custom widget
  (`codeview.CodeView`); ebitenui's `TextArea` lays out the whole text and
  cannot colour tokens, so it is not used for code.
- Only visible rows are drawn, so file length costs nothing per frame.
- Git is the source of diffs, run as a subprocess (`git diff -U1000000`, so
  each file is one hunk holding the whole file).
- Measured on a large Go repository: 60 commits (247 files, 77k lines) load and colour
  in about 100 ms. Loading must stay well under a second for ranges like that.

## Affected areas
- `diff/` — running git, parsing unified diffs.
- `syntax/` — Go token colouring.
- `review/` — the review model: files, changes, checks.
- `codeview/` — the CodeView widget, row folding, theme.
- `cmd/goreview/` — the app: window, file list, wiring.
- `store/` — the check store (phase 1).
- `scope/`, `config/` — context finders and the configuration (phase 2).
- `session/` — loading and reloading (phase 3).
- `export/` — notes as Markdown (phase 4).
- `clip/` — the clipboard (phase 5).
- New in later phases: navigation index (phase 7), GitHub fetch (phase 9).

## Phases
- [x] **Phase 0 — Prototype**: whole-file diff, Go colours, folding,
  checkbox per change, navigation across files, file list with progress.
  State in memory only. (c43fc39)
- [x] **Phase 1 — Remembered checks that survive new commits**: give each
  change a content identity and save checks per repository, so reopening the
  tool or reviewing a new revision unchecks only changes that differ.
- [x] **Phase 2 — Context by code unit, and a config file**: keep the
  enclosing code unit visible around each change instead of a fixed six
  lines — the whole Go declaration, the enclosing JSON object or array
  (widened while small), an indentation block for other files — with size
  caps; every default overridable from an optional configuration file.
- [x] **Phase 3 — Reload**: `r` re-runs git diff in place, keeps checks, and
  flags changes that are new since the last load.
- [x] **Phase 4 — Notes and export**: a note on any change; export every note
  as Markdown with file and line references.
- [x] **Phase 5 — Select and copy**: drag to select text, copy to the system
  clipboard; also copy the notes export, and paste into the note editor.
- [x] **Phase 6 — Search in file**: `/` to search, step through matches. Key
  clash with `n`/`N` (change navigation) to be settled in the phase.
- [x] **Phase 7 — Code navigation**: go to definition and find references,
  into files the diff does not touch, shown read-only in the same view with a
  back stack. Go only, via `go/packages`. (Proposed as 7a definition / 7b
  references; the user chose one phase.)
- [x] **Phase 8 — Commit by commit**: pick one commit of the range and review
  only its changes; `<` / `>` step commits.
- [x] **Phase 9 — Ask AI**: ask a question about the change in focus; an
  agent CLI (configured, else the first of claude / codex / gemini found on
  PATH) answers read-only, streamed into a panel, savable as the note.
- [ ] **Phase 10 — GitHub pull requests**: moved to its own spec,
  `docs/github/spec.md`.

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
- Location (decided v2): `goreview/checks.json` in git's *common*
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

### Context by code unit (phase 2)
- `scope.Apply` sets `review.File.Keep`: line ranges (diff indices) that stay
  visible. `codeview.BuildRows` marks changed lines and `Keep` visible and
  folds every other run of at least `fold.minimum` lines. A nil `Keep` still
  means fixed `Context` lines per change, which the row tests use.
- Both sides are analysed: `diff.File.Sides` rebuilds the old and the new
  file with line maps both ways (colouring uses it too). A change's added
  lines are placed in the new file and its removed lines in the old, so a
  deleted function is found in the old file and shown whole.
- A finder per kind returns spans and whether they show their units whole.
  Kept per change: the spans, plus `context.always` (2) lines either side
  always, widened to `context.lines` (6) when no unit was found or one was
  over its cap. `always` was not in the v3 plan: without it, a change on the
  last line of a small JSON object showed nothing past the closing bracket.
- **Go** (`go/parser`, comments on, object resolution off): top-level
  declarations with doc comments. Over `context.go.maxLines` (150): first
  and last line only. Partial ASTs from broken source still give their
  readable declarations; `BadDecl`s are skipped. A file yielding no
  declarations falls back to indentation. A change outside every declaration
  (package clause, loose comments) gets fixed lines.
- **JSON**: a string-aware bracket scan; unbalanced brackets fall back to
  indentation. Innermost container holding the whole change, widened while
  the parent fits `context.json.maxLines` (40). Innermost already over the
  cap: its opening line only, plus fixed lines. Detected by `json.Valid` on
  the content (old content for a deleted file), so JSON files with other
  extensions need no configuration.
- **Indentation**: the block's header is the nearest line above indented
  less than the change's least-indented line; the block runs to where
  indentation returns to the header's, taking a closing line (`}`, `]`,
  `)`, `</`, `end`) at the header's indent with it, and dropping trailing
  blank lines. A change at indent 0 has no block. Tabs count to `tabWidth`.
- **Detection order**: `fileTypes` pattern (longest match wins, ties by
  name, so map order never matters) → `.go` → valid JSON → indentation.
  `lines` turns units off for a file.
- Measured on the same repository (60 commits, 244 files): 35k visible lines against
  31k with fixed lines — whole functions show, and small changes in short
  functions often show fewer lines than before. Context costs ~100 ms on
  top of loading, nearly all of it parsing Go.
- Markdown gains little: prose sits at indent 0, so it gets fixed lines. A
  heading-section finder is an obvious next kind (open question below).

### Configuration file (phase 2)
- `config.Files`: `<user config dir>/goreview/config` then
  `<repository root>/.goreview`, each looked for as `.yaml` and `.yml`;
  both present is an error. `config.Load` decodes each over the defaults with
  `yaml.v3` in strict mode (`KnownFields`), so later files override only the
  keys they set; `fileTypes` merges by pattern. Unknown keys, wrong types,
  bad patterns, unknown kinds and out-of-range numbers stop the tool at
  startup with the file names. An empty file is fine.
- Settings: `fold.minimum`, `context.lines`, `context.always`,
  `context.{go,json,indentation}.maxLines`, `display.tabWidth`,
  `display.fontSize`, `fileTypes`. `-fontsize` overrides the file.
- Defaults live once, in `scope.DefaultSettings` (plus fold minimum and font
  size in `config.Default`); a test asserts the two agree.

### Reload (phase 3)
- `session.Loader` holds the directory, git arguments, scope settings and the
  open check store; `Load(previous)` is the one path for the first load and
  every reload: diff → `review.New` → `scope.Apply` → `UseChecks` →
  `Compare(previous)`.
- `review.Review.Compare` marks `File.Fresh` for every change whose id the
  previous load lacked and counts fresh and gone ids. Fresh is relative to
  the previous load in this session only — never stored. A reworked change
  is fresh (new id) and its old id is gone.
- Opened folds are keyed by line index, so they carry over only for a file
  whose diff lines are identical; any other file starts closed.
- `CodeView.SetReview` keeps the place: the file by path (else the file now
  at the old position, clamped), the change by id, else the scroll offset.
  It tells the host through `OnFileShown`, so the list follows.
- Fresh, unchecked changes show a yellow dot by the checkbox, a yellow
  scrollbar tick, a `*` in the file list and "N new" in the header. The
  footer shows the reload summary for four seconds, in yellow; a failed
  reload shows its error and keeps the old review.
- Reload runs on the UI goroutine: about 200 ms on 60 commits of that repository,
  a visible pause. Move it off-thread if it grows.
- **Found and fixed:** with no arguments the tool ran plain `git diff`, which
  compares the working tree with the *index* — staged work vanished from the
  review, contrary to the README. No arguments now means `HEAD`.
- Untracked files are in no git diff; the README points at `git add -N`.
  Showing them automatically is a candidate for later.

### Notes and export (phase 4)
- Notes live in the check store, keyed by change id like checks: a note
  stays on a change that moves and stays behind when it is reworked. The
  store format went to version 2 (`notes` map, omitted when empty);
  version 1 files read as having no notes. An empty note deletes the entry.
- `review.Notes` (`Note`, `SetNote`) beside `review.Checks`; the store is
  both. `File.Notes` per change, `Review.SetNote` records and, like
  `SetChecked`, keeps the edit on screen if saving fails.
- Display: `codeview.AddNotes` inserts `RowNote` rows after a change's last
  line, wrapped (`Wrap`: at spaces, mid-word for long words, runes not
  bytes) to the code area's width; rows are rebuilt when the width changes.
  Note rows have their own background and a "note" label in the gutter;
  clicking one edits it. The header counts notes.
- Editing: `c` (or a click on a note) asks the host via `OnEditNote`. The
  app adds an editor row — label with the change's location plus a
  single-line ebitenui `TextInput` — under the code view, and sets
  `CodeView.Suspended` so the view's keys do not fire while typing. Enter
  saves through the input's submit handler; Escape cancels. A click
  anywhere but the editor or the noted change's own lines and note saves
  and closes (added in review: losing typed text by accident is worse than
  an unwanted save). The check runs before the UI's update, so the click
  then acts as usual — ticks another change, picks another file.
- `c` opens the editor on its *release*. The typed character of a key can
  reach ebitenui a tick after the key reads as pressed, so opening on the
  press let the newly focused input catch the "c" (found in play-testing;
  deferring focus one tick did not help). It opens only if the press began
  while the view had the keys, so a "c" typed in the editor cannot reopen it
  when released after Enter. The editor row is removed on the next tick,
  because the submit handler runs while ebitenui is still walking the
  container's children.
- The fork's `TextInput` is single-line, so a note is typed as one line.
  Export and display already handle newlines, for when a multi-line editor
  arrives.
- Export (`export.Markdown`): title, then per file with notes, per note a
  `### path:first-last` heading (new line numbers; old ones, said so, for a
  pure removal), the change as a ```diff block (cut at 30 lines, fence
  lengthened past any backticks in the code), and the note as a blockquote.
  `m` writes it to `notes.md` beside the checks; `-export` prints it and
  exits without a window, so a script or an AI agent can read the review.
- Only notes on changes in the current diff are exported. Notes on changes
  that were since reworked stay in the store, unseen (open question).

### Select and copy (phase 5)
- Clipboard: `golang.design/x/clipboard` behind a small `clip` package — the
  library the ebitenui fork's own copy-paste demo uses; X11 on Linux (cgo,
  which ebiten needs anyway). `clip.Open` never fails: an unavailable
  clipboard is remembered, and each copy or paste shows the reason in the
  footer. On X11 the copied text is served by the process, so it lasts only
  while the tool runs unless a clipboard manager takes it.
- Selection is held as `Position{Row, Column}` (display columns) and
  cleared whenever rows rebuild — folding, reload, a note edit, a resize
  that rewraps notes — since row indices change then. Holding it as file
  lines instead would survive those, at the price of mapping across folds;
  not worth it yet.
- Dragging starts only in the code area (the gutter keeps its clicks for
  checkboxes and focus); a press clears the old selection. Dragging past the
  top or bottom scrolls, faster the further out. The highlight covers a
  through-running row one column past its end, for the line break.
- Copy takes what was seen: each line row's code between the columns, fold
  and note rows adding nothing; columns map back to byte offsets through tab
  expansion (`OffsetAtColumn`), so tabs copy as tabs.
- `Ctrl+C` (or Command) with nothing selected copies the change in focus:
  its new lines, or its old lines for a pure removal.
- With Control held the view ignores its single-letter review keys, so
  `Ctrl+X` cannot mark a change reviewed, and `c` does not open the note
  editor on `Ctrl+C`.
- `Ctrl+Shift+C` copies the change in focus as Markdown, in the export's
  shape (`export.Change`: location heading, diff, note quoted if any) —
  sending one remark to the author. Decided in review: `Ctrl+C` stays plain
  code even when the change has a note, so what it pastes never depends on
  whether a note exists.
- `m` now also copies the export.
- Escape (added in review) closes the first open thing — note editor,
  selection, then the tool — in one place, `app.handleEscape`, before the
  UI updates. Split between the editor and the view, one press cancelled
  the editor and then reached the view on the same tick. Quitting needs no
  confirmation: checks and notes are saved as they are made.
- Note editor: `Ctrl+A/X/C/V`, wired by the app since the fork's
  `TextInput` leaves the clipboard to its host; a paste is flattened to one
  line, the input being single-line.
- Not done: double-click to select a word, keyboard selection (Shift with
  arrows), select-all in the code view.

### Search in file (phase 6)
- Keys (decided at the phase start, cheap to change): `/` or `Ctrl+F` opens
  a Find row under the code; Enter and Shift+Enter step to the next and
  previous match from inside the input. `n`/`N` keep stepping through
  changes — no key changes meaning with a mode.
- `/` is matched by the character typed (`ebiten.AppendInputChars`), not
  by `KeySlash`: Ebiten keys are physical positions, and on a Danish layout
  `/` is Shift+7 while `KeySlash` is the `-` key.
- Matching (`FindMatches`): plain substring, case-insensitive unless the
  query has an upper-case letter; non-overlapping; over every diff line,
  added and removed alike, folded or not. Case folding keeps byte offsets
  valid by leaving any rune whose lower case has another byte length as
  it is.
- The search starts at the top visible row and wraps (`NextMatch`).
  Stepping to a match inside a fold opens that fold, then scrolls it to a
  third of the way down if it is not comfortably in view, and scrolls
  sideways if the match is off to the right.
- Highlights: every match tinted, the current one brighter, drawn under
  the selection; the header shows "match i / n", "n matches" before any
  step (after switching files — the query carries over and is searched
  again), or "no matches".
- The view's keys pause only while the Find input has the focus; a click
  outside the row takes the focus away, so the reviewer can work with the
  matches still lit, and `/` refocuses with the query selected. The view's
  `Suspended` is now set by the app every tick from the editor and search
  state, before the UI updates.
- F3 / Shift+F3 (added in review) step to the next / previous match from
  the view or from the Find input. The view remembers the last query, so
  after the Find row is closed F3 brings it back — highlights and all — and
  steps from the top of the view; Escape then clears the highlights. `/`
  reopening the row relights the query it still holds.
- Escape order: note editor → Find row → highlights brought back by F3 →
  selection → quit.
- The whole review's progress moved from the bottom bar to the top bar's
  right end ("i / n in file   j / m overall", the overall turning green
  when everything is reviewed); the bottom bar keeps key help and messages.
- Not done: search across all files, regular expressions, whole-word.

### Code navigation (phase 7)
- Engine: `golang.org/x/tools/go/packages` in process (`navigate`
  package), not gopls: exact compiler answers, nothing to install or run.
  `Load` type-checks `./...` of the module, tests included, with an
  overlay of every changed Go file's new side, so a commit-range review
  navigates the reviewed code. Files outside the diff come from disk — the
  known gap when the working tree differs from the range's end.
- Cost, measured on that repository (146 packages, 2304 files): load ~15–19 s
  and ~180 MB, so it runs on a goroutine from start-up and after every
  reload (`indexing Go code…` at the footer's right). A reload keeps the
  old index until the new one is ready; a superseded load is cancelled.
- References match objects across packages by `objectpath` key, since an
  importing package sees another's objects through export data as
  different `types.Object`s; locals compare by identity. The key is costly:
  computing it for every identifier took 29 s per query there. A
  name check first brings it to 35 ms with the same 470 results for a
  widely used error helper. A file in a package and its test variant is deduplicated by
  location.
- Files are keyed by the name their syntax was parsed from
  (`Fset.File(syntax.Pos()).Name()`): `CompiledGoFiles` is empty unless
  the load mode asks for it, which silently made every lookup miss.
- Interaction: Ctrl+click → definition, Ctrl+Shift+click → references,
  Alt+← / Backspace / mouse back button → back. Ctrl+click neither selects
  nor toggles the row's checkbox. Removed lines answer "in no file now".
- A definition in a changed file opens that review file at the line (fold
  opened, identifier marked green until the next click); one elsewhere
  opens as a read-only source file (`review.Source`: all context lines,
  one keep range so nothing folds, highlighted), header "not in the diff …
  read only". Its file list selection is left alone. The review keys that
  move (`n`, `u`, `x`, `[`, `]`) first return to the review place left.
  Search works in source files too.
- Holding Ctrl over code (added in review) underlines the identifier
  under the mouse and shows a hand cursor when a click would navigate:
  with a definition in source, or with Shift, anything naming something
  (references work for built-ins). `Index.Identifier` answers; the view
  asks through `OnHover` only when the mouse reaches a new place — moving
  within the marked name, or over the same spot, asks nothing.
- Where back leads (added in review): the header shows `alt+←` while the
  stack is not empty (a "back to path:line" label was tried and dropped
  as too much), and a place remembers the
  identifier clicked to leave it (the hover mark, else the last jump mark
  when leaving from the references list), marked green again on return. A
  Ctrl+click also marks what was clicked, so a references list shows what
  it lists.
- Forward (added in review): Alt+→ or the mouse's forward button returns
  to where back came from; a new jump drops the forward path, as in a
  browser. Both stacks live in `codeview.History` (tested), the header
  showing `alt+→` too while there is somewhere to go forward to.
- Back stack of `codeview.Place` (file or source file, scroll, change);
  cleared on reload, when old places no longer mean the same code.
- References panel: a list under the code, fixed at 240 px (a `List`
  otherwise asks for every entry's height), capped at 2000 entries,
  re-pickable entries (`AllowReselect`) so going back and picking the same
  one works. Jumping keeps the panel open; Escape closes it (order: note
  editor → Find row → references → highlights → selection → quit).
- Not done: navigating from a file outside the module (standard library,
  module cache — they are not indexed), type definitions of a variable,
  implementations of an interface, non-Go languages.

### Commit by commit (phase 8, decided at the boundary)
- A picker above the file list: all commits, each commit oldest first,
  and uncommitted changes when the range reaches the working tree. `<` /
  `>` step it, matched by typed character (a Danish keyboard has a `<`
  key; `{` `}` need AltGr, which reads as Ctrl).
- Ranges with a picker: none (no: only uncommitted), `A`, `A..B`,
  `A...B` (from the merge base); anything else gets none.
- One commit's diff is against its first parent, or the empty tree for a
  root commit.
- Checks stay in the one store keyed by content: a change identical in a
  commit and in the whole range is checked in both; one reworked later, or
  whose surroundings changed, is checked separately — it is not the same
  code. Accepted.
- Built (phase 8): `session.Commits` reads the range with `git log
  --reverse` (merge base for `...`, validated with `rev-parse --verify`,
  so a path argument gets no picker); `CommitArguments` diffs `hash^`
  against `hash`, or the empty tree (`hash-object -t tree --stdin`) for a
  root; `Loader.Selected` overrides the range's arguments.
- Picked over a dropdown: an always-visible list above the files, at most
  8 rows tall before it scrolls — every commit in sight, and it reuses the
  file list's widget. Only shown with at least two choices; a placeholder
  keeps the file list in the column's stretching row otherwise.
- Picking loads with no previous review, so nothing is marked new —
  another commit is no later version of this one. The view keeps its file
  by path. The header shows the commit's short hash; the window title and
  the notes export title name it.
- Reload re-reads the range, keeping the commit picked by hash
  (`pickerKeys`/`keepChoice`, tested), else falling back to all, saying
  so. `<` / `>` are handled before the view's no-file check, so an empty
  commit cannot trap the reviewer.

### Ask AI (phase 9)
- Decided at the start: built-in profiles for all three agents, Codex and
  Gemini from their documentation (developers.openai.com/codex/
  noninteractive, geminicli.com/docs/cli/headless), untried — only claude
  is installed here; follow-ups in this phase; `a` opens.
- `ask` package: `Agent` = name + argument builder (session → command
  line) + optional stream parser; `Choose` picks `ai.command` (custom),
  else `ai.agent`, else the first profile on PATH. Profiles:
  - claude: `-p --output-format stream-json --verbose
    --include-partial-messages --permission-mode plan --allowedTools
    Read,Grep,Glob`, `--resume <session>`; text deltas stream, tool calls
    are activity, the result's text is used when nothing streamed.
  - codex: `exec --sandbox read-only --json [resume <thread>] -`;
    agent_message items as they complete. Whether `resume` reads stdin is
    undocumented.
  - gemini: `--approval-mode plan --output-format stream-json -p <short>`
    with the question on stdin (appended to -p), `--resume <session>`.
    Plan mode is missing in older versions, and nothing documents it as
    enforced under -p.
  - custom: plain stdout; no session, so a follow-up resends the
    conversation (`TranscriptPrompt`).
- Prompt: read-only instructions, what is under review, the change as the
  export writes it (location, diff, note), the kept code unit around it as
  it is now, numbered (capped at 200 lines), the selection, the question.
  A session follow-up sends the question alone.
- `Run` streams events on a channel; stopping kills the agent's whole
  process group (Unix): a killed `sh` left `sleep` holding the output
  pipe, and reading never ended — the test caught it; Claude's own tool
  processes would do the same. Sends give up once stopped, so a closed
  panel leaks no goroutine.
- Panel: transcript (wrapping `TextArea`, kept scrolled to the end) under
  the code, 320 px, title "agent about path:lines · activity… Ns", buttons
  Save answer as note (appended after an existing note) and Copy answer;
  question row below it. One conversation, about one change: asking about
  the same change continues it, another starts afresh; a reload or commit
  pick ends it. Escape: stop a running answer, then close (the
  conversation is kept for reopening).
- Not done: the note editor is single-line, so a saved multi-line answer
  shows in the note rows but is awkward to edit there (the existing open
  question). Markdown in answers is shown as plain text.

## Open questions
- A multi-line note editor (the fork's `TextInput` is single-line).
- Show untracked files without `git add -N`?
- A Markdown finder (the enclosing heading's section)? Prose files get only
  fixed lines today.

## Revision history
- v1 (2026-12-06) — initial spec; phase 0 (prototype) landed as c43fc39.
- v2 (2026-12-06) — phase 1: content-hash change ids (path + lines + 3
  context lines, stopping at neighbours); checks saved per repository in
  git's common dir, written atomically, corrupt file refused; no pruning.
  Three phase-1 open questions closed.
- v3 (2026-12-06) — new phase 2, context by code unit plus an optional
  configuration file; old phases 2–8 renumbered 3–9.
- v4 (2026-12-06) — phase 2: `scope` package (Go declarations, JSON
  containers, indentation blocks, size caps, both sides analysed), `Keep`
  ranges drive folding; `context.always` added; layered YAML configuration
  (user + repository, strict keys). Config open question closed; Markdown
  finder raised.
- v5 (2026-12-06) — phase 3: reload through `session.Loader`, fresh-change
  flags, place kept by path and id, folds carried for unchanged files;
  no-argument diff fixed to compare against HEAD; untracked files raised.
- v6 (2026-12-06) — phase 4: notes keyed by change id in the store (format
  v2), wrapped note rows, editor row with suspended view keys, Markdown
  export via `m` and `-export`; phase 5 widened to copy the export and paste
  into notes; orphaned notes and a multi-line editor raised.
- v7 (2026-12-06) — phase 5: drag selection (row/column positions, cleared
  on rebuild), copy of the selection or the focused change, export copied
  by `m`, cut/copy/paste in the note editor, through `golang.design/x/
  clipboard` failing soft; `Ctrl+Shift+C` copies one change as Markdown;
  Escape closes editor, selection, then quits.
- v8 (2026-12-06) — phase 6: search in file (`/`/`Ctrl+F`, Enter/Shift+Enter
  inside the input, smart case, folds opened on reveal, query carried
  across files); `/` matched by typed character for non-US layouts; search
  key question closed. F3 / Shift+F3 with a remembered query; overall
  progress moved to the top bar.
- v9 (2026-12-06) — phase 7: Go navigation in one phase (definition,
  references, read-only source files, back stack) on `go/packages` with a
  background index; references sped from 29 s to 35 ms by a name check;
  file keys from the parsed file name. Ctrl-hover underlines clickable
  identifiers; the header shows `alt+←` / `alt+→` when there is somewhere to go,
  and returning marks the clicked identifier; Alt+→ goes forward again.
- v10 (2026-12-06) — phase boundary: Ask AI added as phase 9, ahead of
  GitHub (now 10); phase 8's picker, keys, ranges and check sharing
  decided.
- v11 (2026-12-06) — phase 8: commit picker (list above the files rather
  than a dropdown), `<` / `>`, per-commit diffs incl. root, choice kept by
  hash across reloads.
- v12 (2026-12-06) — phase 9: Ask AI with claude/codex/gemini profiles and
  custom commands, streamed answers, follow-ups by session or transcript,
  save as note; process-group kill found by the stop test.
- v13 (2026-12-06) — renamed codereview → goreview (module, command,
  `.git/goreview/` store, `~/.config/goreview/` and `.goreview.yaml`
  config). No migration code: the one existing store was moved by hand.
- v14 (2026-12-07) — phase 10 moved to its own spec, `docs/github/spec.md`.
- v15 (2026-12-07) — notes whose change is no longer in the diff show at the
  top of their file, and in the export and send panel. The store (format 4)
  records each change note's path, location and diff when it is written.
