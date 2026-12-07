# Context menu — Living Spec

## Goal
Right-click anywhere in the code for what fits that spot, most specific
first. A change, the function or block around a line, an identifier, or a
selection. The two most common questions take one click: what does this
change do, and what does this function do. Each opens the Ask AI panel
already answering, so follow-ups work as they do now. The menu also holds
the actions that already have keys (mark reviewed, note, copy, go to
definition, references), so they can be found without knowing the key.

## Non-goals
- Menus elsewhere: the file list, the commit picker, the panes under the
  code.
- Identifiers outside Go. Code units work for every language `scope`
  knows, but identifiers need the Go index.
- Submenus, or menus defined in the configuration beyond quick questions.
- Saving an answer as a note on its own. "Save answer as note" stays a
  button.
- Asking about many things at once (two changes, a whole file).

## Assumptions & constraints
- The menu is drawn by the code view itself, on top of the code, and takes
  the mouse and keys before the code does. ebitenui popups would need the
  view's input to go through ebitenui, which it doesn't: it polls the mouse
  and keys itself.
- The view knows what is under the mouse: line, change, selection,
  identifier (by asking the app). The app knows what can be done (AI,
  navigation). So the view asks the app for the menu's entries and shows
  them, and the entries carry their own actions.
- The Ask AI panel's conversation is about one change today. Asking about
  a function or an identifier needs it to be about any target.

## Affected areas
- `codeview/`: the menu (geometry, drawing, keys, mouse) and the target
  under the mouse.
- `cmd/goreview/`: building the entries; Ask AI about any target.
- `ask/`: prompt context for targets other than changes.
- `scope/`: the unit around one line, with a name, for the menu label.
- `navigate/`: a definition's whole declaration, for explaining an
  identifier.
- `config/`: `ai.quick`, the quick questions.

## Phases
- [x] **Phase 1 — The menu, on changes**: right-click a change for Explain
  this change (asks at once), Ask about this change…, the quick questions,
  Mark reviewed / unreviewed, Note, and Copy as Markdown. Shift+F10 and the
  menu key open it for the change in focus. `ai.quick` in the configuration
  adds questions.
- [x] **Phase 2 — Code units**: right-click any line, in the diff or in a
  file opened by navigation, for Explain `func fetch` and Ask about `func
  fetch`…, about the unit the line is in: a Go declaration, a JSON object,
  an indented block. Ask AI works on any target, not only changes.
- [x] **Phase 3 — Identifiers and selections**: right-click a Go
  identifier for Explain `parseRemote`, which sends its declaration, and
  Go to definition and Find references. With a selection, Explain the
  selection, Ask about it…, and Copy.

## Design notes

### The menu (phase 1)
- `codeview.MenuItem{Label, Hint, Action func(), Separator bool}`. `Hint`
  is a key shown dim on the right (`x`, `c`, `Ctrl+Shift+C`).
- On a right-click the view works out a `Target`: the file, the line index
  under the mouse, the change there (or -1), the pane (split layout), the
  column, and the selection if the click is inside it. It calls
  `OnContextMenu(target) []MenuItem`. No entries means no menu.
- The menu opens at the mouse and flips left or up to stay inside the view.
  It is drawn last, over everything, with the panel background, a border,
  and the font of the code.
- While it is open it has the keys and the mouse: ↑ ↓ move, Enter or a
  click runs an entry, hovering selects. Escape, a right-click or a click
  outside closes it, and that click does nothing else. Scrolling closes it.
  The app's Escape handler asks the view first, so one Escape closes the
  menu and nothing more.
- An entry runs after the menu closes, outside the view's input handling.
  The same as a key does, so entries can open the Ask panel or note editor.
- Keyboard: Shift+F10 and the menu key (`KeyContextMenu`) open it for the
  change in focus, at its first line. With no change in focus they say
  so.

### Entries and their order
- Groups, separated, from the most specific to the most general:
  identifier (phase 3), selection (phase 3), change, code unit (phase 2).
