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
      background: "#101418"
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
3. **Making one comfortably.** The settings page offers your themes
   beside the built-in ones for `display.theme`. A command, "Copy the
   theme to the settings", writes the theme in use to the private file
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
- May a custom theme's `base` be another custom theme? It's handy for
  small variations, but needs a check for loops. The plan: built-in
  only, for now.
- Should phase 3's command write the whole theme, every colour, or only
  a `base` and an empty `colours`? The plan: every colour, so all the
  names are there to edit.

## Revision history
- v1 (2026-12-08): goal, phases and design.
- v2 (2026-12-08): phase 1 built; the package is `themes`, as drawing code
  calls its variables `theme`.
