package main

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
)

// TestColoursComeFromTheTheme keeps every colour in the theme, so a theme
// colours the whole window: none is written where it is used, and no
// theme is named: the setting picks one.
func TestColoursComeFromTheTheme(t *testing.T) {
	colour := regexp.MustCompile(`color\.(NRGBA|RGBA)\{|color\.(White|Black)\b|hex\(0x|"#[0-9a-fA-F]{6}"`)
	tests := []struct {
		folder  string
		allowed map[string]bool
	}{
		{".", map[string]bool{}},
		{"../../codeview", map[string]bool{"theme.go": true}},
		{"../../markdown", map[string]bool{}},
	}
	for _, test := range tests {
		t.Run(test.folder, func(t *testing.T) {
			files, err := filepath.Glob(filepath.Join(test.folder, "*.go"))
			require.NoError(t, err)
			require.NotEmpty(t, files)
			for _, file := range files {
				name := filepath.Base(file)
				if strings.HasSuffix(name, "_test.go") || test.allowed[name] {
					continue
				}
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				for number, line := range strings.Split(string(data), "\n") {
					assert.False(t, colour.MatchString(line), "%s:%d writes a colour; put it in the theme: %s", name, number+1, strings.TrimSpace(line))
				}
			}
		})
	}

	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.NotRegexp(t, `(Dark|Light)Theme\b`, string(data), "%s takes the app's theme, picked by name", file)
	}
}

// TestThemes keeps every theme whole, and its name a value display.theme
// takes.
func TestThemes(t *testing.T) {
	assert.Equal(t, config.Themes, codeview.ThemeNames, "the setting's values are the themes there are")
	assert.Len(t, codeview.Themes, len(codeview.ThemeNames))
	assert.Equal(t, "dark", config.Default().Display.Theme)
	for _, name := range codeview.ThemeNames {
		t.Run(name, func(t *testing.T) {
			theme, ok := codeview.Themes[name]
			require.True(t, ok)
			value := reflect.ValueOf(theme)
			for index := 0; index < value.NumField(); index++ {
				assert.False(t, value.Field(index).IsZero(), "%s has no %s", name, value.Type().Field(index).Name)
			}
			assert.Len(t, theme.Syntax, len(codeview.DarkTheme.Syntax), "every kind of code")
			assert.NotEmpty(t, theme.Groups)
		})
	}
}

func TestThemeSetting(t *testing.T) {
	tests := []struct {
		value string
		fails bool
	}{
		{"dark", false},
		{"light", false},
		{"retro", false},
		{"solarized", true},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			_, err := config.Default().With("display.theme", test.value)
			if test.fails {
				assert.ErrorContains(t, err, "use dark, light or retro")
			} else {
				assert.NoError(t, err)
			}
		})
	}
	assert.Equal(t, codeview.ThemeNames, settingChoices["display.theme"], "picked from a list")
	assert.Empty(t, fixedSettings["display.theme"], "it switches while goreview runs")
}

func TestSwitchThemeRecoloursMarkdown(t *testing.T) {
	agent := ask.Agent{Name: "fixed", Arguments: func(string) []string {
		return []string{"sh", "-c", "echo '**one**'"}
	}}
	application := askApp(t, agent)
	application.startAsk(application.view.Review().Files[0], 0, "")
	answer(t, application, "What?")
	dark := hexColour(codeview.DarkTheme.Strong)
	assert.Contains(t, application.asker.area.GetText(), "[color="+dark+"]one")

	application.switchTheme(codeview.LightTheme)
	application.renderAsk()
	light := hexColour(codeview.LightTheme.Strong)
	assert.Contains(t, application.asker.area.GetText(), "[color="+light+"]one", "the answer's Markdown in the new colours")
	assert.NotContains(t, application.asker.area.GetText(), "[color="+dark+"]")
}
