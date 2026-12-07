# Multi-line note editor — Living Spec

## Goal
Write notes, replies and review messages over several lines. Shift+Enter
starts a new line, Enter still saves. The editor grows with its text up to
a few lines, then scrolls. A pasted text keeps its line breaks. What is
written shows as written: under the change, in the export, and on GitHub.

## Non-goals
- Rich text, syntax colour, or a Markdown preview while writing.
- Search and replace inside the editor.
- The search row and the AI question: they stay one line, where Enter
  acts at once.
- Changing what Enter does in the other inputs.
- Moving it out of goreview now. It is built to be taken out later (see
  "Made to be shared"), once it has settled in use.
- Characters wider than one column (as in East Asian scripts): a rune is
  one column, a tab runs to the next tab stop.

## Assumptions & constraints
- The fork's `TextInput` is one line: it draws one row, and its caret
  moves only left and right. A `TextArea` only shows text.
- The editor is built in goreview, not in the fork. Reasons:
  - Its text model (caret, selection, wrapping, moves) is plain Go, so it
    can be tested without a window. That is most of the work.
  - Fork changes need a push and a version bump for every fix.
  - The widget part is small: ebitenui takes any type with `GetWidget`,
    `SetLocation`, `PreferredSize`, `Render` and `Update`, plus `Focus` for
    focus.
- Ebiten keys are physical positions, and a typed character arrives a tick
  after its key (see CLAUDE.md). Text comes from `ebiten.AppendInputChars`,
  so other keyboard layouts and composed characters work.
- The clipboard goes through `clip`, as the inputs' shortcuts do now.

## Affected areas
- New package `textedit/`: the text model. New package `textedit/editor/`:
  the widget.
- `cmd/goreview/`: the note editor, the reply editor and the send panel's
  message use it; editorShortcuts' paste stops flattening line breaks there.
- `codeview/`: note rows keep a note's own line breaks and indentation.
- `README.md`: the keys.

## Phases
- [x] **Phase 1 — The text model**: `textedit.Text` holds the text, the
  caret and the selection. Insert, delete, move by character, word, line
  and wrapped row, select by moving with Shift, select all, cut, copy,
  paste, undo and redo. Wrapping to a width in columns, and the caret's row
  and column on screen. Fully tested; nothing visible yet.
- [x] **Phase 2 — The widget, in the note editor**: draws the wrapped text,
  caret and selection, and a placeholder while empty. It takes keys with
  repeat, typed text and the mouse (click, drag, double-click for a word),
  and grows from one line to 6, then scrolls. The note editor uses it for
  change notes, notes on selections and old notes. Enter saves and
  Shift+Enter adds a line; Escape and a click elsewhere act as now.
- [x] **Phase 3 — Everywhere notes are written, and shown whole**: the
  reply editor and the send panel's message use it. Note rows show line
  breaks and leading spaces as written (code in a note stays readable).
  Export and GitHub already keep them; check.

## Design notes

### Made to be shared
- The model (`textedit`) is a candidate for a small repository of its own;
  the widget (`textedit/editor`) for a pull request to ebitenui.
- So `textedit` imports only the standard library, and `textedit/editor`
  only the standard library, ebiten and ebitenui. Neither imports goreview.
  A test checks both.
- Anything goreview decides comes in from outside: the tab width, colours,
  the face, the clipboard (as functions), what Enter does (a callback).
- Before offering the widget upstream: check whether ebitenui has gained
  multi-line input since the fork, and follow its widget conventions
  (options, image and colour structs, focus, events).

### The model (phase 1)
- Text is a string, with the caret and the selection's anchor as byte
  offsets on rune boundaries. Columns count runes, tabs as the view's tab
  width.
- Wrapping breaks at spaces within the width, a word longer than the width
  at the width. Wrapped rows are worked out again on every change; notes
  are short.
- Up and down move by wrapped row, keeping the column the caret was at
  before the first up or down (the goal column).
- Word moves (Ctrl+Left, Ctrl+Right, Ctrl+Backspace, Ctrl+Delete) treat
  letters, digits and `_` as words, spaces as gaps, and other characters as
  words of their own kind: Ctrl+Left skips spaces, then the run of one kind.
- Undo keeps whole edits: typed runs of characters merge into one step
  until the caret moves or a non-character key is pressed. At most 100
  steps.

### Built (phase 1)
- `textedit.Text`: `New`, `SetText`, `SetWidth`, `SetTabWidth`; `Caret`,
  `Selection`, `SelectedText`, `SetCaret` (with extend, for clicks and
  drags), `SelectWord`, `SelectAll`; `Type`, `Paste`, `Cut`, `Backspace`,
  `Delete`, `DeleteWordBack`, `DeleteWordForward`, `Tab`; `Move` with a
  `Motion` and `MoveRows` (Page Up and Down); `Undo`, `Redo`; `Rows`,
  `RowText`, `Position`, `PositionOf`, `OffsetAt` (a click's row and
  column to an offset).
