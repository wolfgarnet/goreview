package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ebitenui/ebitenui/widget"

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

// selectOnPage opens the page, if needed, and selects a setting.
func selectOnPage(t *testing.T, application *app, key string) {
	t.Helper()
	if !application.settingsPageOpen() {
		application.openSettingsPage()
	}
	page := application.settingsPage
	application.filterSettings("")
	for index, entry := range page.shown {
		if entry.(*settingRow).key == key {
			application.selectSetting(index)
			return
		}
	}
	t.Fatalf("no setting %s", key)
}

// fileText is a settings file's text, "" when it is missing.
func fileText(t *testing.T, base string) string {
	t.Helper()
	data, err := os.ReadFile(base + ".yaml")
	if os.IsNotExist(err) {
		return ""
	}
	require.NoError(t, err)
	return string(data)
}

func TestSettingsPageEditsAValue(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	private := application.layers[2].Base
	application.openSettingsPage()
	assert.Equal(t, "private", application.targetName(), "edits go to the private file at first")

	selectOnPage(t, application, "fold.minimum")
	application.submitSetting()
	require.NotNil(t, page.editing)
	assert.Equal(t, "4", page.input.GetText(), "the value in force to edit")
	assert.Contains(t, page.notice.Label, "Editing fold.minimum in private")

	page.input.SetText("many")
	application.submitSetting()
	assert.NotNil(t, page.editing, "refused: still editing")
	assert.Contains(t, page.notice.Label, "whole number")
	assert.Equal(t, "", fileText(t, private), "nothing written")

	page.input.SetText("7")
	application.submitSetting()
	assert.Nil(t, page.editing)
	assert.Equal(t, 7, application.settings.Fold.Minimum, "in use at once")
	assert.Contains(t, fileText(t, private), "fold:\n  minimum: 7\n")
	assert.Equal(t, "Saved fold.minimum in private · now 7", page.notice.Label)
	assert.Equal(t, "fold.minimum", application.selectedSetting(), "still selected")
	assert.Equal(t, "fold.minimum 7 private (default: 4)", pageRows(application)["fold.minimum"])
	assert.Contains(t, page.files.Label, "(1 set)")

	application.removeSetting()
	assert.Equal(t, 4, application.settings.Fold.Minimum)
	assert.Equal(t, "Removed fold.minimum from private · now 4", page.notice.Label)
	application.removeSetting()
	assert.Equal(t, "fold.minimum isn't set in private", page.notice.Label)
}

func TestSettingsPageCancelsAnEdit(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	application.openSettingsPage()
	page.input.SetText("fold")
	application.filterSettings("fold")
	application.submitSetting()
	page.input.SetText("9")
	application.stopSettingEdit()
	assert.Nil(t, page.editing)
	assert.Equal(t, "fold", page.input.GetText(), "the filter back")
	assert.Equal(t, "fold.minimum", application.selectedSetting())
	assert.Equal(t, 4, application.settings.Fold.Minimum, "nothing set")
}

func TestSettingsPageTargets(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage

	application.openSettingsPage()
	application.chooseTarget(0) // user
	selectOnPage(t, application, "display.layout")
	application.submitSetting()
	assert.Equal(t, "split", page.input.GetText(), "the value in force: the user file doesn't set it")
	application.cycleChoice(1)
	assert.Equal(t, "unified", page.input.GetText(), "↓ goes round to the first choice")
	application.cycleChoice(-1)
	application.cycleChoice(1)
	application.submitSetting()
	assert.Equal(t, "Saved display.layout in user · now split · repository still decides it", page.notice.Label)
	assert.Contains(t, fileText(t, application.layers[0].Base), "layout: unified")
	assert.Equal(t, "split", application.settings.Display.Layout)

	application.chooseTarget(1) // repository
	application.removeSetting()
	assert.Equal(t, "unified", application.settings.Display.Layout, "the user's value shows through")
	assert.Equal(t, "display.layout unified user (default: unified)", pageRows(application)["display.layout"])

	application.chooseTarget(3) // this run
	selectOnPage(t, application, "github.markViewed")
	application.submitSetting()
	assert.True(t, application.markViewed, "a switch flips at once")
	assert.Equal(t, "true", application.runSettings["github.markViewed"])
	application.removeSetting()
	assert.False(t, application.markViewed)
	assert.Empty(t, application.runSettings)
	application.removeSetting()
	assert.Equal(t, "github.markViewed isn't set for this run", page.notice.Label)
}

func TestSettingsPageRefuses(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	application.openSettingsPage()

	application.chooseTarget(3)
	selectOnPage(t, application, "display.fontSize")
	application.submitSetting()
	assert.Nil(t, page.editing)
	assert.Contains(t, page.notice.Label, "can't change while goreview runs")

	application.chooseTarget(2)
	application.submitSetting()
	page.input.SetText("16")
	application.submitSetting()
	assert.Equal(t, "Saved display.fontSize in private · now 16 · takes effect on the next start", page.notice.Label)
}

func TestSettingsPageEditsAListAsYAML(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	application.openSettingsPage()
	private := application.layers[2].Base

	selectOnPage(t, application, "ai.quick")
	application.submitSetting()
	require.NotNil(t, page.editing)
	assert.True(t, page.editing.block)
	assert.Equal(t, "[]", page.block.GetText())
	assert.Contains(t, page.page.Children(), widget.PreferredSizeLocateableWidget(page.blockRow), "the YAML box shown")
	assert.Contains(t, page.notice.Label, "Editing ai.quick in private as YAML below")

	page.block.SetText("- label: Risks\n  question: What could break?\n  wrong: field")
	application.saveSettingEdit()
	assert.NotNil(t, page.editing, "refused: still editing")
	assert.Contains(t, page.notice.Label, "wrong")

	page.block.SetText("- label: Risks\n  question: What could break?")
	application.saveSettingEdit()
	assert.Nil(t, page.editing)
	assert.Equal(t, []config.Quick{{Label: "Risks", Question: "What could break?"}}, application.quick, "in use at once")
	assert.Contains(t, fileText(t, private), "ai:\n  quick:\n    - label: Risks\n      question: What could break?\n")
	application.updateSettingsPage()
	assert.NotContains(t, page.page.Children(), widget.PreferredSizeLocateableWidget(page.blockRow), "the YAML box gone")

	application.submitSetting()
	assert.Equal(t, "- label: Risks\n  question: What could break?", page.block.GetText(), "as the file sets it")
	application.stopSettingEdit()

	application.chooseTarget(3) // this run
	selectOnPage(t, application, "ai.environment")
	application.submitSetting()
	page.block.SetText("CLAUDE_CONFIG_DIR: ~/.claude-work")
	application.saveSettingEdit()
	assert.Equal(t, map[string]string{"CLAUDE_CONFIG_DIR": "~/.claude-work"}, application.settings.AI.Environment)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, []string{"CLAUDE_CONFIG_DIR=" + home + "/.claude-work"}, application.asker.agent.Environment, "the agent gets it")
}
