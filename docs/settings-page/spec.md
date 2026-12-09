# Settings page — Living Spec

## Goal
One page that shows every setting as it applies to the repository under
review, and where each value comes from, and that changes them where they
belong. Today the reviewer has to know two YAML files exist, where they
are, and which one wins; the command line can only change a setting until
goreview exits.

The page lists every setting with:
- its value in force;
- where that value comes from: the default, the user file, the repository
  file, or this run;
- its value in each file that sets it, so an overridden value is visible;
- its comment from the sample.

From the page the reviewer can set a setting in a chosen file, take it out
of a file so the one below shows through, or set it for this run only.

## Non-goals
- Editing YAML by hand on the page. Each setting is edited as a value; a
  list or a map is edited as a short YAML text in phase 3.
- Settings of other repositories. The page is about the one under review.
- Watching the files for edits made elsewhere. The page reads them when
  it opens.
- Keeping comments a person wrote inside a file exactly where they were
  when a setting is taken out. Comments on other settings are kept.

## Assumptions & constraints
- **The layers, lowest first:**
  1. the default;
  2. the user file, `~/.config/goreview/config.yaml`;
  3. the repository file, `.goreview.yaml` at the repository root;
  4. the private repository file, `config.yaml` in `.git/goreview/`
     beside the checks: for settings of one person in one repository,
     such as `ai.environment` picking a work account. It is never
     committed, and is shared by the repository's worktrees;
  5. this run: what the command line set.
- **Writing keeps the file's other keys, order and comments.** yaml.v3's
  node tree is edited in place, not decoded and written again.
- **A value is checked before it is written.** The whole configuration is
  loaded with the changed file and validated. A refused value names the
  problem and writes nothing.
- **A setting read only at start** (`display.fontSize`, `github.detect`)
  can be written to a file. The page says it takes effect on the next
  start.
- **Both `.yaml` and `.yml` existing** is already an error; the page says
  so and writes neither.
- Pull request worktrees: the settings files are those of the directory
  goreview was started in, as today, not of the worktree.

## Affected areas
- `config/`: the private layer in `Files` and `Load`; which layer each
  setting comes from; setting and removing a key in a file's node tree.
- `cmd/goreview/`: the page, opened from the command line and a key,
  shown in a modal over the window, 90% of its size (v10).
- `cmd/goreview/settings.go`: the command line's settings rows also say
  where a value comes from, and offer "Open in the settings page".
- `goreview.sample.yaml`, README.

## Phases
- [x] **Phase 1 — Inspect**:
  - The page lists every setting by section, with its value in force, its
    source, and the values set in each file. A filter box narrows it, as
    the command line matches keys.
  - The files at the top: their paths, whether each exists, and the error
    if one can't be read.
  - Opens from the command line ("Settings page") and `Ctrl`+`,`; Escape
    closes it.
  - The private repository file is read, lasting settings included, from
    this phase on.
- [x] **Phase 2 — Edit values**:
  - Enter on a setting edits it: a bool flips, a setting with choices
    offers them, any other value is typed.
  - Edits go to the file chosen at the top of the page, which is made if
    missing. It starts at the private repository file.
  - "Remove from this file" takes a key out, so the layer below shows
    through.
  - "This run only" sets it as the command line does.
  - A value written is put to use at once, as the command line does: the
    review reloads when a context or tab width setting changes.
- [x] **Phase 3 — Lists and maps**:
  - `ai.command`, `ai.quick`, `ai.environment`, `generated` and
    `fileTypes` edited as YAML text in a multi-line box, checked as a file
    would be.

## Built (phase 1)
- `config.Layers` names the three files; `Layer.Read` reads one alone,
  finding the keys it sets from its YAML node tree. `Files` and `Load`
  include the private file, so it applies from this phase on.
- The page takes the code view's place, in a holder of its own, so the
  panels around the code stay. It has a title naming the repository, the
  files (path from ~, how many settings each sets, "(none)", or the error
  on one line), a filter, the rows, and the selected setting's detail:
  comment, value in force and source, every file's value, and a note for
  a setting read only at start.
- Rows keep the settings' order so sections stay together; the filter
  matches keys as the command line does.
- "This run" is every key the command line changed.
- **Differs from the plan:**
  - No section headings in the list: the keys' prefixes group them.
  - A file's error shows in its line at the top of the page, not under
    each row.

## Built (phase 2)
- **Targets:** "Edits go to" buttons, one per file and "this run", under
  the files; the private file is chosen at first. They are made the first
  time the page opens, once the files are known.
- **Enter** edits the selected setting in the filter box: its value in
  the target file, else the value in force. `↑` `↓` go through its
  choices; `Enter` saves; `Escape` cancels and brings the filter back, the
  setting still selected. A switch flips and saves at once. A list or map
  says it is set in the file for now (phase 3).
- **Remove** (`Ctrl`+`Delete`, or the button) takes the setting out of the
  target file, or out of this run.
- **Writing:** `config.Set` and `config.Remove` edit the file's node tree,
  keeping its other keys, order and comments, a `.yml` file as `.yml`. A
  new file starts with a comment pointing at the sample. Every file is
  loaded together with the change before writing; a refused value keeps
  the box open, with the reason.
- **Put to use:** after a write the files are loaded again with this run's
  changes over them, and each setting that differs is applied, as the
  command line applies one; the review reloads once if one needs it.
  `generated`, `fileTypes`, `ai.command`, `ai.environment` and `ai.quick`
  now apply too when they change.
- **The notice** under the list says what was done and the value now, and
  why it may not show: "repository still decides it", or "takes effect on
  the next start" for a setting read only at start. Such a setting can't
  be set for this run.