- Change group:
  - **Explain this change**: asks at once. The question: "Explain what
    this change does and why it might have been made. Point out anything
    that looks wrong."
  - **Ask about this change…**: opens the question box, as `a` does.
  - One entry per quick question, asked at once.
  - Mark reviewed (or unreviewed) · Write note (or Edit note) · Copy as
    Markdown.
- Asking at once starts a fresh conversation about the target, the same as
  `a` followed by typing the question.

### Quick questions (phase 1)
- `ai.quick` in either configuration file: a list of `{label, question}`.
  Each becomes an entry in every AI group, labelled `label`.
  ```yaml
  ai:
    quick:
      - label: What could break?
        question: What could this break elsewhere in the repository?
  ```
- The built-in Explain entries are always there. Quick questions add to
  them, never replace them.

### Code units (phase 2)
- `scope.Enclosing(source, kind, line) (first, last, name, ok)`: the
  innermost unit around one line of one side, whole, capped at 400 lines.
  The cap is larger than the context caps, since this is sent to the agent,
  not shown.
  - Go: the innermost declaration (func, method, type, const or var
    group). Function literals don't count, so the named function around
    them is used. Name: `func fetch`, `method (*Worktree) Prepare`, `type
    Pull`.
  - JSON: the innermost object or array. Name: its key path, `scripts.test`.
  - Indentation: the block. Name: its first line, trimmed and cut at 40.
- The line's side decides the source: removed lines use the old file,
  others the new. Files opened by navigation have only one side.
- The menu says `Explain func fetch` and `Ask about func fetch…`. With no
  unit (a top-level line, a `lines` file), there is no unit group.

### Ask about any target (phase 2)
- `ask.Context` gets `Subject`, which says what is asked about: "the
  change", "func fetch in github/fetch.go", "the identifier parseRemote".
  `Change` becomes optional. `Code` is the unit's code, numbered, for a
  unit, and the declaration for an identifier.
- The panel keys its conversation by a target id (`change:<id>`,
  `unit:<path>:<first>`, `identifier:<path>:<line>:<column>`) instead of
  file and change. The same target continues the conversation; another
  starts a fresh one.
- The panel's title names the subject.

### Identifiers (phase 3)
- `navigate.Index.Declaration(location) (code string, name string, ok
  bool)`: the whole declaration a definition is in, from the index's own
  source. That works for the standard library and modules outside the
  repository too. Capped at 400 lines.
- Explain `parseRemote` sends the declaration, where it is (path and
  line), and the line clicked, so the agent knows how it is used there.
- Go to definition and Find references in the menu do what Ctrl+click and
  Ctrl+Shift+click do.

### Selections (phase 3)
- A right-click inside the selection keeps it and adds Explain the
  selection, Ask about it…, and Copy. A right-click outside clears it, as a
  left-click does.

### Built (phase 1)
- `codeview/menu.go`: `MenuItem`, `Target`, the menu's state, geometry,
  drawing and input. `cmd/goreview/menu.go` builds the entries and asks at
  once (`askNow`: a fresh conversation, then the question).
- **A right-click opens it even while a text input has the keys**, such as
  the question box right after Explain. The app takes the keys back for the
  menu. The note editor is the exception: no menu while it is open, so a
  note being written isn't disturbed. Shift+F10 and the menu key still need
  the view to have the keys, as every key does. Not in the plan.
- **Press, drag, release** picks the entry released on, as desktop menus
  do. A plain right-click's release picks nothing: the menu opens under the
  mouse, so the release would otherwise land near an entry. Not in the
  plan.
- **A right-click on a change brings it into focus**, as a left-click
  would, so the header and the keys follow it.
- **`ai.quick`**: a repository's list replaces the user's whole, as
  `ai.command` does. An entry missing its label or question is an error at
  startup.
- **Explain's wording is configurable** (asked for after the phase):
  `ai.explain.change` replaces the question while the label stays "Explain
  this change". It is a group, so phases 2 and 3 add `unit` and
  `identifier` beside it. The built-in question is the default, so a file
  sets only what it changes. Empty is an error.
