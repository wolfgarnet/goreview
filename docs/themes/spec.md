# Themes — Living Spec

## Goal
Let the reviewer choose how goreview looks: a dark theme, as today, or a
light one, set like any other setting. Every colour on screen comes from
the chosen theme, so a theme added later is one table of colours.

## Non-goals
- Themes written by the reviewer in YAML. The theme is a name; its
  colours live in the code. Possible later, once the colours settle.
- Following the system's dark or light mode. The window library can't
  tell, and the reviewer chooses once.
- Fonts and sizes. A theme is colours only.

## Assumptions & constraints
- `codeview.Theme` already holds the code view's colours, plus the
  buttons, the modal overlay and the creature since the last commit.
- Code names `codeview.DarkTheme` directly in 37 places, and 19 colours
  are still written where they are used:
  - the file list's selection and focus backgrounds, and its scrollbar
    handle;
  - the six colours that tell groups apart, and the red for flagged
    changes;
  - the background of the group header and the discussion panel's detail;
  - the command line's dimming and its selected row;
  - bold text in Markdown.
- Markdown colours are worked out once, into a package variable, so they
  can't follow a theme yet.
- Widgets take their colours when they are made: a nine-slice image, a
  text colour. A theme changed while running means making them again.

## Phases
1. **One theme, passed down.** The app holds its theme and hands it to
   whatever draws; no code names `DarkTheme` but the place that picks
   it. The 19 colours move into `Theme`, and the Markdown style is made
   from the theme. Nothing looks different. A test fails when a colour
   is written outside the theme files.
2. **A light theme, and `display.theme`.** `light` beside `dark`, chosen
   by `display.theme` (default `dark`) and read when goreview starts,
   like the font size. The settings page and command line show it as a
   choice, saying it takes effect at the next start.
3. **Switch while running.** Choosing a theme recolours the window,
   keeping the review where it was: the file, the scroll, the panels
   open, their sizes and the text typed in them.

## Built
- **Phase 1:**
  - `app.theme` holds the theme; `codeview.Settings.Theme` carries it from
    `main`, the one place one is picked, into the view and the app.
  - The panel grips hold a pointer to `app.theme`, since they draw every
    frame and should follow a change in phase 3.
  - New theme colours: `Shade`, `Raised`, `ListSelected`, `ListFocused`,
    `ScrollHandle` (and hover, pressed), `CheckMark`, `Strong`, `Groups`,
    `Flagged`. Values unchanged.
  - The Markdown style is `app.markdownStyle()`, made from the theme.
  - `TestColoursComeFromTheTheme` fails on a colour written in
    `cmd/goreview`, `codeview` outside `theme.go`, or `markdown`, and on
    `DarkTheme` named outside `main.go`.

- **Phase 2:**
  - `codeview.LightTheme`, and `codeview.ThemeNames` and `Themes` to pick
    one by name; `main` picks by `display.theme` (default `dark`).
  - `config.Themes` lists the values the setting takes, since config
    doesn't know the view; `TestThemes` keeps the two lists the same,
    and every theme whole: no colour left unset.
  - The setting is a choice on the settings page and the command line.
    For now it is read only at start: "this run" refuses it, and a save
    says it takes effect on the next start.
  - `gofmt` fixes to two files left by phase 1's import cleanup.

- **Phase 3:**
  - Not by remaking the widgets, as planned, but by colours that read
    the theme in use: `Theme.Live` gives a theme whose every colour reads
    its field of `app.palette` when used. The window is made with it, so
    a switch is setting `app.palette`, and the review, panels, scroll and
    typed text stay as they are because nothing is remade.
  - The library draws text with its colour each frame, but turned a
    background colour into an image once. In the fork, a background made
    from colours now draws a white pixel tinted with each colour as it is
    when drawn. That covers backgrounds, buttons, list rows and tooltips,
    the library's own included. A first try repainted the image when a
    colour changed; it is gone, as drawing from the colour needs no state.
  - Markdown has its colours written into the text, so a switch sets
    again what shows Markdown: the AI answer, the discussion entry or
    hint, the pull request's description, and the send preview.
    `showDescription` was split from `showPull` for this.
  - The code view takes the new theme with `SetTheme`.
  - `display.theme` is no longer read only at start: saved to the file
    that decides it, the window switches at once.

## Design notes
- A theme is a `Theme` value with a name; `codeview.Themes` maps names to
  them, so the setting's choices come from one place.
- Colours are named for what they do, not how they look: `Selection`,
  not `LightBlue`, so a light theme can fill them differently.
- The groups' colours are a list in the theme, since a light theme needs
  darker ones to read on white.
- The light theme's code colours follow the dark one's roles: keywords
  red, strings blue, functions purple, comments grey, at contrasts that
  read on a light background.

## Open questions
- None yet.

## Decisions
- Dark and light; others later, each one table of colours.
- A theme switches while running (phase 3), not only at the next start.

## Revision history
- v1 (2026-12-08): goal, phases and design.
- v2 (2026-12-08): light only besides dark; switching while running kept.
- v3 (2026-12-08): phase 1 built.
- v4 (2026-12-08): phase 2 built.
- v5 (2026-12-08): phase 3 built: live colours, not remade widgets.
