# Command line — Living Spec

## Goal
One place to find and do anything. Pressing Shift twice opens a search box in
the middle of the window. Empty, it lists what was last used. Typing narrows
one list that mixes everything that matches:

- actions, with their keys;
- files;
- Go symbols;
- text in the code;
- settings.

Enter runs the action, opens the file, goes to the symbol or line, or changes
the setting. The reviewer needn't remember a key or where something is, and
learns the keys from the list as they go.

## Non-goals
- Replacing the keys. Every action keeps its key; the command line shows it.
- Writing settings to the YAML files. A setting changed here lasts until the
  tool exits. The files stay the place for lasting settings.
- Regular expressions or replace. Text search is plain, ignoring case.
- Searching outside the repository, or in its history.
- Fuzzy matching inside text in the code: text matches as typed.
- Commands that take arguments ("go to line 40" is the one exception, see
  open questions).

## Assumptions & constraints
- Double Shift means two presses of either Shift within 300 ms, with no
  other key pressed or held between them, and neither press held longer than
  300 ms. That way Shift+letter, Shift+click and selecting never open it.
  Shift is matched by key, not character, so it works on every layout.
- It opens over the code as a modal, about half the window's width, near
  its top. The view underneath takes no keys or clicks while it is open.
  Escape, a click outside it, or running an entry closes it.
- Its list is built from what is in memory, plus two lists read once in the
  background (repository files and text matches). It never blocks the
  window. Results that come later are added under their section's heading.
- A typed character arrives a tick after its key: opening happens on the
  second Shift's release, so nothing leaks into the box.

## Affected areas
- `codeview/`: actions reachable by name. Today most live only inside key
  handling: `toggleAllFolds`, `SetSplit`, `step`, `stepFile` and others.
  Each gets an exported method, and the key handling calls the same
  methods.
- `cmd/goreview/`:
  - `commandline.go`: the modal, double-Shift detection, the sections;
  - `actions.go`: the action list, each with a name, its key, when it is
    available, and what it runs.
- A new package `palette/` (no ebiten), shareable later as `textedit` is:
  - matching and ranking;
  - the recent list;
  - entry kinds.
- `store/`: the recent list, per repository, in `.git/goreview/recent.json`.
- `README.md`, the help footer ("shift shift: anything").

## Phases
- [x] **Phase 1 — The box, actions and recent**:
  - Double Shift opens the modal.
  - It lists every action, each with its key: the view's keys, the app's
    (`p`, `i`, `d`, `.` `,`, Ctrl+S, `m`, …) and those only in menus
    ("Copy as Markdown", "Resolve thread", …).
  - An action not possible now (no pull request, no change in focus) is
    left out.
  - Typing filters by fuzzy match; ↑ ↓ pick, Enter runs, Escape closes.
  - Empty, it shows recent entries first, then all actions.
- [x] **Phase 2 — Files and text**:
  - Files: the review's files first, then the repository's
    (`git ls-files`, read once in the background).
  - Text: lines in the review's files whose text contains the query, at
    least 3 characters. Then the repository's, through `git grep -F -i -n`
    at the commit under review, capped at 200 matches.
  - Enter goes there: in the review, or opened as navigation opens a file.
- [x] **Phase 3 — Symbols, notes and threads**:
  - Go symbols from the navigation index: functions, types, methods,
    constants and variables at package level, with their package.
  - The review's notes and the pull request's threads, by their text.
  - Enter goes to each.
- [x] **Phase 4 — Settings**:
  - Every setting from the YAML, with its value and its comment from the
    sample.
  - Those the running tool can change (split view, tab width, fold
    context, the AI agent, `github.markViewed`, …) change on Enter: a
    switch flips, a number or a choice opens a small editor in the same box.
  - The rest show where to set them, read-only.

## Design notes

### The box
```
┌──────────────────────────────────────────────────────────┐
│ > fold                                                   │
├──────────────────────────────────────────────────────────┤
│ Actions                                                  │
│   Open or close all folds                            e   │
│   Fold settings: context lines                 setting   │
│ Files                                                    │
│   codeview/folds.go                            in review │
│ Text                                                     │
│   codeview/rows.go:212   view.folds = ...                │
└──────────────────────────────────────────────────────────┘
```
- One input row, then the list.
- Section headings are rows that can't be selected. A section shows at most
  8 entries, with "… 23 more" at its end. Enter on "… more" shows all of
  that section only. Backspace past the text goes back.
- The right column is the key, or the kind ("in review", "setting", the
  package for a symbol).
- Matched characters are drawn bright, the rest dim.
- Drawn by the app over the code, as the view draws its right-click menu,
  rather than as an ebitenui `Window`: no window or focus to manage, and the
  same theme. The text input is the editor's model in one line (no
  wrapping), so editing keys behave as in notes.

