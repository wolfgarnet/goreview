package config

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/syntax"
	"github.com/wolfgarnet/goreview/themes"
)

const dusk = `
themes:
  dusk:
    base: light
    colours:
      background: "#101418"
      syntax: {keyword: "#ff8080"}
      groups: ["#e0a040", "#80c0ff"]
display:
  theme: dusk
`

func TestOwnTheme(t *testing.T) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "config.yaml"), []byte(dusk), 0o644))
	loaded, _, err := Load(own(filepath.Join(folder, "config")))
	require.NoError(t, err)

	theme, err := loaded.Theme()
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0x10, 0x14, 0x18, 0xff}, theme.Background)
	assert.Equal(t, color.NRGBA{0xff, 0x80, 0x80, 0xff}, theme.Syntax[syntax.Keyword])
	assert.Equal(t, themes.Light.Text, theme.Text, "the base's where left out")
	assert.Len(t, theme.Groups, 2)
	assert.Equal(t, append(slices.Clone(themes.Names), "dusk"), loaded.ThemeNames())

	builtin, err := Default().Theme()
	require.NoError(t, err)
	assert.Equal(t, themes.Dark.Background, builtin.Background)
}

func TestOwnThemeWithoutBase(t *testing.T) {
	changed, err := Default().With("themes", "plain: {colours: {text: \"#ffffff\"}}")
	require.NoError(t, err)
	changed, err = changed.With("display.theme", "plain")
	require.NoError(t, err)
	theme, err := changed.Theme()
	require.NoError(t, err)
	assert.Equal(t, themes.Dark.Background, theme.Background, "dark when no base is named")
}

func TestOwnThemeRefused(t *testing.T) {
	tests := []struct {
		name    string
		themes  string
		theme   string
		problem string
	}{
		{"misspelt colour", `dusk: {colours: {backgound: "#000000"}}`, "dark", "themes.dusk.colours.backgound: no such colour"},
		{"not hex", `dusk: {colours: {text: white}}`, "dark", `themes.dusk.colours.text: "white" is not a colour`},
		{"unknown base", `dusk: {base: solarized}`, "dark", `themes.dusk.base is "solarized"; use dark, light, retro or salary`},
		{"a built-in name", `light: {base: dark}`, "dark", "themes.light: a built-in theme has that name"},
		{"a dotted name", `"my.theme": {base: dark}`, "dark", `"my.theme" can't name a theme`},
		{"misspelt field", `dusk: {bsae: dark}`, "dark", "field bsae not found"},
		{"no such theme", `{}`, "dusk", `display.theme is "dusk"; use dark, light, retro or salary`},
		{"names your own", `dawn: {base: light}`, "dusk", `use dark, light, retro, salary or dawn`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			changed, err := Default().With("themes", test.themes)
			if err == nil {
				_, err = changed.With("display.theme", test.theme)
			}
			assert.ErrorContains(t, err, test.problem)
		})
	}
}

const ember = `
themes:
  ember:
    base: dark
    palette:
      ink: "#1b1612"
      flame: "#ff8a3d"
    colours:
      background: ink
      accent: flame
      selection: alpha(flame, 50%)
      addedBackground: mix(ink, "#3fb950", 20%)
      syntax: {keyword: flame}
    fade: 40%
  ash:
    base: ember
    colours:
      text: lighten(flame, 10%)
display:
  theme: ash
`

func TestOwnThemeFromAPalette(t *testing.T) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "config.yaml"), []byte(ember), 0o644))
	loaded, _, err := Load(own(filepath.Join(folder, "config")))
	require.NoError(t, err)

	theme, err := loaded.Theme()
	require.NoError(t, err)
	flame := color.NRGBA{0xff, 0x8a, 0x3d, 0xff}
	assert.Equal(t, color.NRGBA{0x1b, 0x16, 0x12, 0xff}, theme.Background, "from its base, one of ours")
	assert.Equal(t, flame, theme.Accent)
	assert.Equal(t, color.NRGBA{0xff, 0x8a, 0x3d, 0x80}, theme.Selection)
	assert.Equal(t, flame, theme.Syntax[syntax.Keyword])
	assert.NotEqual(t, flame, theme.Text, "lightened")
	assert.InDelta(t, 0.4, theme.Fade, 1e-9, "the base's fade")
	assert.InDelta(t, 0.45, themes.Dark.Fade, 1e-9, "built-in themes fade as before")
}

