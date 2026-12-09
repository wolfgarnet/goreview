# Richer themes — Living Spec

## Goal
Let a theme do more than fill about sixty colour slots. Five things,
in order of payoff:

1. **Write a theme from a palette.** A colour can be worked out from
   others, so a theme of eight colours sets all sixty, and a theme can
   build on one of yours.
2. **Edit a theme on a page of its own.** Each colour gets a row with a
   swatch, instead of one YAML box.
3. **Pick a colour by eye.** A picker in the editor, in OKLCH, that
   keeps a colour's link to the palette where it can.
4. **Code with more character.** More code kinds than seven, and bold
   or italic per kind.
5. **A finish over the window.** A theme can name one effect from a
   fixed list, such as scanlines, glow, grain or vignette, drawn by a
   shader over the whole window.

```yaml
themes:
  ember:
    base: dark
    palette:
      ink: "#1b1612"
      flame: "#ff8a3d"
      ash: "#a89f94"
    colours:
      background: ink
      headerBackground: lighten(ink, 4%)
      accent: flame
      addedBackground: mix(ink, "#3fb950", 18%)
      selection: alpha(flame, 35%)
      syntax:
        keyword: flame
        comment: ash
        type: mix(flame, ash, 50%)
    styles:
      syntax.keyword: bold
      syntax.comment: italic
    fade: 40%
    effect:
      name: glow
      strength: 30%
```

## Non-goals
- Effects that move pixels, such as CRT curvature or warping. Clicks
  would miss what they point at.
- Gradients, textures and background images. Widgets fill their
  backgrounds with flat colour, so each surface would need reworking. Left
  for later (see Later).
- Rounded corners, borders and other shapes. Left for later.
- Fonts per theme. Go Mono stays the one family; phase 4 adds its bold
  and italic faces.
- Effects you write yourself. The list is fixed, so a settings file never
  carries shader code.
- Picking a colour from the screen, as an eyedropper.

## Assumptions & constraints
- A theme reaches the window as a `themes.Theme` of resolved
  `color.Color`s. `Live`, switching themes and the colour guard test all
  rely on that, so expressions are resolved when the settings load and
  the window never sees them.
- `config` checks themes without the window library. Expressions, styles
  and effect names are checked in `themes` and `config`. Only the shader
  code lives in the window.
- `goreview.sample.yaml` lists every setting. `config/sample_test.go`
  holds it to that, so each phase updates the sample.
- Built-in themes look exactly as they do now unless a phase says
  otherwise. The test that keeps built-in themes whole still applies.
- Go Mono Bold, Italic and Bold Italic come with the `gofont` package
  already used. Phase 2 must check they have the same character width as
  Go Mono, because the code view assumes one width.
- Ebiten draws shaders written in its own shader language, Kage. Drawing
  the window into an image off screen and then onto the screen through a
  shader costs one extra full-window draw per frame, and only for themes
  with an effect.

## Phases
1. **Derived colours.** A colour value can be hex, a name, or a function
   call.
   - A name is another colour of the theme (`accent`, `syntax.keyword`)
     or an entry of the theme's own `palette`.
   - Functions: `mix(a, b, 25%)`, `alpha(a, 40%)`, `lighten(a, 10%)`,
     `darken(a, 10%)`. Calls can nest.
   - Colours are resolved in dependency order. A loop is refused, naming
     the colours in it.
   - `base` can name one of your own themes; a chain of bases that loops
     is refused.
   - `fade` sets how far checked code fades towards the background. Today
     that is fixed at 45% in `Theme.Dimmed`.
   - Errors name the key and the reason, as today:
     `themes.ember.colours.accent: no colour named flme`.
