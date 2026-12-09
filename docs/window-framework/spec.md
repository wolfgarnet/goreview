# Window framework — Living Spec

## Goal
Split goreview in two: a **window framework** that other desktop tools
can be built on, and **goreview** on top of it. For now the framework is
a folder of packages in this repository that imports nothing of
goreview's. A module of its own can come later. It is named
`coreframe`; see Decisions 1.

The framework gives an app, out of the box:

- A window: HiDPI scale, the Go Mono faces and their styles, the
  theme's effect over what is drawn, a double Escape or Ctrl+Q to quit.
- Overlays: pages and modals drawn over the window, each its own
  widget tree, kept on a stack. The top one takes the keys.
- Escape handled in a fixed order that the app sets.
- Background work: polls run each tick, plus one way to block the window
  while work runs, with cancelling made explicit.
- Notices and problems: their state and timing. The app decides where
  they are drawn.
- Commands: actions with a name and a key, a command line (Shift
  Shift) that finds them, and a help page that lists their keys.
- Settings: a struct of the app's, read from layered YAML files, a
  settings page and modal to change them, the sample's comments, and a
  theme picked by name.
- Themes: chrome colours and roles, palettes and expressions, OKLCH,
  effects, a dark and a light chrome theme. All of it works on the
  app's own theme type, which embeds the framework's.
- Widgets in the house style: lists, sliders, buttons, tooltips, the
  text cursor, a side column of fixed width, `fixedHeight`.
- Leaf helpers: files written whole, the clipboard, fuzzy matching,
  Markdown to BBCode.

## Non-goals
- A separate module or repository. Later, once a second app uses it.
- A general GUI toolkit. The framework is the house style and the
  plumbing goreview already has, not a replacement for ebitenui.
- Changing what goreview does or looks like. Where a phase changes
  behaviour, the spec says so and why (see Visible changes).
- A stack for the panels inside the window. Ask, discussion, send,
  references, search, the note editor and reply are widgets in the one
  grid and can be open together. They stay goreview's.
- The code view. It knows diffs, changes and checks; it stays
  goreview's.
- Syntax highlighting. It stays goreview's until a second app wants it.
- The theme editor, until a second app needs one (see Later).

## Assumptions & constraints
- Same module, `github.com/wolfgarnet/goreview/coreframe/...`. Nothing
  under `coreframe/` imports a goreview package; a test enforces it.
- The ebitenui fork stays the one dependency for widgets.
- Tests move with their code and keep passing at every phase.
- The project-wide conventions in CLAUDE.md apply to `coreframe/` too.
- Theme and settings files keep working unchanged.

## What goes where
From a read of the code as of 696f19f.

| Today | Framework | goreview |
|---|---|---|
| `atomicfile/`, `clip/`, `palette/`, `markdown/` | moved whole | — |
| `themes/` | chrome colours and roles, expressions, OKLCH, picker, effects, `Style`, the reflection walks, dark and light chrome | review and syntax colours, the four built-in themes |
| `codeview/faces.go` | Go Mono faces by `Style` | — |
| `config/` | layers by app name, YAML rewrite (`Set`, `Remove`), keys by reflection, sample comments, theme by name (`ThemeNamed`, `AddTheme`, `SaveTheme`) | `Config` and its fields, its defaults and checks, the repository and private layers (git) |
| `cmd/goreview/` effects, modal, tooltip, cursor, block, creature, style | moved | — |
| `cmd/goreview/` `newList`, `sliderParams`, buttons, `sideWidth`, `fixedHeight`, key helpers | moved | — |
| `cmd/goreview/` `Update`, `Draw` | the loop, the overlay stack, polls | its overlays, its polls |
| `cmd/goreview/` `handleEscape` | runs the handlers in order, then quits | the handlers, in today's order |
| `cmd/goreview/` command line, help page | the box, the matching, the recent list, the page | its actions, key sections and extra sources |
| `cmd/goreview/` settings page, modal, command-line editing | generic over the app's struct | which keys are fixed, choices for some, applying a change |
| `cmd/goreview/` theme editor | — (see Later) | stays |
| `codeview/` notice and problem | their state and timing | the code view draws them in its footer, as today |
| everything else | — | stays |

## Phases
Each phase leaves goreview building and passing. The reviewer sees no
change unless the phase says so.