- **AI answers show as Markdown** (asked for after the phase): the Ask
  panel keeps the conversation as parts (question, answer, notice) and
  renders it again when it changes, at most once per poll, so a streamed
  answer isn't rendered for every piece. A half-arrived code block renders
  as code to the end until it closes. Questions and notices are plain text.
  Copy answer and Save answer as note keep the Markdown as written. The
  style is shared with descriptions (`cmd/goreview/style.go`).
- **Open questions closed as proposed**: Explain sends the unit the view
  keeps, and there is no direct key beyond the menu key and Shift+F10.

### Built (phase 2)
- `scope.Enclosing(source, kind, line, tabWidth)`: Go by `go/parser` (doc
  comments included, partial files still parse), JSON by a bracket scan
  that tracks keys and indices, indentation by the existing finder, uncapped.
  `ask.UnitContext` builds the prompt context: the unit's code from the
  clicked line's side, numbered, cut to 400 lines around that line, and up
  to 5 changes under review that touch it.
- **Names**: `func fetch`, `method (*Worktree) Prepare`, `method (List[T])
  Len`, `type Pull`, `var fields`, `const (…)` for a group. A type in a
  group is its own unit. JSON's top level is `the top-level object`.
- **Order of the menu** (differs from the plan): all AI entries first, the
  change's then the unit's, then the quick questions, then the change's
  actions. The plan grouped by target. Keeping the two Explains together
  puts both common questions at the top.
- **Quick questions appear once** (differs from the plan, which had them in
  every AI group): about the change on a change, else about the unit. Two
  copies of each would double the menu.
- **`ai.explain.unit`** words Explain on a unit, as `change` does for
  changes.
- **The Ask panel is keyed by target** (`change:<path>:<id>`,
  `unit:<path>:<line>:<name>`), not by file and change. Save answer as note
  on a unit says notes belong to changes and points to Copy answer.
- **The prompt for a unit** says what it is about, gives its code ("as it is
  now", or "as it was before the changes" from a removed line), then the
  changes in it. A change's prompt is unchanged.

### Built (phase 3)
- **No `navigate.Index.Declaration`** (differs from the plan): the index
  gives the definition's place, and the declaration around it comes from
  `scope.Enclosing` on the file, read as navigation reads it. That covers
  the standard library and module cache the same way, and needs nothing new
  in `navigate`. When the file is in the review, its review file is used, so
  changes in the declaration go along.
- **The prompt for an identifier** names it, where it is used and that
  line's text, then the declaration as a unit: code, doc comment included,
  and changes in it.
- **On the declaration itself** the identifier's Explain would repeat the
  unit's, so only the unit's shows. Go to definition is left out there too.
  A built-in (`len`, `println`) has Find references only.
- **The index must be built**: until it is, identifiers have no entries,
  rather than entries that say to wait.
- **A selection** is asked about with the context of the change it is in,
  else the unit, plus the selected text. An answer about a selection in a
  change can be saved as that change's note.
- **Groups**: AI entries (selection, identifier, change, unit, then quick
  questions), then Copy selection, Go to definition, Find references, then
  the change's actions.
- **Quick questions** ask about the selection, else the change, else the
  identifier, else the unit. The change comes before the identifier
  (differs from "most specific first"): right-clicking a line of a change
  often lands on a name, and quick questions are usually about the review.
- `ai.explain.identifier` and `ai.explain.selection` word the two new
  Explains.

## Open questions
- None open for phase 2 yet.

## Revision history
- v1 (2026-12-07): draft. Three phases; three open questions.
- v2 (2026-12-07): phase 1: the menu on changes, Shift+F10 and the menu
  key, `ai.quick`. A right-click works while a text input has the keys;
  press-drag-release picks. Open questions closed as proposed.
- v3 (2026-12-07): `ai.explain.change` rewords Explain; AI answers render
  as Markdown.
- v4 (2026-12-07): phase 2: code units in Go, JSON and indented files;
  the Ask panel on any target; `ai.explain.unit`. AI entries grouped at the
  top; quick questions once, about the most specific target.
- v5 (2026-12-07): phase 3: identifiers through the index and `scope`, no
  new `navigate` API; selections with the change or unit around them;
  `ai.explain.identifier` and `.selection`. All phases done.
