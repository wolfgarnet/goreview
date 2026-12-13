# coreframe for a game's editor — Living Spec

## Goal
A game's configuration editor moves onto coreframe. The editor runs in
a window of its own, on `coreframe.Window`, and uses the framework's
parts: the status bar, notices, Escape, blocks, the help page, details,
tables and charts, and the command line once the framework has it. In
return the framework takes the editor's generic parts that every app can
use: an editable property grid with layers and comparison, a crash guard,
an automatic UI scale, save and undo as actions, and its dialogs.

The editor is the framework's third app, after goreview and the payroll
monitor (see docs/window-framework/spec.md, "Second app"). Its host is
generic already: a window with a menu, tabs, a left pane and a work area,
into which about eighteen editor tabs plug. That makes it a good test of
the framework, and its best parts a good source for it.

## Non-goals
- Moving the editor's game-specific parts: its canvas and camera, map
  painting, tool palette, sprite preview, tile grid, mod layers, and its
  graph view (until a second app wants a graph).
- Rewriting the editor at once. It moves in steps, each leaving it
  working as before.
- Hosting the editor inside the game's own window. The editor gets a
  window of its own; a game that offers it launches that window.
- Changing goreview's behaviour, beyond what it gains from the new parts
  (settings on the property grid, the crash guard, the UI scale).

## Assumptions & constraints
- coreframe imports nothing of goreview's. Outside the standard library
  it needs ebiten, the ebitenui fork, go-text, the clipboard library, and
  `golang.org/x/image` and `x/exp`; none of goreview's own (chroma,
  `x/tools`).
- Both apps pin the same branch of the ebitenui fork, the editor at an
  older commit. The editor moves to the framework's commit before it
  runs on the framework. A dependency's `replace` is not used by those
  who import it, so each app keeps its own `replace` of the fork.
- The editor draws with a proportional font at a density-aware UI scale.
  coreframe ships Go Mono only, and some parts measure text by the width
  of "x" (`detail`, `textedit` so far).
- The editor reads input through an input library and a modal capture of
  its own; coreframe reads keys directly, and the top overlay open takes
  them all.
- The editor has its own window entry point today: an ebiten game that
  wraps the editor host. That wrapper is where the framework goes in.
- The framework stays free of the apps' types: apps give data, the
  framework gives views and behaviour (window-framework, decision 7).
- No app is named in the framework's code or docs.

## Phases
Each phase is a commit here; the editor's side of it, where there is
one, is its own work in its repository. Phase 3 is a gate, as the
second app's was.

1. **A module of its own.** coreframe gets a `go.mod` of its own and a
   new name, **appframe**: module
   `github.com/wolfgarnet/goreview/appframe`, its folder and root package
   renamed, every import changed with it. goreview requires it through a
   `replace` to `./appframe`, so the two still change together in one
   commit. `GUIDE.md` says how an app pins it (by commit, as the fork
   is pinned) and what an app already pinning goreview must change. The
   framework's tests run on their own: `cd appframe && go test ./...`.
2. **Faces of the app's choosing.** The kit carries the faces an app
   draws with: a text face, and a monospaced one for code and columns.
   Go Mono stays the default for both, so goreview is unchanged. Every
   part measures the text it draws rather than "x"; the text editor and
   aligned columns keep the monospaced face. `fonts.Missing` checks any
   face's source.
3. **The editor runs on the window — gate.** The editor's entry point
   runs it in `coreframe.Window`: its UI as the window's, its update as
   `OnUpdate`, its keys through `TakesKeys` and the window's Escape. It
   looks and acts as before. Its side: moving to the framework's ebitenui
   commit, and one rule for who owns a key (see Design notes). Then a
   "Third app" section in this spec lists what the editor needs next,
   and phases 4–8 are trimmed to fit and confirmed.
4. **Crash guard and UI scale.** The window recovers a panic in the
   app's update or draw: it shows a crash screen with where to find the
   report, and writes the report (stacks, build, recent log lines the
   app hands it). The UI scale follows the monitor unless the app sets
   one, and the window opens at a size that reads well. goreview gets
   both.