### Phase 1 — Leaves
Move `atomicfile`, `clip`, `palette` and `markdown` under `coreframe/`.
Renames and import paths only. Add the test that nothing under `coreframe/`
imports goreview.

### Phase 2 — Theme split
`coreframe/look` gets the chrome as a `Theme` struct. goreview's
`themes.Theme` embeds it and adds the review and syntax colours.

This phase is the split only. The built-ins stay Go literals.

- **Pin first.** Before anything moves, add a test that records
  `ColourNames()` and every built-in theme's colours by name. The pin
  is today's names plus the four new roles (below), listed explicitly.
  The split must leave every old name and every old colour exactly as
  it was.
- **Walks see embedded fields.** `ColourNames`, `Colour`, `set`,
  `Live` and `config.AddTheme` use `reflect.VisibleFields`. With
  `NumField` they would skip the chrome colours, with no error.
- **Generic over the app's theme.** `Make`, the expression resolver
  and the walks take the app's type as a type parameter. Go can't
  constrain a type to embed a struct, so `*look.Theme` gets a
  method, `Chrome() *look.Theme`. Through embedding, the app's
  pointer type has that method too. The constraint is
  `interface{ *T; Chrome() *look.Theme }`. This shapes every
  signature in phases 2 and 6. Expressions cross the boundary: an app
  colour can be `mix(background, …)`, and a chrome role can point at an
  app colour.
- **A hook for app fields that aren't colours.** `Live` treats `Syntax`
  (a map) and `Groups` (a list) on their own. The app gives a function
  for its own map and list fields.
- **Roles for chrome that borrows review colours.** The footer uses
  `RemovedMarker` and `Fresh`, the help page `Fresh`, Markdown links
  and the command line `Note`. The framework gets its own roles: `notice`,
  `problem`, `link` and `highlight`. When a theme leaves a role out, it
  gets a default expression that the app supplies. goreview's defaults
  are `fresh`, `removedMarker`, `note` and `fresh`, so no theme file
  changes and no colour moves.
  - `AddTheme` writes every name as a resolved hex value. It leaves out
    a role that is still at its default expression, so a saved theme's
    `notice` keeps following `fresh` instead of freezing at today's
    value.
  - `goreview.sample.yaml` lists the four roles, so `sample_test`
    passes.
- **Built-ins as nested literals.** The four built-in themes become
  `Theme{Theme: look.Theme{…}, …}`. The change is large but
  mechanical: gofmt lays it out and the pin test proves it. The theme
  editor reads `themes.Builtin` and keeps working unchanged.
- **The framework's own dark and light.** The framework ships dark and
  light chrome themes as Go values, so an app with no theme of its own
  has both. goreview's built-ins don't use them; each sets its chrome
  in full, as today.

### Phase 3 — Widgets and faces
Move the house-style widgets and helpers:
- List and slider styles, and buttons.
- The tooltip, the text cursor and the modal over the window.
- `sideWidth` and `fixedHeight`.
- `controlKeyPressed` and `typedCharacter`.
- The Go Mono faces and `Style` (`codeview/faces.go`).

They take the framework's theme and a scale instead of `*app`.

The example app starts here: `coreframe/example/` opens a window with a
list and a button in the house style. A test builds it; it is never run.
`Window` doesn't exist until phase 4b, so the example has its own small
`ebiten.Game` for now, and 4b replaces it. The example grows with each
phase after this one.

### Gate — what does the second app need?
**Work stops here until the second app makes it relevant.** Phases 1–3
pay off whatever the second app is. Phases 4–6 build an API, and that
API should have a real second user in view.

To pass the gate:
- add a "Second app" section to this spec, listing what that app needs
  from the framework: overlays, commands, settings, themes, code;
- have the list confirmed;
- drop or defer the phases it doesn't need.

Phases 4a–6 below are the plan as it stands. They are not scheduled.

### Phase 4a — Reshape in place
Inside `cmd/goreview`, with nothing moved yet:

- **Overlays as layers.** The settings page, theme editor, setting
  modal, help page, command line and blocked screen each implement
  `Update`, `Draw` and `Open`. A stack replaces `Update`'s `if` and
  `switch`. Modal overlays let polls run but no other input.