func TestOwnThemeBasesRefused(t *testing.T) {
	tests := []struct {
		name    string
		themes  string
		problem string
	}{
		{"a loop of bases", `{a: {base: b}, b: {base: a}}`, "themes.b.base: a loop of bases: a → b → a"},
		{"its own base", `{a: {base: a}}`, "themes.a.base: a loop of bases: a → a"},
		{"an unknown base names ours", `{a: {base: c}, b: {base: dark}}`, `themes.a.base is "c"; use dark, light, retro, salary or b`},
		{"a base's mistake", `{a: {base: b}, b: {colours: {text: flme}}}`, `themes.b.colours.text: "flme" is not a colour`},
		{"a palette clash", `{a: {palette: {accent: "#000000"}}}`, "themes.a.palette.accent: a colour of the theme has that name"},
		{"a fade not a percentage", `{a: {fade: 0.4}}`, "themes.a.fade: write an amount as a percentage"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Default().With("themes", test.themes)
			assert.ErrorContains(t, err, test.problem)
		})
	}
}

func TestOwnThemesMergeByName(t *testing.T) {
	folder := t.TempDir()
	files := map[string]string{
		"user.yaml":       "themes:\n  dusk: {base: light}\n  dawn: {base: light}\n",
		"repository.yaml": "themes:\n  dusk: {base: retro}\n",
	}
	for name, text := range files {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644))
	}
	loaded, _, err := Load(own(filepath.Join(folder, "user"), filepath.Join(folder, "repository")))
	require.NoError(t, err)
	assert.Equal(t, "retro", loaded.Themes["dusk"].Base, "the file above wins for a theme in both")
	assert.Equal(t, "light", loaded.Themes["dawn"].Base, "a theme in one file stays")
}

func TestOwnThemeShownAsWritten(t *testing.T) {
	changed, err := Default().With("themes", `dusk: {base: light, colours: {text: "#ffffff"}}`)
	require.NoError(t, err)
	shown, err := changed.Get("themes")
	require.NoError(t, err)
	assert.Equal(t, `{"dusk":{"base":"light","colours":{"text":"#ffffff"}}}`, shown, "the names the file uses")
}

func TestAddTheme(t *testing.T) {
	folder := t.TempDir()
	layers := []Layer{{Name: "user", Base: filepath.Join(folder, "user")}, {Name: "private", Base: filepath.Join(folder, "private")}}
	require.NoError(t, os.WriteFile(layers[1].Base+".yaml", []byte("# mine\nthemes:\n  dawn: {base: light}\ndisplay:\n  layout: split\n"), 0o644))

	require.NoError(t, AddTheme(layers, 1, "retro-copy", "retro", themes.Retro, true))
	loaded, _, err := Load(own(layers[0].Base, layers[1].Base))
	require.NoError(t, err)
	assert.Equal(t, "retro-copy", loaded.Display.Theme, "picked")
	assert.Equal(t, "split", loaded.Display.Layout, "the file's other settings stay")
	assert.Contains(t, loaded.Themes, "dawn", "and its other themes")
	copied, err := loaded.Theme()
	require.NoError(t, err)
	assert.Equal(t, rgbaOf(themes.Retro.Background), rgbaOf(copied.Background))
	assert.Equal(t, rgbaOf(themes.Retro.Selection), rgbaOf(copied.Selection), "how opaque, too")
	assert.Equal(t, rgbaOf(themes.Retro.Syntax[syntax.Keyword]), rgbaOf(copied.Syntax[syntax.Keyword]))
	assert.Len(t, copied.Groups, len(themes.Retro.Groups))
	assert.Equal(t, themes.Retro.Effect, copied.Effect, "its scanlines too")
	assert.True(t, loaded.Display.Effects, "effects are on unless turned off")
	colours := loaded.Themes["retro-copy"].Colours
	single := 0
	roles := themes.Retro.RoleDefaults()
	for _, name := range themes.ColourNames() {
		if _, role := roles[name]; !role && !strings.HasPrefix(name, "syntax.") {
			single++
		}
	}
	assert.Len(t, colours, single+2, "every colour but the roles written, then syntax and groups")
	assert.NotContains(t, colours, "notice", "a role left out, to follow its colour")
	assert.Equal(t, rgbaOf(themes.Retro.Fresh), rgbaOf(copied.Notice), "and following it")
	assert.Len(t, colours["syntax"], len(themes.Retro.Syntax), "every code colour it sets")

	written, err := os.ReadFile(layers[1].Base + ".yaml")
	require.NoError(t, err)
	assert.Contains(t, string(written), "# mine", "comments stay")
	assert.Contains(t, string(written), "background: \"#1a0f2e\"", "quoted, in the order of the names")
	assert.Less(t, strings.Index(string(written), "background:"), strings.Index(string(written), "headerBackground:"))
}