### Keys in the box
- ↑ and ↓ move the selection through the entries, skipping section
  headings, and wrap from the last entry to the first. The list scrolls to
  keep the selection in sight. Page Up and Page Down move a page.
- The first entry is selected when the box opens and each time the list
  changes as you type, so Enter alone runs the best match.
- Enter runs the selected entry and closes the box. A click runs the entry
  under the mouse; hovering doesn't move the selection.
- Escape closes the box and runs nothing. Every other key edits the query,
  as in a note: ← → Home End, Ctrl+←/→, Ctrl+A, Ctrl+V.

### Matching and ranking
- Fuzzy for names (actions, files, symbols, settings):
  - the query's characters in order, ignoring case;
  - scored for matches at word starts (after `/`, `_`, `.`, a space, or a
    lower-to-upper case change), runs of consecutive characters, and
    shorter names;
  - a file matches on its name first, then its path.
- Plain substring for text in the code and notes.
- Sections keep a fixed order: recent, actions, files, symbols, text,
  settings. Ranking is within a section. A fixed order is predictable:
  the same query lands in the same place.
- Recent entries rank first within their own section too.

### Recent
- The last 20 entries run, newest first, with their kind and key (an
  action's name, a path, a path and line). They are kept per repository and
  survive restarts.
- An entry that no longer exists (a file gone, an action not possible now)
  is left out when shown, not deleted.
- The query typed for the last entry run is kept for this run of the tool.
  The box opens with it, selected, so Enter runs that entry again and
  typing replaces it. A query closed without running is not kept, and
  Backspace empties the box to show recent entries.

### Actions
- An action is `{name, key, available func() bool, run func()}`. Its key is
  shown as the help footer writes it.
- The view's key handling and the action list call the same methods, so an
  action never drifts from its key. A test checks that every key in the
  help footer has an action.
- Menu entries become actions only where they need no right-click target,
  or use the change in focus ("Write note", "Copy as Markdown", "Explain
  this change").

### Built (phase 1)
- `palette.Match`: fuzzy, ignoring case, by dynamic programming over the
  query and the name. It gives the best score and the matched positions.
  Runs weigh more than word starts, so "fold" finds "… folds" before
  "Find one line, then done". Standard library only, checked by a test.
- `store.Recent` (kind and ID), `Remember` (newest first, no copies, 20),
  `ReadRecent` and `WriteRecent` (through a temporary file), at
  `.git/goreview/recent.json`. A file that can't be read shows a problem
  and starts empty.
- `codeview.Action` and `CodeView.Actions()`: 35 actions, each left out
  when not possible now. That means no file, no change in focus, no
  selection, no host hook, or nothing searched yet for Find next. The keys
  call the same exported methods (`StepChange`, `ReviewAndNext`,
  `ToggleAllFolds`, …). A test checks every key in the help footer has
  an action.
- The app adds "Explain this change" (with a change in focus and an AI
  agent) and "Quit goreview" (esc).
- `doubleShift`: ticks at 60 a second, each press at most 18 ticks, the
  second press within 18 of the first release. It fires on the second
  release. A press must be fresh: Shift still held after a capital doesn't
  start a tap. Another key or a mouse button spoils it, and so does typing
  going to a text field.
- The box is modal as loading is: while open, the app's update runs only
  the box and the background reads; the UI waits. It is drawn after the
  UI, over a dimmed window.
- The query is the note editor in one line (`MaxLines` 1), driven by the
  box: placed, updated and drawn by hand. The editor gains `Intercept`, a
  hook that takes ↑ ↓ Page Up and Page Down for the list, and Backspace
  past the text to leave a section shown in full.
- A click runs an entry when pressed and released on it; a press outside
  closes the box. The wheel scrolls.
- Matched characters are drawn in the note blue, the rest in the text
  colour, so labels stay readable.
- **Differs from the plan:**
  - Recent entries live in `store`, not `palette`: `palette` only matches.
  - With only one section, it isn't cut to 8: the whole list shows.
  - The footer shows "shift shift anything".

### Built (phase 2)
- Sections: Recent, Actions, Files, Text. Files show once something is
  typed; text from three characters.
- `palette.MatchPath` matches the file's name first (positions placed in
  the whole path), else the whole path. A name match gets a bonus, less for
  a deeper path.
- The repository is the folder navigation reads (`navigator.root`), at the
  head under review. `git ls-files -z` runs in the background when the box
  opens, until it succeeds once: a pull request's worktree may not be
  ready yet.
- Text in the review's files is searched at once, over lines as they are
  now (not removed lines). The repository is searched by
  `git grep -F -i -n -I -z` once the query has stood 9 ticks (150 ms), in
  the background. A newer query cancels the older search, and reading
  stops at 200 lines. Repository lines in the review's files are dropped,
  being listed already.
- When results arrive the list is built again, and the selection stays on
  the same entry.
- Enter on a file: the review's at its top, else opened as navigation opens
  one. On a line: `jump` to it, in the review or at the head.
- Recent files and lines come back as recent entries ("file" by path,
  "line" by path:line). They are left out when the file is gone, once the
  repository's files are known.
- A label too wide for its row is cut with "…" (`fitLabel`). A file cuts
  at its start, keeping its name. A line keeps its `path:line` and shows
  its text from a little before the first match. Anything else cuts at
  its end. The room is what the key or kind on the right leaves, and rows
  are clipped to the list.
- **Differs from the plan:** "go to line" (open question 1) is not built.

### Built (phase 3)
- `navigate.Index.Symbols()`: every package-level declaration of the
  module, tests included. A method is named by its receiver's type
  (`Client.FetchAll`, without pointer or type parameters), with its kind
  and package. Worked out on first need and kept with the index.
- Symbols show once something is typed and the index is ready, matched
  fuzzily on the name, best first, at most 500. The right column says
  "method in fetch". Enter jumps to the declaration. They are remembered
  as a line (path:line).
- Notes and threads match as text does, from three characters. Each shows
  its place and the first line holding the query, with the author or
  "note" on the right.
  - Notes are on changes, on selected lines, and whose change is gone (at
    the file's top), then notes on files outside the review.
  - Threads are the pull request's: Enter goes to the thread as the
    Discussion panel does.
- Notes and threads aren't kept as recent: they change and go.
- Sections: Recent, Actions, Files, Symbols, Text, Notes, Threads.

### Built (phase 4)
- The sample is embedded by a small package at the repository's root
  (`goreview.Sample`). `config.Comments` reads each setting's comment from
  it: the comment on its line, joined with the comment lines under it that
  line up. A setting without one (the Explain questions) shows its
  section's. `display.tabWidth` gained a comment in the sample.
- `config.Keys`, `Kind`, `Get` and `With`. `With` sets a value written as
  text, then runs the same check as loading a file, so a value out of range
  is refused with the same message. The keys moved out of the sample test,
  which now uses `Keys`.
- Settings show once something is typed, matched on their key, with the
  value on the right (cut at 24) and the comment under the list while
  selected. A query matching "settings" offers "Show all settings", which
  lists every one in order.
- Enter:
  - a switch flips, and the box closes;
  - a choice (`display.layout`, `ai.agent`) lists its values, the current
    one marked "now";
  - anything else puts its value in the box to edit, "Set to …" applying
    it.

  Once set, the box closes, as after an action. A refused value shows why
  in the heading, the box staying open. Escape goes back to the list, with
  the query typed before.
- Changes apply at once: the view's split, folds and tab width (new
  `SetFolds` and `SetTabWidth`), the agent, the Explain questions and
  marking viewed. The context and tab width settings reload the review,
  as `r` does, so units are found again.
- Read only, with why: `display.fontSize`, `github.detect`, and the lists
  and maps.
- **Differs from the plan:** "Show all settings" and the line under the
  list were added, so the comments have somewhere to show.

### Go to line (after phase 4)
- A query `:40` is line 40 of the file on show; `path:40` names a file by
  its path, else by the end of its path (`rows.go:40`), else by the best
  fuzzy matches. Up to 5 are offered, the review's files first among
  equals.
- They show in a "Go to" section first, so Enter goes there. The rest of
  the list still shows for the query.
- Enter jumps as navigation does, and the line is kept as recent.

## Open questions
1. ~~"Go to line"~~: built after phase 4, see below.
2. Whether settings changed here should be offered "Save to repository
   settings". This is left out for now (see non-goals); the comments in
   the files would have to be kept.
3. Whether Shift Shift should work while a text input has focus (a note
   being written). The proposal is no: it would surprise someone writing a
   capital letter twice.

## Revision history
- v1 (2026-12-07): draft. Four phases: actions and recent; files and text;
  symbols, notes and threads; settings.
- v2 (2026-12-07): the keys in the box spelled out: ↑ ↓ move the selection,
  Enter runs it.
- v3 (2026-12-07): phase 1 built.
- v4 (2026-12-07): phase 2 built.
- v5 (2026-12-07): phase 3 built.
- v6 (2026-12-07): phase 4 built; every phase done.
- v7 (2026-12-07): the box closes once a setting is set, and opens with the
  query last run.
- v8 (2026-12-07): go to line.
