package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/config"
)

// settingsApp is the app with three settings files under folder: the user
// and the repository set some settings, the private file is missing.
func settingsApp(t *testing.T) *app {
	t.Helper()
	folder := t.TempDir()
	application := groupsApp(t, folder, echoAgent)
	layers := []config.Layer{
		{Name: "user", Base: filepath.Join(folder, "user", "config")},
		{Name: "repository", Base: filepath.Join(folder, "repo", ".goreview")},
		{Name: "private", Base: filepath.Join(folder, "repo", ".git", "goreview", "config")},
	}
	files := map[string]string{
		layers[0].Base + ".yaml": "context:\n  lines: 8\n",
		layers[1].Base + ".yml":  "context:\n  lines: 6\ndisplay:\n  layout: split\n",
	}
	for path, text := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
	}
	settings, _, err := config.Load([]string{layers[0].Base, layers[1].Base, layers[2].Base})
	require.NoError(t, err)
	application.settings, application.layers = settings, layers
	return application
}

// pageRows are the page's rows, spaces squeezed.
func pageRows(application *app) map[string]string {
	rows := map[string]string{}
	for _, entry := range application.settingsPage.shown {
		key := entry.(*settingRow).key
		rows[key] = strings.Join(strings.Fields(application.settingLabel(key)), " ")
	}
	return rows
}

func TestSettingsPage(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	application.openSettingsPage()
	require.True(t, application.settingsPageOpen())
	assert.Equal(t, []any{page.page}, childrenOf(application), "the page in place of the code")
	assert.True(t, strings.HasPrefix(page.title.Label, "Settings for "))

	rows := pageRows(application)
	assert.Len(t, rows, len(config.Keys()), "every setting")
	assert.Equal(t, "context.lines 6 repository (user: 8, default: 6)", rows["context.lines"])
	assert.Equal(t, "display.layout split repository (default: unified)", rows["display.layout"])
	assert.Equal(t, "fold.minimum 4 default", rows["fold.minimum"])

	files := strings.Split(page.files.Label, "\n")
	require.Len(t, files, 3)
	assert.Contains(t, files[0], "user/config.yaml (1 set)")
	assert.Contains(t, files[1], ".goreview.yml (2 set)")
	assert.Contains(t, files[2], "goreview/config.yaml (none)")

	page.input.SetText("layout")
	application.filterSettings("layout")
	require.Len(t, page.shown, 1)
	assert.Contains(t, page.detail.Label, "display.layout — ")
	assert.Contains(t, page.detail.Label, "In force: split, from repository")
	assert.Contains(t, page.detail.Label, "default: unified · user: not set · repository: split · private: not set")

	application.closeSettingsPage()
	assert.Equal(t, []any{application.view}, childrenOf(application), "the code back")
}

func TestSettingsPageShowsThisRun(t *testing.T) {
	application := settingsApp(t)
	require.True(t, application.applySetting("display.layout", "unified"))
	application.openSettingsPage()
	rows := pageRows(application)
	assert.Equal(t, "display.layout unified this run (repository: split, default: unified)", rows["display.layout"])

	application.filterSettings("fontsize")
	assert.Contains(t, application.settingsPage.detail.Label, "Note: the font is made at start")
}

func TestSettingsPageReadsAgainOnOpening(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	application.closeSettingsPage()
	private := application.layers[2].Base + ".yaml"
	require.NoError(t, os.MkdirAll(filepath.Dir(private), 0o755))
	require.NoError(t, os.WriteFile(private, []byte("contxt: 1\n"), 0o644))
	application.openSettingsPage()
	assert.Contains(t, strings.Split(application.settingsPage.files.Label, "\n")[2], "contxt", "a broken file says why")
}

func TestSettingsPageAction(t *testing.T) {
	application := settingsApp(t)
	assert.Contains(t, actionNames(application), "Settings page")
}

// childrenOf are what holds the code's place.
func childrenOf(application *app) []any {
	var children []any
	for _, child := range application.middle.Children() {
		children = append(children, child)
	}
	return children
}