func TestAddOwnTheme(t *testing.T) {
	folder := t.TempDir()
	layers := []Layer{{Name: "user", Base: filepath.Join(folder, "user")}, {Name: "private", Base: filepath.Join(folder, "private")}}
	require.NoError(t, os.WriteFile(layers[0].Base+".yaml", []byte(ember), 0o644))
	loaded, _, err := Load(own(layers[0].Base, layers[1].Base))
	require.NoError(t, err)

	require.NoError(t, AddOwnTheme(layers, 1, "ember-copy", loaded.Themes["ember"]))
	loaded, _, err = Load(own(layers[0].Base, layers[1].Base))
	require.NoError(t, err)
	assert.Equal(t, "ember-copy", loaded.Display.Theme, "picked")
	assert.Equal(t, loaded.Themes["ember"], loaded.Themes["ember-copy"], "copied as written")
	original, err := loaded.makeTheme("ember", nil)
	require.NoError(t, err)
	copied, err := loaded.Theme()
	require.NoError(t, err)
	assert.Equal(t, original, copied, "and looks the same")

	written, err := os.ReadFile(layers[1].Base + ".yaml")
	require.NoError(t, err)
	assert.Contains(t, string(written), "selection: alpha(flame, 50%)", "expressions kept")
	assert.Contains(t, string(written), "ink: '#1b1612'", "hex quoted, as # starts a comment")
}

func rgbaOf(colour color.Color) [4]uint32 {
	red, green, blue, alpha := colour.RGBA()
	return [4]uint32{red, green, blue, alpha}
}

func TestAddThemeWithoutPicking(t *testing.T) {
	folder := t.TempDir()
	layers := []Layer{{Name: "user", Base: filepath.Join(folder, "user")}}
	require.NoError(t, os.WriteFile(layers[0].Base+".yaml", []byte("display:\n  theme: light\n"), 0o644))
	require.NoError(t, AddTheme(layers, 0, "retro-copy", "retro", themes.Retro, false))
	loaded, _, err := Load(own(layers[0].Base))
	require.NoError(t, err)
	assert.Contains(t, loaded.Themes, "retro-copy")
	assert.Equal(t, "light", loaded.Display.Theme, "not picked")
}

func TestSaveTheme(t *testing.T) {
	folder := t.TempDir()
	layers := []Layer{{Name: "user", Base: filepath.Join(folder, "user")}, {Name: "private", Base: filepath.Join(folder, "private")}}
	require.NoError(t, os.WriteFile(layers[0].Base+".yaml", []byte("# mine\n"+strings.TrimPrefix(ember, "\n")), 0o644))
	read := []LayerValues{layers[0].Read(), layers[1].Read()}
	assert.Equal(t, 0, ThemeLayer(read, "ember"))
	assert.Equal(t, -1, ThemeLayer(read, "dusk"))

	loaded, _, err := Load(own(layers[0].Base, layers[1].Base))
	require.NoError(t, err)
	changed := loaded.Themes["ember"]
	changed.Palette = map[string]any{"ink": "#000000", "flame": "#ff8a3d"}
	require.NoError(t, SaveTheme(layers, 0, "ember", changed))

	loaded, _, err = Load(own(layers[0].Base, layers[1].Base))
	require.NoError(t, err)
	assert.Equal(t, "#000000", loaded.Themes["ember"].Palette["ink"])
	assert.Equal(t, "ember", loaded.Display.Theme, "the theme saved is the theme used")
	theme, err := loaded.ThemeNamed("ember")
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0, 0, 0, 0xff}, theme.Background)
	written, err := os.ReadFile(layers[0].Base + ".yaml")
	require.NoError(t, err)
	assert.Contains(t, string(written), "# mine", "comments stay")

	broken := changed
	broken.Colours = map[string]any{"text": "flme"}
	assert.ErrorContains(t, SaveTheme(layers, 0, "ember", broken), "flme", "checked before it is written")
}