2. **A theme editor.** A page of its own, like the settings page, for one
   of your themes.
   - **Opening it:** "Edit the theme" on the command line edits the theme
     in use. For a built-in theme it offers to copy it first. The settings
     page's `themes` row opens it too; the YAML box stays behind an "Edit
     as YAML" button.
   - **The header:** the theme's name, its `base` (picked from the themes
     there are), and `fade`.
   - **The rows:** one per colour, grouped by where it shows: window,
     changes, code, notes and threads, lists, buttons, panels, groups.
     Then the palette and the group colours. A row has a swatch of the
     colour it gives, its name, a line saying what it colours, and its
     expression as written. A colour the theme doesn't set shows the
     base's, dimmed, marked "from base".
   - **A filter field:** narrows the rows by name or by what they colour,
     as on the settings page.
   - **Editing a row:** Enter or a click opens the expression for typing.
     While it is valid, the window recolours as you type; when it is not,
     the row says why and the window keeps the last good colours. Enter
     keeps the edit, Escape undoes it. A key, and the row's menu, clears
     a colour back to the base's.
   - **Palette entries:** can be added, renamed and removed. Renaming
     updates the expressions that use the name. Removing one that is still
     used is refused, naming its users.
   - **Group colours:** a list; colours can be added, removed and moved.
   - **Saving:** Save writes the theme to the file that defines it, in one
     go, checked with every file; the file's other settings and comments
     stay. Closing with changes not saved asks whether to save or discard
     them. Until saved, the edits show only in this window.
   - **The sample:** `goreview.sample.yaml` keeps its example. The editor
     changes no setting, so it adds no settings.
3. **A colour picker.** In the theme editor, for a colour, palette entry
   or group colour row.
   - **Opening it:** Ctrl+P on a row, or a click on its swatch. It takes
     the line's place under the list, starting at the row's colour.
   - **Sliders:** lightness, chroma and hue, as OKLCH, the polar form of
     OKLab; and alpha. Each slider is a strip showing the colours along
     it, with a mark at the value. Dragging or clicking moves it; with
     the picker focused, ← → move the slider picked and ↑ ↓ pick another
     (Shift for bigger steps).
   - **A swatch:** the colour picked beside the colour it started from,
     both over the panel's background, with the hex.
   - **The palette:** a strip of the theme's palette entries as swatches,
     named; a click starts from that entry.
   - **What it writes:** a new colour as hex. Started from a palette
     entry, it writes an expression that keeps the link where it can:
     only lightness moved, `lighten(ink, 8%)` or `darken`; only alpha,
     `alpha(ink, 40%)`; both, nested; the entry itself, untouched, its
     name. Anything else, hex.
   - **Live:** the window follows the picker as it follows typing.
     Enter keeps the colour, Escape drops it, as the line does.
   - Colours a screen can't show are clipped as `lighten` clips them; the
     strips show where chroma runs out for the hue and lightness picked.
4. **More code kinds, and styles.**
   - New kinds: `type`, `constant`, `operator`, `punctuation`, `tag`,
     `attribute`, `decorator`.
   - A kind a theme leaves out takes the colour each span had before its
     kind came (type and constant mostly to builtin, operator and
     punctuation to plain, tag, attribute and decorator to function), so
     every theme looks the same until it sets them.
   - Chroma's token types map onto the new kinds, and the Go and JSON
     highlighters emit them where they can tell.
   - `styles` gives a code kind `bold`, `italic`, `bold italic`, or
     `plain` to drop a base's style.
5. **Effects.**
   - `effect.name` is one of `scanlines`, `glow`, `grain` or `vignette`,
     with `strength` from 0 to 100%. Some effects take a colour, such as
     the glow's tint, which can be any colour value from phase 1.
   - A setting, `display.effects: false`, turns every effect off, for
     speed or for comfort.
   - Effects are never drawn in tests.
   - Retro gets a light `scanlines` effect.

