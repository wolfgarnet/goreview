# Custom themes — Living Spec

## Goal
Let the reviewer make their own theme in the settings files: start from a
built-in one, change the colours they want, and pick it with
`display.theme` like the built-in ones. A theme can live in the user file,
for every repository, or in a repository's file, shared with its team.

```yaml
themes:
  dusk:
    base: dark
    colours:
      background: "#202a44"
      accent: "#e0a040"
      syntax:
        keyword: "#ff8080"
      groups: ["#e0a040", "#80c0ff"]

display:
  theme: dusk
```

## Non-goals
- Fonts and sizes. A theme is colours only.
- A colour picker. Colours are typed as hex, on the settings page or in
  the file.
- Themes in files of their own, or downloaded. They live in the settings
  files, with everything else.

## Assumptions & constraints
- A theme is `codeview.Theme`: about fifty colours, a map of code colours
  by kind, and a list of group colours. A test keeps every built-in theme
  whole.
- `config` checks settings when they load, but it doesn't know the view:
  it can't import `codeview`, which pulls in the window library. To check
  a colour's name, the theme type has to move somewhere both can use.
- A switch already recolours the window at once, and the settings page
  already edits maps as YAML.

## Phases
1. **Themes in a package of their own.** `theme` holds the type, the
   built-in themes, and every colour's name in the settings files
   (`background`, `addedMarker`, `syntax.keyword`, …). It has no window
   code, so `config` and `codeview` can both use it. Nothing looks
   different.
2. **`themes` in the settings files.** Each theme names a `base`, a
   built-in theme, and the colours it changes, as `#rrggbb` or
   `#rrggbbaa`. `display.theme` picks one of them or a built-in one. A
   misspelt colour name, a colour that isn't hex, an unknown base, or a
   theme name that clashes with a built-in one is refused when the file
   loads, saying where. Saving a theme in use recolours the window at
   once.
3. **Making one comfortably.** A command, "Copy the theme to the
   settings", writes the theme in use to the private file
   with every colour, under a new name, as a start to edit.

## Built
- **Phase 1:**
  - `themes` holds `Theme`, `Live`, and the built-in themes as `Dark`,
    `Light` and `Retro`, with `Names` and `Builtin` to pick one by name.
    `codeview` and the window use it; `config` checks `display.theme`
    against `themes.Names`, and its own copy of the list is gone. `config`
    still pulls in nothing of the window library.
  - `ColourNames` lists the 49 colours and the 7 code colours by their
    names in the settings files; `Theme.Colour` reads one by name.
    `GroupsName` names the list of group colours.
  - The test that keeps built-in themes whole moved to `themes`, and the
    colour guard test now allows colours only in `themes/themes.go`.

- **Phase 2:**
  - `config.Theme` is `base` and `colours`; `themes` maps names to them.
    `Config.Theme()` gives the theme `display.theme` picks, built-in or
    made, and `ThemeNames()` all it takes. `base` may be left out, for
    dark.
  - `themes.Make` lays named colours over a base, never changing the
    base; `ParseColour` and `Format` read and write hex. Code colours are
    named in a `syntax` map, as in the example; `groups` replaces the
    list whole.
  - Every theme is checked as the settings load, not only the one in
    use. Refused: a misspelt colour or field, a colour that isn't quoted
    hex, an unknown base, a built-in name, a name with a dot or a space,
    and a `display.theme` naming no theme. Each error names the key, as
    `themes.dusk.colours.backgound: no such colour`.
  - The window picks its theme through `Config.Theme()`, and switches
    when `display.theme` or `themes` changes, so editing the theme in use
    recolours at once.
  - The sample lists every colour's name; a test keeps it so.
  - The settings page shows `themes` with the file's names (`base`,
    `colours`), not the type's.
  - Taken from phase 3, as it was needed to try one: the settings page
    and the command line offer your themes beside the built-in ones for
    `display.theme`.
  - `config.Set` checked a value against the defaults alone before
    checking every file together, so a theme defined in another file
    couldn't be picked. It now reads the value for its type only, and
    leaves the rest to the check with every file.

- **Phase 3:**
  - "Copy the theme to the settings" on the command line, where there is
    a private file. It writes the theme in use into the private file
    under a free name, `<theme>-copy`, then `-copy-2` and on, and picks
    it there, so the window looks as before and every edit shows at once.
    A value the command line set for the session is dropped, so the file
    decides.
  - `config.AddTheme` writes it in one go, checked with every file: every
    colour quoted, in the order of `themes.ColourNames`, the code colours
    in a `syntax` map and the group colours in a list, both on one line.
    The file's other settings, themes and comments stay.
  - The copy's `base` is the built-in theme it comes from, for a copy of
    a copy too.

## Design notes
- A colour's name is its field's name, starting lower case, so the type
  is the one list of names. `syntax.<kind>` names a code colour; `groups`
  is a list, and replaces the base's list whole.
- A colour left out keeps the base's. A theme is the base with its
  changes, made when the settings load; the window gets a whole theme
  either way.
- Themes from different files merge by name, as other maps do: the file
  above wins for a theme defined in both.

## Open questions
- None.

## Decisions
- A theme's `base` is a built-in theme only, for now: a base of your own
  would need a check for loops.
- The copy command writes every colour, so all the names are there to
  edit.

## Revision history
- v1 (2026-12-08): goal, phases and design.
- v2 (2026-12-08): phase 1 built; the package is `themes`, as drawing code
  calls its variables `theme`.
- v3 (2026-12-08): phase 2 built.
- v4 (2026-12-08): phase 3 built; choosing your themes moved to phase 2.
