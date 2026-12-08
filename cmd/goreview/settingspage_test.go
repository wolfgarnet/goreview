package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/codeview"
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

// editInModal opens the page, if needed, and the modal on a setting.
func editInModal(t *testing.T, application *app, key string) *settingModal {
	t.Helper()
	selectOnPage(t, application, key)
	application.openSettingModal(key)
	require.True(t, application.settingModalOpen())
	return application.settingModal
}

func TestSettingModalEditsAValue(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	private := application.layers[2].Base
	application.openSettingsPage()
	assert.Equal(t, "private", application.targetName(), "edits go to the private file at first")

	modal := editInModal(t, application, "fold.minimum")
	assert.Nil(t, modal.choices, "a number is typed")
	assert.Equal(t, "4", modal.box.GetText(), "the value in force to edit")

	modal.box.SetText("many")
	application.saveSettingModal()
	assert.True(t, application.settingModalOpen(), "refused: still open")
	assert.Contains(t, modal.status.Label, "whole number")
	assert.Equal(t, "", fileText(t, private), "nothing written")

	modal.box.SetText("7")
	application.saveSettingModal()
	assert.False(t, application.settingModalOpen())
	assert.Equal(t, 7, application.settings.Fold.Minimum, "in use at once")
	assert.Contains(t, fileText(t, private), "fold:\n  minimum: 7\n")
	assert.Equal(t, "Saved fold.minimum to private · now 7", page.notice.Label)
	assert.Equal(t, "fold.minimum", application.selectedSetting(), "still selected")
	assert.Equal(t, "fold.minimum 7 private (default: 4)", pageRows(application)["fold.minimum"])

	modal = editInModal(t, application, "fold.minimum")
	assert.Equal(t, "7", modal.box.GetText(), "as the target file sets it")
	application.removeFromModal()
	assert.False(t, application.settingModalOpen())
	assert.Equal(t, 4, application.settings.Fold.Minimum)
	assert.Equal(t, "Removed fold.minimum from private · now 4", page.notice.Label)

	modal = editInModal(t, application, "fold.minimum")
	application.removeFromModal()
	assert.True(t, application.settingModalOpen(), "nothing to remove: still open")
	assert.Equal(t, "fold.minimum isn't set in private", modal.status.Label)

	application.closeSettingModal()
	assert.False(t, application.settingModalOpen(), "cancelled")
	assert.Equal(t, 4, application.settings.Fold.Minimum)
}

func TestSettingModalChoices(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	application.openSettingsPage()

	modal := editInModal(t, application, "display.layout")
	assert.Equal(t, []string{"unified", "split"}, modal.choices)
	assert.Equal(t, "split", modal.chosen, "the value in force: the private file doesn't set it")
	assert.Nil(t, modal.box, "picked, not typed")
	application.chooseModalTarget(0) // user
	assert.Equal(t, "user", application.targetName())
	application.chooseModalValue("unified")
	application.saveSettingModal()
	assert.Equal(t, "Saved display.layout to user · now split · repository still decides it", page.notice.Label)
	assert.Contains(t, fileText(t, application.layers[0].Base), "layout: unified")
	assert.Equal(t, "split", application.settings.Display.Layout)

	modal = editInModal(t, application, "display.layout")
	assert.Equal(t, "user", application.targetName(), "the target kept for the next edit")
	assert.Equal(t, "unified", modal.chosen, "as the user file sets it")
	application.chooseModalTarget(1) // repository
	application.removeFromModal()
	assert.Equal(t, "unified", application.settings.Display.Layout, "the user's value shows through")
	assert.Equal(t, "display.layout unified user (default: unified)", pageRows(application)["display.layout"])

	application.applySetting("github.markViewed", "false") // the command line, for the session
	modal = editInModal(t, application, "github.markViewed")
	assert.Equal(t, []string{"true", "false"}, modal.choices, "a switch")
	application.chooseModalTarget(2) // private
	application.chooseModalValue("true")
	application.saveSettingModal()
	assert.True(t, application.markViewed, "saved where it decides: in use, the session's value dropped")
	assert.Empty(t, application.runSettings)

	application.applySetting("github.markViewed", "false")
	editInModal(t, application, "github.markViewed")
	application.removeFromModal()
	assert.Equal(t, config.Default().GitHub.MarkViewed, application.markViewed, "the default decides again")
	assert.Empty(t, application.runSettings)
}

func TestSettingModalSavesToFilesOnly(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	modal := editInModal(t, application, "display.layout")
	assert.Len(t, modal.targets, len(application.layers), "a button per file, nothing else")
}

func TestSettingModalRefuses(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	application.openSettingsPage()

	modal := editInModal(t, application, "display.fontSize")
	assert.Contains(t, application.settingValues("display.fontSize"), "Read only at start")

	application.chooseModalTarget(2)
	modal.box.SetText("16")
	application.saveSettingModal()
	assert.Equal(t, "Saved display.fontSize to private · now 16 · takes effect on the next start", page.notice.Label)
}