5. **The command line.** Window-framework phase 10, resumed and shaped
   by both apps: providers the app registers (actions, records, fields,
   files), each with its own sections, fuzzy matching and recent entries;
   picking modes as goreview's "Move to group…" uses. The editor finds
   any record or field across its tabs from one box.
6. **The property grid.** An editable sheet of typed rows, non-modal,
   beside `detail` (read-only) and `form` (modal):
   - rows of a kind (text, number, duration, choice, yes/no, list,
     colour, suggestion), each checked as typed and when done;
   - sections that fold, a help line for the row under the pointer, a
     box that finds a row, and an unsaved mark on a row edited;
   - layers: a row left unset shows what it falls back to and where
     from, with Override and Reset;
   - comparison: two records side by side, rows paired by key, the
     ones that differ marked.
   goreview's settings page and setting modal move onto it, with its
   layers (user, repository, private, this run); this is window-framework
   phase 11's settings, reshaped.
7. **Save, undo and dialogs.** Save, undo and redo as actions with their
   usual keys, run on what is on show and said to be impossible when it
   can't; a yes/no confirm; a file chooser, which the export dialog uses
   too.
8. **Smaller parts, as asked.** Panels that float, fold into a dock and
   are remembered between runs, only when an app asks for it. The easy
   ones were built ahead, in phase 0.

Built ahead of the phases, before the module split:

0. **Easy parts.** ✅ A dropdown (`dropdown`): a button reading
   "Side: Any ▼" that opens its choices beneath it, or above where more
   fit, by keys, typing and mouse; one popup registered on the window
   shows whichever is open. A segmented switch (`widgets.Segmented`) for
   two to four choices seen at once. The colour picker moves from
   goreview into the framework (`widgets.ColourPicker`) and offers the
   colours in use as swatches beside the palette's; goreview's theme
   editor passes it the colours of its rows.

## Design notes
- **Module path.** The rename to appframe changes every import, so it
  rides with the split: apps change their pin and their imports once.
  The guide says what an app pinning goreview for the framework changes.
- **Who owns a key.** While a coreframe overlay is open it has every
  key; the app's input library must not act then. The app asks the
  window (`TopOverlay`, `TakesKeys`) before its own bindings run, and
  registers its text fields as key takers. The editor's own modal
  windows stay its own until phase 7 replaces them with the framework's.
- **Faces.** A proportional face changes what lines up by spaces: the
  overview's columns, the help page's keys. Parts that align columns
  keep the monospaced face or draw each column at its own x.
- **The crash report's contents** stay the app's: the framework gives
  the screen, the recovery and a place to write, the app adds its build
  stamp and log lines.
- **Recent entries** keep reading goreview's present store format when
  the command line moves (window-framework, phase 10 note).
- **The property grid's layers** generalise goreview's settings files:
  the framework knows layers by name and order, the app reads and writes
  them.

## Open questions
1. **A proportional font built in?** Ship one family (with its licence)
   so apps get a good text face for nothing, or leave the text face to
   each app with Go Mono as the default?
2. **Versions.** Pin the module by commit only, as the fork is, or tag
   it (`coreframe/v0.x.y`) once both other apps depend on it?
3. **The payroll app's pin.** It moves to the new module in its own
   time; does phase 1 wait for it, or does the guide's note do?
4. **UI scale.** The editor scales in UI units at the monitor's
   density; coreframe has one `Scale`. Is one number enough, or does the
   window need the device factor apart from the app's choice?

## Decisions
- The editor runs in a window of its own, built on `coreframe.Window`,
  not inside the game's window.
- The framework takes the editor's generic parts; game-specific parts
  stay with the game.
- The module is named **appframe** (phase 1): the frame an app is built
  on, read as `appframe.Window`; no local is called that.
- A gate after phase 3: the phases after it are trimmed to what the
  editor then asks for.

## Revision history
- v1 (2026-12-12): goal, phases and design, from a review of the
  editor's host and tabs.
- v2 (2026-12-13): the module is named appframe, renamed in phase 1.
- v3 (2026-12-13): the easy parts of phase 8 built ahead, as phase 0:
  dropdown, segmented switch, colours in use in the colour picker.