- Copy is `SelectedText`: the clipboard stays with the widget's host.
- Line breaks typed or pasted as "\r\n" or "\r" become "\n".
- A tab in the text is a place to wrap, like a space.
- `TestImportsStayShareable` checks the imports of `textedit` and
  `textedit/widget`.
- **Differs from the plan:** Tab, spaces to the next tab stop, is in the
  model rather than the widget, so it is tested. A typed line break is an
  undo step of its own.

### Keys (phase 2)
- Enter saves; Shift+Enter, and Enter on the numeric keypad with Shift, add
  a line. Escape cancels.
- Left, Right, Up, Down, Home, End (of the row), Ctrl+Home and Ctrl+End (of
  the text), Page Up and Page Down by the shown rows. With Shift they
  select.
- Ctrl+A, Ctrl+C, Ctrl+X, Ctrl+V, Ctrl+Z, Ctrl+Shift+Z and Ctrl+Y.
- Held keys repeat after 400 ms, every 35 ms.

### Size and look (phase 2)
- One line high when empty or short, growing to at most 6 lines, then
  scrolling to keep the caret shown. The editor's row in the layout grows
  with it, so the code view gives up the space.
- The same colours and padding as the inputs now.

### Built (phase 2)
- `textedit/editor.Editor` is an ebitenui widget: `GetWidget`,
  `SetLocation`, `PreferredSize`, `Validate`, `Update`, `Render`, and the
  `Focuser` methods (out of Tab's order: Tab types). Options give the face,
  colours, padding, placeholder, `MaxLines`, tab width, and `Submit`,
  `Copy` and `Paste` callbacks.
- Its key and mouse handling are methods (`Key`, `Press`, `Drag`,
  `Scroll`), which `Update` calls from ebiten's input, so tests drive them
  without a window. Held keys repeat by ticks: after 24, every 2.
- When its height changes it sets `RelayoutRequested`, so the row grows.
- It assumes a monospaced face: a column is the advance of "x".
- The note editor (change notes, notes on selections, old notes) uses it;
  so does the reply editor, which is a note editor. Its label sits at the
  top of the row. The app's editorShortcuts no longer applies to either.
- **Differs from the plan:**
  - The package is `textedit/editor`, not `textedit/widget`, so it doesn't
    clash with ebitenui's `widget`.
  - Replies use it already in phase 2, since the reply editor is a note
    editor. Phase 3 leaves the send panel's message and shown notes.
  - Clicking into the editor focuses it itself: ebitenui's own focus on a
    click needs a field only its widgets can set.

### Shown notes (phase 3)
- Today a note's rows are wrapped by words, so runs of spaces collapse.
  Lines that start with spaces keep them, and a line is wrapped at the
  width only, so a pasted snippet keeps its shape.

### Built (phase 3)
- The send panel's message is the editor (`app.newTextEditor`, split out
  of `newNoteEditor`): Enter sends, Shift+Enter starts a line.
- The review kind steps with Ctrl+↑ ↓, not ↑ ↓, which now move in the
  message. The placeholder says so.
- `codeview.Wrap` keeps a line's leading spaces and the spaces inside it,
  expands tabs to the view's tab width, breaks at the last space that fits
  (dropping it, and never inside the indentation) or mid-word, and starts a
  wrapped row at its text. Notes, notes on selections, old notes and thread
  and check bodies all go through it, so they gain a `tabWidth` parameter.
- Export and sending keep a note as written; they trim only to tell an
  empty note. In exported Markdown the note is quoted line by line, so a
  reader shows its indentation only inside a code fence.
- **Differs from the plan:**
  - The editor's own wrapping wasn't reused: it keeps the space at a
    break, as an editor must, so a break could start a row with a space.
  - The kind keys moved to Ctrl+↑ ↓.

## Open questions
- 6 lines before scrolling, as a setting later if wanted.

## Revision history
- v1 (2026-12-07): draft. Built in goreview, not the fork; three phases:
  the model, the widget in the note editor, then replies, the review
  message and notes shown as written.
- v2 (2026-12-07): decided: Enter saves, Shift+Enter adds a line; 6 lines;
  Tab inserts spaces to the next tab stop. Built to be shared later: the
  model only uses the standard library, the widget only ebiten and
  ebitenui.
- v3 (2026-12-07): phase 1 built.
- v4 (2026-12-07): phase 2 built; the reply editor uses it too.
- v5 (2026-12-07): phase 3 built: the review message in the editor, notes
  shown as written.
