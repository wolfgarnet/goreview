package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/themes"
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
		{"../../codeview", map[string]bool{}},
		{"../../themes", map[string]bool{"themes.go": true}},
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
	assert.Equal(t, themes.Names, settingChoices["display.theme"], "picked from a list")
	assert.Empty(t, fixedSettings["display.theme"], "it switches while goreview runs")
}

func TestSwitchThemeRecoloursMarkdown(t *testing.T) {
	agent := ask.Agent{Name: "fixed", Arguments: func(string) []string {
		return []string{"sh", "-c", "echo '**one**'"}
	}}
	application := askApp(t, agent)
	application.startAsk(application.view.Review().Files[0], 0, "")
	answer(t, application, "What?")
	dark := hexColour(themes.Dark.Strong)
	assert.Contains(t, application.asker.area.GetText(), "[color="+dark+"]one")

	application.switchTheme(themes.Light)
	application.renderAsk()
	light := hexColour(themes.Light.Strong)
	assert.Contains(t, application.asker.area.GetText(), "[color="+light+"]one", "the answer's Markdown in the new colours")
	assert.NotContains(t, application.asker.area.GetText(), "[color="+dark+"]")
}