func TestSettingModalEditsAListAsYAML(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	private := application.layers[2].Base

	modal := editInModal(t, application, "ai.quick")
	assert.Equal(t, "[]", modal.box.GetText())

	modal.box.SetText("- label: Risks\n  question: What could break?\n  wrong: field")
	application.saveSettingModal()
	assert.True(t, application.settingModalOpen(), "refused: still open")
	assert.Contains(t, modal.status.Label, "wrong")

	modal.box.SetText("- label: Risks\n  question: What could break?")
	application.saveSettingModal()
	assert.False(t, application.settingModalOpen())
	assert.Equal(t, []config.Quick{{Label: "Risks", Question: "What could break?"}}, application.quick, "in use at once")
	assert.Contains(t, fileText(t, private), "ai:\n  quick:\n    - label: Risks\n      question: What could break?\n")

	modal = editInModal(t, application, "ai.quick")
	assert.Equal(t, "- label: Risks\n  question: What could break?", modal.box.GetText(), "as the file sets it")
	application.closeSettingModal()

	modal = editInModal(t, application, "ai.environment")
	modal.box.SetText("CLAUDE_CONFIG_DIR: ~/.claude-work")
	application.saveSettingModal()
	assert.Equal(t, map[string]string{"CLAUDE_CONFIG_DIR": "~/.claude-work"}, application.settings.AI.Environment)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, []string{"CLAUDE_CONFIG_DIR=" + home + "/.claude-work"}, application.asker.agent.Environment, "the agent gets it")
}

func TestSettingsPageLaysOutAgainWhenTheDetailGrows(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	page := application.settingsPage
	screen := ebiten.NewImage(500, 700)
	render := func() {
		page.page.SetLocation(image.Rect(0, 0, 500, 700))
		page.page.Render(screen)
	}
	page.detail.MaxWidth, page.notice.MaxWidth = 200, 200
	selectOnPage(t, application, "fold.minimum")
	render()
	short := page.detail.GetWidget().Rect.Dy()

	selectOnPage(t, application, "ai.environment") // a long comment, wrapped
	render()
	_, wanted := page.detail.PreferredSize()
	assert.Greater(t, wanted, short, "the long description takes more lines")
	assert.Equal(t, wanted, page.detail.GetWidget().Rect.Dy(), "laid out at its new height")
	assert.GreaterOrEqual(t, page.notice.GetWidget().Rect.Min.Y, page.detail.GetWidget().Rect.Max.Y, "nothing over it")
}

func TestSettingModalTabIndents(t *testing.T) {
	application := settingsApp(t)
	modal := editInModal(t, application, "ai.quick")
	assert.True(t, modal.ui.DisableDefaultFocus, "Tab stays in the box")
	assert.True(t, application.ui.DisableDefaultFocus, "and in the window's editors")
	modal.box.SetText("- label: A")
	modal.box.Key(ebiten.KeyTab, false, false)
	assert.Equal(t, "- label: A  ", modal.box.GetText(), "two spaces, as YAML indents")
}

func TestTextBoxAt(t *testing.T) {
	application := settingsApp(t)
	modal := editInModal(t, application, "context.lines")
	modal.ui.Container.SetLocation(image.Rect(0, 0, 800, 600))
	modal.ui.Container.Render(ebiten.NewImage(800, 600))
	box := modal.box.GetWidget().Rect
	require.False(t, box.Empty())
	assert.True(t, textBoxAt(modal.ui.Container, box.Min.Add(image.Pt(2, 2))), "over the value box")
	assert.False(t, textBoxAt(modal.ui.Container, image.Pt(1, 1)), "over the dimmed window")
	save := modal.save.GetWidget().Rect
	assert.False(t, textBoxAt(modal.ui.Container, save.Min.Add(image.Pt(2, 2))), "over a button")
}

func TestSettingModalTheme(t *testing.T) {
	application := settingsApp(t)
	page := application.settingsPage
	application.openSettingsPage()
	background := application.theme.Background // as a widget holds it

	modal := editInModal(t, application, "display.theme")
	assert.Equal(t, []string{"dark", "light", "retro"}, modal.choices)
	assert.Equal(t, "dark", modal.chosen)
	application.chooseModalTarget(1) // repository; private doesn't set it
	application.chooseModalValue("light")
	application.saveSettingModal()
	assert.Equal(t, "Saved display.theme to repository · now light", page.notice.Label)
	assert.Equal(t, codeview.LightTheme.Background, application.palette.Background, "repository decides it: switched")
	assert.Equal(t, rgba(codeview.LightTheme.Background), rgba(background), "what was made with the theme follows it")

	editInModal(t, application, "display.theme")
	application.chooseModalTarget(0) // user, under repository
	application.chooseModalValue("dark")
	application.saveSettingModal()
	assert.Equal(t, "Saved display.theme to user · now light · repository still decides it", page.notice.Label)
	assert.Contains(t, fileText(t, application.layers[0].Base), "theme: dark")
	assert.Equal(t, rgba(codeview.LightTheme.Background), rgba(background), "not switched")
}

func rgba(colour color.Color) [4]uint32 {
	red, green, blue, alpha := colour.RGBA()
	return [4]uint32{red, green, blue, alpha}
}
