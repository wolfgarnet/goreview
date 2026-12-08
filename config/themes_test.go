package config

import (
	"image/color"
	"os"
	"path/filepath"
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
	loaded, _, err := Load([]string{filepath.Join(folder, "config")})
	require.NoError(t, err)

	theme, err := loaded.Theme()
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0x10, 0x14, 0x18, 0xff}, theme.Background)
	assert.Equal(t, color.NRGBA{0xff, 0x80, 0x80, 0xff}, theme.Syntax[syntax.Keyword])
	assert.Equal(t, themes.Light.Text, theme.Text, "the base's where left out")
	assert.Len(t, theme.Groups, 2)
	assert.Equal(t, []string{"dark", "light", "retro", "dusk"}, loaded.ThemeNames())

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
		{"unknown base", `dusk: {base: solarized}`, "dark", `themes.dusk.base is "solarized"; use dark, light or retro`},
		{"a built-in name", `light: {base: dark}`, "dark", "themes.light: a built-in theme has that name"},
		{"a dotted name", `"my.theme": {base: dark}`, "dark", `"my.theme" can't name a theme`},
		{"misspelt field", `dusk: {bsae: dark}`, "dark", "field bsae not found"},
		{"no such theme", `{}`, "dusk", `display.theme is "dusk"; use dark, light or retro`},
		{"names your own", `dawn: {base: light}`, "dusk", `use dark, light, retro or dawn`},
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

func TestOwnThemesMergeByName(t *testing.T) {
	folder := t.TempDir()
	files := map[string]string{
		"user.yaml":       "themes:\n  dusk: {base: light}\n  dawn: {base: light}\n",
		"repository.yaml": "themes:\n  dusk: {base: retro}\n",
	}
	for name, text := range files {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644))
	}
	loaded, _, err := Load([]string{filepath.Join(folder, "user"), filepath.Join(folder, "repository")})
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