- **Differs from the plan:**
  - The box's hint can't change after it is made, so while a value is
    edited the notice says what the keys do.
  - Buttons "Set in …" and "Remove from …" beside the notice, for the
    mouse.

## Built (phase 3)
- `Enter` on a list or map opens a YAML box under the page, filled with
  the value as the target file sets it, else as in force, one item a
  line; `[]` or `{}` when empty. `Enter` saves, `Shift`+`Enter` adds a
  line, `Tab` types two spaces, `Escape` cancels. The box is added and
  removed, not hidden, and taken out on the next update since it closes
  from inside its own Enter.
- A list or map can be set for this run too; only the font size and
  `github.detect` can't.
- A typed list or map refuses a field it doesn't know, as a file does;
  before, a misspelt field in an `ai.quick` entry was dropped silently.
- The command line sends lists and maps to the page: "a list: edit it on
  the settings page, Ctrl+,".
- **Differs from the plan:** nothing.

## Revised after use (v6)
- **Editing in a modal.** A click on a setting, or `Enter`, opens a window
  over the page, the window dimmed under it: the key, its comment, what
  every file sets it to, "Save to" (a file or this run), the value, a
  status line, and Save, Remove and Cancel. A switch or a setting with
  choices shows them as buttons (`←` `→`); any other value is typed, a
  list or map as YAML. The target picked is kept for the next edit.
- **Files only (v9).** "Save to" offers the files, not "this run": a save
  takes effect at once when the file decides the setting, so trying a
  value is saving it to the private file. Saving or removing a setting
  drops a value the command line set for the session, so the files
  decide again. The command line still sets values for the session.
- The modal is a widget tree of its own, updated instead of the window
  while open, so nothing under it takes a key or a click. A click outside
  it or `Escape` cancels.
- The modal's buttons keep their names, Save, Remove and Cancel, so they
  keep their size; the target picked says where they act.
- `Tab` indents with two spaces. The widget library moves focus on Tab
  unless told not to; it is told not to in the modal and in the window,
  where the note and send editors mean Tab as a tab too.
- The text cursor shows over any text box in what is on top: the modal,
  the command line, or the window. The UI library owns the cursor: each
  update it goes back to the arrow, and the shape asked for during it is
  set when it draws. So shapes are asked of it every tick, not set on
  the system once; the code view's hand and the panels' resize cursors,
  which were set once and so overwritten, are asked for the same way.
- Every button in the tool has a tooltip saying what it does, shown after
  the mouse rests on it a moment; a "Save to" button names its file and
  whom it is for. `newButton` takes the tooltip, so a new button has one.
- The page lost its "Edits go to" row, its Set and Remove buttons and the
  YAML box under the list; `Ctrl`+`Delete` went with them.
- **The description no longer runs into the row under it.** A container
  lays itself out only when asked, and a text's new label doesn't ask, so
  a description grown by a line kept its old height. The page now asks
  for a new layout whenever a text of it changes.

## Revised after use (v11)
- **File types as rows.** `fileTypes` is edited as rows, not YAML: one per
  pattern in force, with go, json, indentation and lines as buttons, and
  a last row to type a pattern, pick its kind and Add. Typing YAML meant
  knowing the kinds and quoting `*`, which starts an alias in YAML.
  - Files merge file types pattern by pattern, so the rows are the target
    file's, editable with Remove, and the other files' patterns, marked
    "from user". A kind picked on one of those puts the pattern in the
    target file, over it. A file above the target that sets a pattern says
    "repository decides: json".
  - The target's kind shows as picked; an inherited one is lit, not
    picked. Changing "Save to" shows that file's rows, dropping what
    wasn't saved.
  - A bare extension, `.pxlvl`, means `*.pxlvl` in a settings file too;
    the editor writes it out. Given both, the written-out one wins.
  - `Enter` in the pattern box adds; with the box empty it saves. Saving
    with no rows left takes the setting out of the file.

## Design notes
- **Where a value comes from** is found by loading each file alone over
  an empty configuration and noting the keys it sets, walking its node
  tree. The value in force is today's Load, plus this run's changes.
- **The row** reads:
  `context.lines   6   repository   (user: 8, default: 6)   comment…`
  A value from a lower layer that is overridden shows dimmed in the
  brackets.
- **Writing a key:** the node tree is walked by the key's parts, adding
  mapping nodes for missing sections. The new value's node replaces the
  old one, keeping the comment beside it. A file made new starts with a
  comment saying what it is.

- **The key** is `Ctrl`+`,`, the usual settings key in editors: `,` alone
  steps to the previous thread. It is matched by physical key, as Ctrl
  turns off typed characters.

## Open questions
- None.

## Decided
- A private repository file, `.git/goreview/config.yaml`, winning over the
  shared `.goreview.yaml`.
- Edits go to a file chosen once at the top of the page, starting at the
  private one, not asked on every edit.
- One row per setting: value in force, source, overridden values in
  brackets.

## Revision history
- v1 (2026-12-08): draft.
- v2 (2026-12-08): private repository file, edit target chosen once,
  one row per setting; Ctrl+, opens the page.
- v3 (2026-12-08): phase 1 built.
- v4 (2026-12-08): phase 2 built.
- v5 (2026-12-08): phase 3 built.
- v6 (2026-12-08): editing moved into a modal opened by a click or
  Enter; the page lays out again when its texts change.
- v7 (2026-12-08): fixed button names, Tab indents, text cursor.
- v8 (2026-12-08): tooltips on buttons.
- v9 (2026-12-08): "this run" left the modal; a save drops the command line's value.
- v10 (2026-12-08): the page moved from the code's place into a modal
  over the window, 90% of it, a 5% margin on each side; Escape, Ctrl+, or
  a click outside closes it. The help (`?`, F1) uses the same frame.
- v11 (2026-12-09): file types edited as rows of patterns and kinds.