## Built
- **Phase 1:**
  - `themes.Make` takes a `Source`: palette, colours and fade. Each colour
    is an expression: quoted hex, a name, or `mix`, `alpha`, `lighten` or
    `darken`, nested as deep as needed (`themes/expression.go`).
    Expressions are worked out in the order they need each other, each
    once; a loop is refused, naming its path, as `colours.accent: a loop:
    accent → selection → accent`.
  - OKLab conversion is in `themes/oklab.go`; `mix` and `lighten` round-trip
    built-in colours exactly at 0% and 100%.
  - `Theme` has `Fade` (built-in themes 45%, as before) and `Palette`, the
    resolved palette, so a theme made from yours can use its names.
    `Dimmed` uses `Fade`.
  - `base` can name one of your themes; a loop of bases is refused, naming
    it, and an unknown base lists your themes beside the built-in ones.
  - Copying one of your themes writes it as written (`config.AddOwnTheme`);
    copying a built-in one writes every colour and `fade: 45%`.
  - A copy goes in the user file and is picked there, so it works in every
    repository. It used to go in the private file, where its
    `display.theme` outranked any theme picked in the user file. If a
    file above still picks a theme, the notice says which file and that
    it still decides.
  - A sample comment can hold an example: comment lines indented further
    after the `#` keep their own lines (`config.Comments`). The command
    line shows a setting's comment only up to its first example.
  - The sample shows a palette, expressions and fade.

