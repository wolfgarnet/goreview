package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
		// themes.go and builtin.go are the built-in themes; names.go,
		// expression.go and make.go read colours from text; oklab.go works
		// them out; effect.go gives effects their own tints.
		{"../../themes", map[string]bool{"themes.go": true}},
		{"../../coreframe/look", map[string]bool{"builtin.go": true, "names.go": true, "expression.go": true, "make.go": true, "oklab.go": true, "effect.go": true}},
		{"../../coreframe/markdown", map[string]bool{}},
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
				assert.ErrorContains(t, err, "use dark, light, retro or salary")
			} else {
				assert.NoError(t, err)
			}
		})
	}
	application := settingsApp(t)
	choices, ok := application.choices("display.theme")
	assert.True(t, ok, "picked from a list")
	assert.Equal(t, themes.Names, choices)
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

func TestOwnThemeSwitchesAtOnce(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	background := application.theme.Background // as a widget holds it

	modal := editInModal(t, application, "themes")
	modal.box.SetText("dusk:\n  base: light\n  colours:\n    background: \"#101418\"")
	application.saveSettingModal()
	require.False(t, application.settingModalOpen(), modal.status.Label)
	assert.Equal(t, rgba(themes.Dark.Background), rgba(background), "defined, not picked: no switch")

	modal = editInModal(t, application, "display.theme")
	assert.Equal(t, append(slices.Clone(themes.Names), "dusk"), modal.choices, "yours beside the built-in ones")
	application.chooseModalValue("dusk")
	application.saveSettingModal()
	assert.Equal(t, [4]uint32{0x1010, 0x1414, 0x1818, 0xffff}, rgba(background), "picked")
	assert.Equal(t, rgba(themes.Light.Text), rgba(application.theme.Text), "the base's where left out")

	modal = editInModal(t, application, "themes")
	modal.box.SetText("dusk:\n  base: light\n  colours:\n    background: \"#202428\"")
	application.saveSettingModal()
	assert.Equal(t, [4]uint32{0x2020, 0x2424, 0x2828, 0xffff}, rgba(background), "a colour of the theme in use changed: at once")

	modal = editInModal(t, application, "themes")
	modal.box.SetText("dusk:\n  colours:\n    backgound: \"#202428\"")
	application.saveSettingModal()
	assert.True(t, application.settingModalOpen(), "refused")
	assert.Contains(t, modal.status.Label, "themes.dusk.colours.backgound: no such colour")
}

func TestCopyTheTheme(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	require.Contains(t, actionNames(application), "Copy the theme to the settings")
	background := application.theme.Background // as a widget holds it
	require.True(t, application.applySetting("display.theme", "retro"))
	user := application.layers[0].Base

	application.copyTheme()
	assert.Equal(t, "retro-copy", application.settings.Display.Theme, "picked")
	assert.Empty(t, application.runSettings, "the file decides it, not the session")
	assert.Equal(t, rgba(themes.Retro.Background), rgba(background), "looks as before: every colour copied")
	assert.Contains(t, fileText(t, user), "retro-copy:\n    base: retro\n    colours:\n      background: \"#1a0f2e\"")
	assert.Equal(t, "display.theme retro-copy user (default: dark)", pageRows(application)["display.theme"], "the page shows it")

	application.copyTheme()
	assert.Equal(t, "retro-copy-copy", application.settings.Display.Theme, "a copy of a copy")
	assert.Contains(t, fileText(t, user), "retro-copy-copy:\n    base: retro\n", "its base the built-in one")

	application.settings.Display.Theme = "retro"
	application.settings.Themes["retro-copy-2"] = config.Theme{}
	application.copyTheme()
	assert.Equal(t, "retro-copy-3", application.settings.Display.Theme, "a free name")

	application.settingsPage.target = 0
	_, ok := application.writeSetting("display.theme", "light")
	require.True(t, ok)
	assert.Equal(t, "light", application.settings.Display.Theme, "another theme saved in the user file is used: no file above picks one")

	assert.Contains(t, fileText(t, user), "fade: 45%", "the fade too")

	modal := editInModal(t, application, "themes")
	modal.box.SetText(strings.Replace(modal.box.GetText(), "background: \"#1a0f2e\"", "background: \"#000080\"", 1))
	application.saveSettingModal()
	require.False(t, application.settingModalOpen(), modal.status.Label)
}

func TestCopyTheThemeUnderAFileThatPicksOne(t *testing.T) {
	application := settingsApp(t)
	private := application.layers[2].Base + ".yaml"
	require.NoError(t, os.MkdirAll(filepath.Dir(private), 0o755))
	require.NoError(t, os.WriteFile(private, []byte("display:\n  theme: light\n"), 0o644))
	application.openSettingsPage()
	application.readSettingsFiles()
	require.NoError(t, application.reloadSettings())

	application.copyTheme()
	assert.Equal(t, "light", application.settings.Display.Theme, "private still picks")
	assert.Contains(t, application.settings.Themes, "light-copy", "the copy is there to pick")
}
