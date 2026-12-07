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
- New package `textedit/`: the text model. New package `textedit/widget/`:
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
- [ ] **Phase 2 — The widget, in the note editor**: draws the wrapped text,
  caret and selection, and a placeholder while empty. It takes keys with
  repeat, typed text and the mouse (click, drag, double-click for a word),
  and grows from one line to 6, then scrolls. The note editor uses it for
  change notes, notes on selections and old notes. Enter saves and
  Shift+Enter adds a line; Escape and a click elsewhere act as now.
- [ ] **Phase 3 — Everywhere notes are written, and shown whole**: the
  reply editor and the send panel's message use it. Note rows show line
  breaks and leading spaces as written (code in a note stays readable).
  Export and GitHub already keep them; check.

## Design notes

### Made to be shared
- The model (`textedit`) is a candidate for a small repository of its own;
  the widget (`textedit/widget`) for a pull request to ebitenui.
- So `textedit` imports only the standard library, and `textedit/widget`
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

### Shown notes (phase 3)
- Today a note's rows are wrapped by words, so runs of spaces collapse.
  Lines that start with spaces keep them, and a line is wrapped at the
  width only, so a pasted snippet keeps its shape.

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