- **Phase 2:**
  - The theme editor is a page over the window (`cmd/goreview/themeeditor.go`)
    with a model of its own (`themeedit.go`). The model works on the theme's
    source and makes the theme with each edit; tests cover it without the
    window.
  - It opens from "Edit the theme" on the command line, which reads "Edit
    the theme, as a copy" for a built-in theme, and from the settings
    page's `themes` row. "Edit as YAML" goes to the YAML box, once the
    edits are saved.
  - The rows are: base and fade; the palette, then a row to add an entry;
    every colour, grouped by where it shows; the group colours, then a row
    to add one. A row shows a swatch (see-through colours over the
    panel's background), its name and its value as written. A colour the
    theme doesn't set says "from the base", with the base's hex.
  - Buttons, one per theme of yours, switch which theme is edited, once
    the edits are saved.
  - One line under the list edits the selected row. While what is typed
    makes a theme, the window shows it; a mistake says why in the status
    line, and the window keeps the last good colours. Palette rows are
    edited as `name: colour`, so a rename is typing a new name: every
    expression using it follows. An empty value clears the row.
  - Clear (Ctrl+Delete) puts a colour back to the base's, removes a palette
    entry unless something uses it ("ink is used by accent, selection"),
    or removes a group colour, keeping one at least. Alt+↑ and Alt+↓ move
    a group colour.
  - Save (Ctrl+S) writes the theme to the last file that defines it, as
    `config.SaveTheme`, checked with every file; the file's comments stay.
    Escape or Close with edits not saved warns; a second press discards
    them and puts the saved theme back.
  - `themes.ColourGroups` says what each colour colours and where it
    shows; a test keeps it whole. `themes.References` and `themes.Rename`
    find and rename the names in an expression; `themes.Over` blends a
    see-through colour for its swatch.
  - The help lists the editor's keys.
  - Found on the way: `TestSelectingACheckExpandsIt` left two selections
    queued in ebitenui's shared event queue. The first test to update a
    UI after it looped for ever. It now runs the queue after each
    selection, as a tick would.
- **Phase 3:**
  - `themes.Pick` holds a colour as OKLCH and alpha: `PickOf`, `Colour`
    (clipped as `lighten` clips) and `Shows`, which says whether a screen
    shows it unclipped. `Expression` writes it: the palette entry's name,
    `lighten` or `darken`, `alpha`, nested, while only lightness and alpha
    moved from the entry; hex otherwise. A test checks the expression
    gives the colour picked.
  - The picker (`cmd/goreview/picker.go`) is a widget of its own. It draws
    a strip per slider from the colours along it, every two pixels, with
    a mark at the value and the slider picked framed. Past what a screen
    shows, the strip is a thin line. Under them, the colour it started
    from beside the colour picked, the hex and the entry it started from,
    and the palette as named swatches.
  - It opens with Ctrl+P, a Pick button, or a click on a row's swatch, for
    rows with a colour: colours, palette entries and group colours. It
    takes the line's place and writes into the line, so the window
    follows it, and Enter and Escape keep and drop, as typing does.
  - A row whose value is a palette entry's name starts from that entry. A
    palette entry's own swatch is left out of its strip, as starting from
    itself would be a loop.
  - The help lists Ctrl+P.
- **Phase 4:**
  - `syntax.Kind` gains `Type`, `Constant`, `Operator`, `Punctuation`,
    `Tag`, `Attribute` and `Decorator`. Each span carries a `Base` as
    well: the kind it was coloured as before. A Go `int` is a type shown
    as builtin; a type's name after `type` is a type shown as plain.
    `syntax.Fallback` is the usual base per kind, for the editor and the
    settings.
  - Go: predeclared types and constants, declared type names, operators
    and punctuation. JSON: true, false, null as constants, and its
    punctuation. Chroma: keyword types and constants, class and constant
    names, tags, attributes, decorators, operators and punctuation.
  - `Theme.Code(kind, base)` and `Theme.CodeStyle(kind, base)` look a
    span up. A live theme reads them from the theme it follows, so
    switching keeps each span's base and the styles.
  - `styles` sits beside `palette`, `colours` and `fade`; a theme made
    from another keeps the base's styles. The code view draws a span in
    Go Mono's bold, italic or bold italic face, made once per view at its
    size. Their advance widths match the regular face's.
  - The editor has a "Code styles" heading with a row per kind, edited in
    the line as `bold`, `italic`, `bold italic` or `plain`.
  - Copying a built-in theme writes only the code colours it sets, since
    a later kind shows as each span's base, which one colour can't copy.
- **Phase 5:**
  - `themes.Effect` holds a name, a strength and a tint; `EffectSource`
    is how a file writes one. A theme's `effect` section changes its
    base's: a name alone starts at the effect's own light strength
    (scanlines 25%, glow 35%, grain 20%, vignette 40%), another name
    starts afresh, `none` drops the base's. The tint is an expression,
    so it can name the palette. Errors start with `effect.`.
  - Retro has scanlines at 20%. Copying it writes the effect too.
  - `display.effects` (true) turns every effect off when false. It is on
    the settings page and the command line, as every bool is.
  - `cmd/goreview/effects.go` holds the shaders in Kage. When an effect is
    on, the window draws into an image off screen, and the effect draws
    it onto the screen. Without one, the window draws straight to the
    screen, as before.
    - scanlines: every other band of lines goes towards the tint, black
      by default. The band is one pixel times the HiDPI scale.
    - vignette: the corners go towards the tint, black by default; the
      middle is untouched.
    - grain: a still noise from a hash of the pixel's place, as large as
      the HiDPI scale.
    - glow: the frame at half size, kept only where bright, blurred
      sideways and then up and down with nine taps, and added back
      over the frame, tinted (white keeps each colour's own).
  - A shader that fails to compile is not tried again, and the window
    draws without it. A test compiles every shader; none is drawn.
  - The editor has an "Effect" heading with rows for name, strength and
    tint. The tint has a swatch, so it opens the picker, and renaming a
    palette entry renames it in the tint.
  - From trying it: the editor previewed a theme it didn't pick, so a
    theme switched in the editor went back on closing. Now saving picks
    the theme in the file it is saved to, and says so when a file above
    picks another. The row of themes lists the built-in ones too; one is
    edited by a copy you haven't changed, else a new copy, not picked
    until saved. Opening the editor on a built-in theme does the same,
    so copies no longer pile up.
  - The editor has a Save to row, one button per settings file, as the
    settings window has. It starts on the file that defines the theme
    last; saving writes the theme there and picks it there, and says
    when a file above defines the same theme and wins.

## Design notes
- **What each colour is for is written once,** in `themes`, beside its
  name: the editor's rows, and later the sample's list, come from there.
  A test keeps every colour described and placed in a group.
- **The editor works on a theme's source,** a `config.Theme`, not on
  resolved colours. Each edit makes the theme again with `themes.Make`,
  so the swatches and the window show what the file would give.
- **The expression syntax is small on purpose:** names, quoted hex,
  percentages, numbers and four functions. It needs its own parser in
  `themes` rather than a general expression language. A colour that is
  only quoted hex stays valid, so every existing theme still loads.
- **A colour naming itself means the base's colour.**
  `text: lighten(text, 5%)` lightens the base's text instead of being a
  loop. Longer loops are still refused.
- **Palette names cannot shadow colour names.** A `palette` entry named
  `accent` is refused, so a name in an expression has only one meaning.
- **`mix`, `lighten` and `darken` work in OKLab,** a colour space where
  equal steps look equal: 50% looks halfway, and 10% lighter is the same
  step for every colour. `alpha` only sets the alpha, and is mixed
  straight. Blending on screen stays in sRGB: OKLab is used only for the
  colours a theme works out.
- **The copy command keeps a theme's source.** Copying one of your themes
  writes its `base`, `palette`, expressions, `styles`, `fade` and
  `effect` as they are, so the copy can be edited the same way. Copying a
  built-in theme still writes every colour as hex, since built-in themes
  are hex only.
- **Code kinds are a list, not a fixed set of fields.** `syntax.Kind`
  gains values, and the fallbacks are kept in one table that both
  `ColourNames` and the theme's lookups use. That table is what keeps old
  themes looking the same.
- **Styles change faces, not layout.** The code view picks one of four
  faces per span. The character width stays the same, so caret, selection
  and column maths do not change.
- **An effect is one shader pass over the finished frame.** It runs after
  `app.Draw` composes everything, panels and modals included, so no
  widget has to know about it.

## Later
- Gradients for the window, header and code backgrounds, and a faint
  texture, each drawn with an alpha low enough to keep code readable.
- Shape settings: corner radius, border colour and width, and change
  marker style.
- A different font per theme, and line spacing.

## Open questions
- None.

## Decisions
- Copying a theme of yours keeps its expressions and palette (phase 1).
- `mix`, `lighten` and `darken` work in OKLab (phase 1).
- `glow` blurs in two passes, sideways then up and down, on a half-size
  image; the other effects are one pass each (phase 5).
- Built-in Retro gets a light `scanlines` effect (phase 5). It is the one
  built-in theme that changes look; `display.effects: false` turns it
  off.

## Revision history
- v1 (2026-12-09): goal, phases and design.
- v2 (2026-12-09): decided: copying keeps expressions; Retro gets
  scanlines.
- v3 (2026-12-09): decided: OKLab for mixing; a two-pass glow.
- v4 (2026-12-09): phase 1 built; a colour naming itself is the base's.
- v5 (2026-12-09): a copy goes in the user file; sample examples keep
  their lines. A theme editor is the new phase 2; code kinds and effects
  move to 3 and 4.
- v6 (2026-12-09): phase 2 built. Clearing is a button and Ctrl+Delete,
  not a row menu; closing with edits not saved is a second press, not a
  question.
- v7 (2026-12-09): a colour picker is the new phase 3; code kinds and
  effects move to 4 and 5.
- v8 (2026-12-09): phase 3 built; a Pick button joins Ctrl+P and the
  swatch.
- v9 (2026-12-09): phase 4 built; fallbacks are per span, not per kind,
  so constant falls back to builtin as true and nil were; `plain` is a
  style.
- v10 (2026-12-09): phase 5 built; grain is still, not moving; `none`
  drops a base's effect; the glow keeps only what is bright.
- v11 (2026-12-09): decided: saving in the editor picks the theme; the
  editor lists built-in themes, edited by one unchanged copy. The editor
  saves to a file picked under Save to.