- **Escape as ordered handlers.** The app registers handlers in a fixed
  order. Each one says whether it took the press. The first to take it
  ends the press. If none does, the double-press quit runs. The order
  is today's, item for item: the view's menu, note editor, reply,
  search, a running question (stopped, not closed), a running grouping,
  the AI panel, pull list, send, description, discussion, references,
  search highlights, the selection. Order is set by priority, not by
  what opened last.
- **Takes keys.** One question, asked of the overlays and of the app's
  typing panels, replaces `typing` and the `…HasKeys` calls.
- **One poll registry.** A poll is a function the app registers. It
  runs once a tick on the UI goroutine and takes whatever a goroutine
  has finished. The polls run in the order registered, which is
  today's order. Every poll runs every tick in every state (see Polls
  under Design notes, and Visible changes).
- **One blocking API.** `block`, `blockWhile` and `runBlocked` become
  `Block(message, options)`, which returns a handle. The options are
  `Cancel` (a function, or nil for work that can't be cancelled),
  `Aside` and `Detail`. The `cancelFetch` fallback in plain `block`
  becomes an explicit `Cancel` passed by the pull request code.
  Ending a block takes its handle. Today `unblock` clears whatever
  block is up, so a poll could end a block it didn't start.
- **What happens while blocked is defined.** Today it is safe only by
  luck. With polls running in every state, a poll can start a fetch
  (`fetchPull` blocks) under another block.
  - **The blocked screen is pinned on top**, above the overlay stack
    rather than on it. An overlay opened while blocked goes on the
    stack under it and shows once the block ends.
  - **A second `Block` waits in line.** Its work starts at once; only
    its screen waits. The window stays blocked while any block is up.
    The screen shows the oldest block, and Escape and Enter act on that
    one. When it ends, the next one shows. Refusing the second block
    ("Still busy", as `runBlocked` does today) would drop a fetch a
    poll started, with no one there to try again. `runBlocked` keeps
    "Still busy" for a second send, which only the reviewer can start.
- **Notices and problems.** A small type owns the notice, the problem
  and their timing. The code view reads it and draws its footer where
  and how it does today, with its key help and indexing status. The 100
  `view.Notify` and `view.SetProblem` calls point at the new type.
  "Problem until the next check saves" stays goreview's logic.

The reviewer should see no change, apart from the polls.

### Phase 4b — Move
Move what 4a shaped into `coreframe/`: the loop, overlay stack, Escape
handlers, poll registry, blocking work, creature, effects and notices.
Renames and import paths only. The example app gets an overlay and a
blocking task.

### Phase 5 — Commands
Actions (`Name`, `Key`, `Run`) move from `codeview` to the framework. The
command line's box, scoring and recent list, and the help page, become
the framework's; goreview gives them its actions, sections and extra
sources (files, symbols, settings). The example app gets a command.

### Phase 6 — Settings
Requires phase 5: a setting is edited through the command line
(`settingEntries` returns command-line entries).

- `coreframe/settings`: `Load[T]`, `Get`, `With`, `Set`, `Remove`,
  comments from the sample, all generic over the app's struct.
- **Layers by app name.** The framework gives the user layer,
  `<config dir>/<app name>/config`. The app adds its own layers:
  goreview adds the repository and private layers, which it finds
  through git.
- **Theme by name.** `ThemeNamed`, making a theme from settings,
  `AddTheme` and `SaveTheme` move into the framework, generic over the
  theme type, so no app writes them again.
- **Two hooks:** one to apply a changed setting (`useSettings` today)
  and one to give a key's choices (`agentChoices` today).
- The settings page and modal move and work on any struct.
- The example app gets a setting.

## Built
### Phase 1 — Leaves (done)
- `atomicfile`, `clip`, `palette` and `markdown` moved under
  `coreframe/` with `git mv`. Importers changed their import paths only.
- `coreframe/doc.go` holds the package comment.
- `coreframe/standalone_test.go` parses every Go file under
  `coreframe/` and fails on an import of the module outside
  `coreframe/`. Checking direct imports is enough, because nothing
  outside can be reached except through one. A probe file importing
  `review` from `coreframe/clip` made it fail, as it should.
- `cmd/goreview/theme_test.go` scanned `../../markdown` for hard-coded
  colours; it now scans `../../coreframe/markdown`.
- The layout in CLAUDE.md lists the new folders.

### Phase 2 — Theme split (done)
- **Pinned first.** `themes/pin_test.go` and `themes/testdata/pinned.json`
  were written from the code before anything moved. The JSON holds the 65
  old names, and every colour, group, fade, effect and style of the four
  built-ins. After the split, each old name gives the same colour, and
  the only new names are the roles, each equal to the colour it follows.
- **`coreframe/look`**:
  - The window's `Theme`: 30 chrome colours, 7 roles, `Palette` and
    `Effect`.
  - `Chrome()` and the `Themed[T]` constraint.
  - `ColourNames[T]`, `ColourOf`, `Make`, `Live`, `WithRoles` and
    `FollowsDefault`, all walking `reflect.VisibleFields`.
  - Moved from `themes/` with `git mv`: expressions, OKLab, the picker
    and effects.
  - `Style`, `ParseStyle` and `FormatStyle`.
  - Its own `Dark` and `Light`.
  - Hooks an app's theme implements: `Extended` and `ExtendedSetter`
    (colours that aren't fields, such as goreview's code colours),
    `Roled` (role defaults) and `LiveRest` (what `Live` leaves to the
    app).
- **`themes.Theme`** embeds `look.Theme` and keeps the review and code
  colours, `Groups`, `Fade` and `Styles`. Its `Make` hands the colours to
  `look.Make` and does the rest itself: the code colours' map, the
  groups' list, styles and fade. The four built-ins are nested literals
  wrapped in `look.WithRoles`.
- **Roles in use:**
  - The footer draws in `problem` and `notice`.
  - The help page draws in `highlight`.
  - Markdown links use `link`.
  - The command line draws matched letters in `matchText` and its box in
    `border`.
  - The blocked box and the side column's grips use `border`.
  - Tooltips use `tooltipBackground` and `border`.
- **Saving and the sample:** `AddTheme` leaves out a role still at its
  default. `goreview.sample.yaml` lists the roles and what each follows.
- **Tests:** the generic tests moved to `look`, and a new `app_test.go`
  covers an app's theme through embedding. The check for hard-coded
  colours now covers `coreframe/look` too.

Differences from the plan:
- **The package is `look`, not `theme`.** goreview already uses `theme`
  as a local name in 93 places, and a package of that name would be
  shadowed there.
- **Seven roles, not four.** The added three are `matchText` (the
  command line's matched letters were `note`, which isn't a link),
  `border` (tooltips, the blocked box, the command line and the grips
  used `tickChecked`) and `tooltipBackground` (tooltips used
  `foldBackground`).
- **`Make` returns an `Evaluate`** beside the theme. The app uses it to
  work out its own lists (goreview's groups) with the source's names. An
  unknown name is `look.ErrNoSuchColour`; goreview adds its hint about
  the sample.
- **The order of `ColourNames` changed.** It is now the chrome first,
  then goreview's colours, then the code kinds. `AddTheme` writes a copy
  in this order, and the pin test compares names as a set.
- **The code view's right-click menu still uses `tickChecked`.** It is
  goreview's, not chrome.

### Phase 3 — Widgets and faces (done)
- **`coreframe/widgets`:**
  - `Kit` holds a `*look.Theme` and the scale, and makes `List`,
    `SliderParams`, `ToggleImage`, `ChoiceImage`, `Tooltip` and
    `WindowModal`. goreview's app holds one in `app.kit`, made in
    `startTheme` from its live theme.
  - Also moved: `ButtonImage`, `MarginLayout`, `ModalRect`,
    `ModalMargin`, `WrapWords`, `TextBoxAt`, `EntryPadding`.
  - `FixedHeight` (with `NewResizable`) and `SideWidth` (with
    `NewSideWidth`). `FixedHeight.Height` is exported, since goreview
    sets it.
- **`coreframe/keys`:** `ControlPressed` and `Typed`.
- **`coreframe/fonts`:** Go Mono in its four styles, read once.
  `codeview/faces.go` keeps only the view's cache, and main takes its
  plain face from there.
- **`coreframe/textedit`:** moved whole with `git mv`.
- **`coreframe/example`:** its own small `ebiten.Game`, with a list in a
  `SideWidth` column, a button with a tooltip, and a count. A test builds
  it on the dark and the light theme and presses the button, without
  opening a window. Phase 4b replaces its game with `Window`.
- **Tests moved with their code:** `WrapWords` and `gripSize` to
  `widgets`. New tests: the fonts, and the example.

Differences from the plan:
- **`textedit` moved too.** `TextBoxAt` recognises its editor widget,
  and the package was already written to be taken out: its own test kept
  it free of goreview. Moving it was simpler than a hook to name the
  editor.
- **Faces are a package of their own, `fonts`, not part of `widgets`.**
  The code view uses them, and it has no other need of the widgets.
- **The example shows its count in a text, not on the button.** A
  button's label isn't there until the button is first laid out.

## Visible changes
- **Phase 4a, polls.** An index, discussion, detection or viewed result
  can now land while the window is blocked, under the blocked screen.
  Today it waits until the block ends. To check: block on a fetch while
  indexing, and see that the window is right when the block ends.

## Design notes
- **Overlays stack; panels don't.** Overlays are their own widget trees
  (`newWindowModal`) drawn over the window, and one opens on another.
  Panels share the window's grid, can be open together, and Escape
  closes them by priority. Putting panels on a stack would change which
  one Escape closes.
- **Polls.** Background work in goreview runs on goroutines and hands
  its result over a channel. Each tick, a poll on the UI goroutine does
  a non-blocking receive and applies the result. There are seven:

  | Poll | Takes | Then |
  |---|---|---|
  | `pollIndex` | the Go index | sets the footer status; navigation works |
  | `pollPull` | a fetched pull request | ends the fetch's block, swaps the review in |
  | `pollDiscussion` | threads, reviews, checks | fills the banner and the discussion panel |
  | `pollDetect` | the branch's pull request | starts using it |
  | `pollViewed` | a "viewed" mark sent to GitHub | sends the next one |
  | `pollGroups` | the agent's grouping events | fills the groups; ends grouping's block. Also fits the summary to the width each tick |
  | `pollWork` | a send or reply that finished | ends its block, runs `done` |

  `Update` calls them in three lists:
  - **Blocked:** pull, groups and work, the three whose result ends a
    block. Without them the window would stay blocked.
  - **An overlay or the command line open:** all but work.
  - **Normal:** all but work.

  The lists differ for two reasons, and neither needs to survive:
  - `pollWork` is missing outside the blocked state because work always
    blocks (`runBlocked`) and only `pollWork` ends that block. Outside a
    block there is never work to take, so running it there does
    nothing.
  - The other four were left out while blocked because nothing needed
    them there. Their results wait in the channel until the block ends,
    so nothing is lost either way.

  Running all seven always gives one list and no state rule. The cost is
  the one visible change: an index, discussion, detection or viewed
  result can land under the blocked screen. All four only update
  state, the banner or a panel. None of them blocks or unblocks, so the
  block itself is safe. Handles make that safety a rule rather than
  luck: a poll can end only its own block.

  A "runs while blocked" flag would keep today's exact behaviour: pull,
  groups and work would set it. It was dropped. Every poll author would
  have to think about it, and forgetting it on a poll that ends a block
  leaves the window blocked for good. That bug is worse than the one
  the flag prevents.
- **App, not god-object.** Today `app` holds about 70 fields and every
  panel is a method on it. The framework owns the window, overlays, Escape,
  polls, notices, theme and settings. goreview's panels hold the
  window and their own state.
- **Generic over the app's types.** Themes (phase 2) and settings
  (phase 6) both work on the app's struct, by reflection over visible
  fields, with the type as a type parameter.
- **Moves and reshapes in separate phases.** Phases 1, 3 and 4b are
  moves. Phases 2, 4a, 5 and 6 reshape. Reshaping 4a in place means the
  API comes from goreview's real code, not a guess.
- **The example app keeps the framework honest.** It grows each phase, from
  phase 3 on, so a missing piece shows while that phase is still open.

## Later
- **Built-ins as configured defaults.** Dark, light, retro and salary
  become theme entries in a defaults settings layer, which settings can
  modify or remove. This is a new feature, not part of the split, and
  it brings a behaviour change in theme files. It gets a spec of its
  own (`docs/configured-themes/spec.md`) and is scheduled on its own
  merits, before or after the gate. Things that spec has to settle,
  found in review:
  - **Palette.** The built-ins are hex literals with no palette, so
    changing `themes.dark.palette.ink` would change nothing. They need
    rewriting as palette expressions, which is design work; the pin
    test guards the result.
  - **A root for bases.** `makeTheme` starts every chain at a built-in
    Go literal, and an empty base means `themes.Names[0]`. With YAML
    built-ins, what does a chain start from, and what does `base: ""`
    mean once dark is removed? It also needs a rule for removing a
    theme that another theme uses as its base.
  - **Merge by key is new code.** When YAML decodes into an existing map
    of structs, an entry of the same name replaces the old one. Themes,
    and their `Palette` and `Colours` maps, need a merge written by
    hand.
  - **A check goes.** `validateThemes` refuses a theme named like a
    built-in. Modifying dark by name means removing that check.
  - **Two sources of defaults.** Other settings' defaults come from
    `config.Default()` in Go. Say whether the defaults layer holds
    themes only, and how the settings page's source and overridden
    columns show it.
  - **The theme editor** reads `themes.Builtin` and changes with it.
  - **Removing a theme:** `null`, a warning when the picked theme is
    gone, and a fallback that can't be removed for when none is left.
- **Theme editor.** About 1,400 lines, bound to goreview's colours.
  Once themes and settings are generic, it could split the same way:
  the framework gets the page, rows, picker and saving, and the app gives
  its rows. A phase of its own, if the second app wants it.
- **Syntax highlighting.** If the second app shows code, `syntax/` and
  its colours move into the framework.
- **A module of its own**, once a second app uses the framework.

## Open questions
None. What the second app needs is for the gate to settle, when it
becomes relevant.

## Decisions
1. **Name: `coreframe`.** It doesn't shadow ebiten's `frame` locals,
   and it reads clearly: `coreframe.Window`, `coreframe/look`.
2. **Roles default to app expressions** (phase 2), rather than the
   framework taking over goreview's colour names.
3. **Built-ins as configured defaults** that settings can modify or
   remove: dark, light, retro and salary. This is kept as a goal, but
   moved out of phase 2 into a spec of its own (see Later). Phase 2 is
   the split alone.
4. **A firm gate before phase 4a.** Phase 4a does not start until a
   "Second app" section in this spec lists what that app needs
   (overlays, commands, settings, themes, code) and the list is
   confirmed. The phases are then trimmed to fit. Until the second app
   is relevant, the work stops after phase 3.
5. **Polls run in every state** (phase 4a), with no "runs while
   blocked" flag. See Polls under Design notes.

## Revision history
- 2026-12-09: First draft, from a read of the code.
- 2026-12-09: Suggested answers to the open questions.
- 2026-12-09: After review.
  - Overlays stack, but in-window panels don't. Escape runs ordered
    handlers that the app registers.
  - Phase 4 split into 4a (reshape in place) and 4b (move). A firm gate
    before phase 4.
  - Phase 2 is generic over the app's theme type, walks visible fields,
    pins the colour names, and adds chrome roles with defaults from the
    app.
  - The footer stays in the code view; the framework owns notices and
    problems.
  - One blocking API with explicit cancel. The poll change is noted as
    visible.
  - Settings get layers by app name and theme by name; phase 6
    requires phase 5.
  - The faces move in phase 3. The example app grows from phase 3 on.
  - The theme editor moves to Later.
  - The name and the other unconfirmed answers are open questions again.
- 2026-12-09: Named `coreframe`. Dark and light are configured defaults
  that can be modified or removed. Theme roles default to app
  expressions. Polls are explained, and blocks get handles.
- 2026-12-09: Retro and salary are configured defaults too. The gate
  before phase 4a is firm.
- 2026-12-09: The "runs while blocked" flag is dropped; polls run in
  every state. Work waits at the gate after phase 3 until the second
  app is relevant. No questions are open.
- 2026-12-09: Second review.
  - Phase 2 is the split alone, with nested literals. Configured
    built-ins move to Later, with the problems the review found.
  - The pin test covers the old names plus the four roles. `AddTheme`
    leaves out roles still at their default.
  - The generic constraint goes through a `Chrome()` method.
  - The blocked screen is pinned on top of the overlays, and a second
    block waits in line.
  - Phase 3's example has its own small game until phase 4b.
- 2026-12-09: Phase 1 built.
- 2026-12-09: Phase 2 built.
- 2026-12-09: Phase 3 built. Work now waits at the gate.
