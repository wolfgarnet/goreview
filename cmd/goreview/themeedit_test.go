package main

import (
	"image/color"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/syntax"
	"github.com/wolfgarnet/goreview/themes"
)

// emberSettings are settings with a theme of palette and expressions.
func emberSettings(t *testing.T) config.Config {
	t.Helper()
	settings, err := config.Default().With("themes", `
ember:
  base: dark
  palette: {ink: "#1b1612", flame: "#ff8a3d"}
  colours:
    background: ink
    accent: flame
    selection: alpha(flame, 50%)
    syntax: {keyword: flame}
`)
	require.NoError(t, err)
	return settings
}

func editEmber(t *testing.T) (*themeEdit, themes.Theme) {
	t.Helper()
	edit, err := newThemeEdit(emberSettings(t), "ember")
	require.NoError(t, err)
	made, err := edit.make()
	require.NoError(t, err)
	return edit, made
}

func rowOf(t *testing.T, rows []*themeRow, kind themeRowKind, name string) *themeRow {
	t.Helper()
	for _, row := range rows {
		if row.kind == kind && row.name == name {
			return row
		}
	}
	require.Failf(t, "no row", "%v %s", kind, name)
	return nil
}

func TestThemeEditRows(t *testing.T) {
	edit, made := editEmber(t)
	rows := edit.rows(made)
	colours := 0
	for _, row := range rows {
		if row.kind == rowColour {
			colours++
		}
	}
	assert.Equal(t, len(themes.ColourNames()), colours, "a row for every colour")
	assert.Equal(t, "flame: #ff8a3d", must(edit.text(rowOf(t, rows, rowPalette, "flame"))))
	text, own := edit.text(rowOf(t, rows, rowColour, "syntax.keyword"))
	assert.Equal(t, "flame", text)
	assert.True(t, own)
	_, own = edit.text(rowOf(t, rows, rowColour, "text"))
	assert.False(t, own, "from the base")
	groups := 0
	for _, row := range rows {
		if row.kind == rowGroup {
			groups++
		}
	}
	assert.Equal(t, len(themes.Dark.Groups), groups, "the base's group colours")
}

func must(text string, _ bool) string { return text }

func TestThemeEditSet(t *testing.T) {
	edit, made := editEmber(t)
	rows := edit.rows(made)
	assert.False(t, edit.dirty())

	require.NoError(t, edit.set(rowOf(t, rows, rowColour, "text"), "lighten(flame, 10%)", made))
	require.NoError(t, edit.set(rowOf(t, rows, rowColour, "syntax.string"), "ink", made))
	assert.True(t, edit.dirty())
	made, err := edit.make()
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0x1b, 0x16, 0x12, 0xff}, made.Syntax[syntax.String])

	assert.ErrorContains(t, edit.set(rowOf(t, rows, rowColour, "text"), "mix(flme, ink, 5%)", made), `colours.text: "flme" is not a colour`)
	assert.Equal(t, "lighten(flame, 10%)", must(edit.text(rowOf(t, rows, rowColour, "text"))), "a mistake changes nothing")

	require.NoError(t, edit.set(&themeRow{kind: rowAddPalette}, "ash: #a89f94", made))
	assert.Equal(t, "#a89f94", edit.source.Palette["ash"])
	assert.ErrorContains(t, edit.set(&themeRow{kind: rowAddPalette}, "ash: #000000", made), "has ash already")
	assert.ErrorContains(t, edit.set(&themeRow{kind: rowAddPalette}, "#000000", made), "name: colour")

	require.NoError(t, edit.set(rowOf(t, rows, rowFade, ""), "30%", made))
	assert.ErrorContains(t, edit.set(rowOf(t, rows, rowFade, ""), "0.3", made), "percentage")
	assert.ErrorContains(t, edit.set(rowOf(t, rows, rowBase, ""), "ember", made), "loop")
	require.NoError(t, edit.set(rowOf(t, rows, rowBase, ""), "light", made))

	require.NoError(t, edit.set(rowOf(t, rows, rowColour, "text"), "", made), "empty clears")
	_, own := edit.text(rowOf(t, rows, rowColour, "text"))
	assert.False(t, own)
	assert.Equal(t, emberSettings(t).Themes["ember"], edit.settings.Themes["ember"], "the settings untouched")
}

func TestThemeEditPalette(t *testing.T) {
	edit, made := editEmber(t)
	rows := edit.rows(made)
	flame := rowOf(t, rows, rowPalette, "flame")

	assert.ErrorContains(t, edit.clear(flame, made), "flame is used by accent, selection, syntax.keyword")
	require.NoError(t, edit.set(flame, "fire: #ff8a3d", made))
	assert.Equal(t, "fire", edit.source.Colours["accent"], "uses renamed")
	assert.Equal(t, "alpha(fire, 50%)", edit.source.Colours["selection"])
	assert.Equal(t, "fire", edit.source.Colours["syntax"].(map[string]any)["keyword"])
	assert.NotContains(t, edit.source.Palette, "flame")
	assert.ErrorContains(t, edit.set(&themeRow{kind: rowPalette, name: "fire"}, "ink: #000000", made), "has ink already")

	require.NoError(t, edit.set(&themeRow{kind: rowAddPalette}, "spare: #123456", made))
	require.NoError(t, edit.clear(&themeRow{kind: rowPalette, name: "spare"}, made))
	assert.NotContains(t, edit.source.Palette, "spare")
}

func TestThemeEditGroups(t *testing.T) {
	edit, made := editEmber(t)
	first := &themeRow{kind: rowGroup, index: 0}
	require.NoError(t, edit.set(first, "flame", made))
	groups := edit.source.Colours[themes.GroupsName].([]any)
	assert.Len(t, groups, len(themes.Dark.Groups), "the base's list written out, then changed")
	assert.Equal(t, "flame", groups[0])
	assert.Equal(t, look.Format(themes.Dark.Groups[1]), groups[1])

	require.NoError(t, edit.move(first, 1, made))
	assert.Equal(t, 1, first.index, "the row follows")
	assert.Equal(t, "flame", edit.source.Colours[themes.GroupsName].([]any)[1])

	require.NoError(t, edit.set(&themeRow{kind: rowAddGroup}, "ink", made))
	assert.Len(t, edit.source.Colours[themes.GroupsName], len(themes.Dark.Groups)+1)
	require.NoError(t, edit.clear(first, made))
	assert.Len(t, edit.source.Colours[themes.GroupsName], len(themes.Dark.Groups))

	edit.source.Colours[themes.GroupsName] = []any{"ink"}
	assert.ErrorContains(t, edit.clear(&themeRow{kind: rowGroup}, made), "one group colour at least")
}

func TestThemeEditDirtyIgnoresEmptyMaps(t *testing.T) {
	edit, made := editEmber(t)
	rows := edit.rows(made)
	require.NoError(t, edit.set(rowOf(t, rows, rowColour, "syntax.string"), "ink", made))
	require.NoError(t, edit.clear(rowOf(t, rows, rowColour, "syntax.string"), made))
	assert.False(t, edit.dirty(), "back as it was")
}

// selectRow selects the editor's row for a colour or palette entry.
func selectRow(t *testing.T, application *app, kind themeRowKind, name string) {
	t.Helper()
	editorPage := application.themeEditor
	for index, shown := range editorPage.shown {
		if row := shown.(*themeRow); row.kind == kind && row.name == name {
			application.selectThemeRow(index, 1)
			return
		}
	}
	require.Failf(t, "no row shown", "%v %s", kind, name)
}

// typeInRow edits the selected row to value, as typing and Enter would.
func typeInRow(application *app, value string) {
	application.startThemeEdit()
	application.themeEditor.line.SetText(value)
	application.tryThemeEdit()
	application.acceptThemeEdit()
}

func TestThemeEditor(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	require.True(t, application.applySetting("display.theme", "retro"))
	require.Contains(t, actionNames(application), "Edit the theme, as a copy")

	application.openThemeEditor()
	require.True(t, application.themeEditorOpen())
	editorPage := application.themeEditor
	assert.Equal(t, "retro-copy", editorPage.edit.name, "a built-in theme copied first")
	assert.Equal(t, "Theme retro-copy in the user file", editorPage.title.Label)

	selectRow(t, application, rowColour, "background")
	application.startThemeEdit()
	editorPage.line.SetText("#000080")
	application.tryThemeEdit()
	assert.Equal(t, rgba(color.NRGBA{0, 0, 0x80, 0xff}), rgba(application.theme.Background), "the window follows the typing")
	editorPage.line.SetText("#00008")
	application.tryThemeEdit()
	assert.Contains(t, editorPage.status.Label, "is not a colour", "a mistake says why")
	assert.Equal(t, rgba(color.NRGBA{0, 0, 0x80, 0xff}), rgba(application.theme.Background), "and keeps the last colours")
	application.undoThemeEdit()
	assert.Equal(t, rgba(themes.Retro.Background), rgba(application.theme.Background), "undone")
	assert.False(t, editorPage.edit.dirty())

	application.selectThemeRow(slices.IndexFunc(editorPage.shown, func(entry any) bool { return entry.(*themeRow).kind == rowAddPalette }), 1)
	typeInRow(application, "ink: #101418")
	selectRow(t, application, rowColour, "background")
	typeInRow(application, "ink")
	assert.True(t, editorPage.edit.dirty())
	assert.Equal(t, "Theme retro-copy in the user file · changed", editorPage.title.Label)
	assert.Contains(t, application.themeRowLabel(editorPage.shown[editorPage.selected].(*themeRow)), "ink", "the row shows what was typed")

	application.closeThemeEditorAsked()
	assert.True(t, application.themeEditorOpen(), "changes not saved: asked first")
	assert.Contains(t, editorPage.status.Label, "Changes not saved")
	application.updateThemeEditor() // nothing pressed: still asked
	application.saveThemeEdit()
	assert.Contains(t, editorPage.status.Label, "Saved retro-copy to the user file")
	assert.False(t, editorPage.edit.dirty())
	assert.Contains(t, fileText(t, application.layers[0].Base), "background: ink")
	assert.Equal(t, "#101418", application.settings.Themes["retro-copy"].Palette["ink"], "the settings read again")

	application.closeThemeEditorAsked()
	assert.False(t, application.themeEditorOpen(), "saved: closes at once")
	assert.Equal(t, rgba(color.NRGBA{0x10, 0x14, 0x18, 0xff}), rgba(application.theme.Background), "the theme in use, as saved")
}

func TestThemeEditorDiscards(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	application.openThemeEditor() // dark, copied
	editorPage := application.themeEditor
	selectRow(t, application, rowColour, "text")
	typeInRow(application, "#ff0000")
	assert.Equal(t, rgba(color.NRGBA{0xff, 0, 0, 0xff}), rgba(application.theme.Text), "shown while open")

	application.switchEditedTheme("other")
	assert.Contains(t, editorPage.status.Label, "Save the changes to dark-copy first")
	application.closeThemeEditorAsked()
	application.closeThemeEditorAsked()
	assert.False(t, application.themeEditorOpen())
	assert.Equal(t, rgba(themes.Dark.Text), rgba(application.theme.Text), "dropped: the saved theme again")
	assert.NotContains(t, fileText(t, application.layers[0].Base), "#ff0000")
}

func TestThemesRowOpensTheEditor(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	application.editPageSetting("themes")
	assert.True(t, application.themeEditorOpen())
	application.themesAsYAML()
	assert.False(t, application.themeEditorOpen())
	assert.True(t, application.settingModalOpen(), "the YAML box, behind its button")
}

func TestPickerAfterALineEdit(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	application.openThemeEditor()
	editorPage := application.themeEditor

	selectRow(t, application, rowColour, "text")
	application.startThemeEdit() // a click on the row, not its swatch
	application.openPicker()
	assert.True(t, editorPage.picking, "a line with nothing typed gives way to the picker")
	application.undoThemeEdit()

	application.startThemeEdit()
	editorPage.line.SetText("#123456")
	application.openPicker()
	assert.False(t, editorPage.picking, "what's typed is kept")
	assert.Equal(t, "#123456", editorPage.line.GetText(), "nor dropped")
	assert.NotNil(t, editorPage.editing)
	assert.Contains(t, editorPage.status.Label, "Enter keeps")
}

func TestColourPicker(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	application.openThemeEditor() // dark, copied
	editorPage := application.themeEditor
	application.selectThemeRow(slices.IndexFunc(editorPage.shown, func(entry any) bool { return entry.(*themeRow).kind == rowAddPalette }), 1)
	typeInRow(application, "ink: #406080")
	selectRow(t, application, rowColour, "accent")
	typeInRow(application, "ink")

	selectRow(t, application, rowColour, "text")
	application.openPicker()
	require.True(t, editorPage.picking)
	assert.Same(t, editorPage.picker, editorPage.lineField.Children()[0], "in the line's place")
	picker := editorPage.picker
	assert.Equal(t, "", picker.From(), "text names no palette entry")
	assert.Equal(t, []widgets.Swatch{{Name: "ink", Colour: color.NRGBA{0x40, 0x60, 0x80, 0xff}}}, picker.Palette())
	assert.NotEmpty(t, picker.InUse(), "the colours the rows end up as")
	assert.NotContains(t, picker.InUse(), color.Color(color.NRGBA{0x40, 0x60, 0x80, 0xff}), "ink is offered as a palette entry")

	picker.Set(2, 0.5) // hue
	application.tryThemeEdit()
	assert.Equal(t, look.Format(picker.Picked().Colour()), editorPage.line.GetText(), "a new colour as hex")
	assert.Equal(t, rgba(picker.Picked().Colour()), rgba(application.theme.Text), "the window follows")

	picker.Restart("ink", color.NRGBA{0x40, 0x60, 0x80, 0xff})
	picker.Set(0, picker.Picked().Lightness+0.1)
	assert.Equal(t, "lighten(ink, 10%)", editorPage.line.GetText(), "from a palette entry, the link kept")
	application.acceptThemeEdit()
	assert.False(t, editorPage.picking, "the line back")
	assert.Same(t, editorPage.line, editorPage.lineField.Children()[0])
	assert.Equal(t, "lighten(ink, 10%)", editorPage.edit.source.Colours["text"])

	selectRow(t, application, rowColour, "accent")
	application.openPicker()
	assert.Equal(t, "ink", picker.From(), "a row naming an entry starts from it")
	picker.Set(3, 0.5)
	assert.Equal(t, "alpha(ink, 50%)", editorPage.line.GetText())
	application.undoThemeEdit()
	assert.False(t, editorPage.picking)
	assert.Equal(t, "ink", editorPage.edit.source.Colours["accent"], "Escape drops it")

	selectRow(t, application, rowPalette, "ink")
	application.openPicker()
	assert.Empty(t, picker.Palette(), "an entry can't start from itself")
	picker.Set(0, 0.9)
	assert.Equal(t, "ink: "+look.Format(picker.Picked().Colour()), editorPage.line.GetText(), "a palette entry keeps its name")
	application.undoThemeEdit()

	selectRow(t, application, rowFade, "")
	application.openPicker()
	assert.False(t, editorPage.picking, "fade is no colour")
	assert.Contains(t, editorPage.status.Label, "Only colours are picked")
}

func TestThemeEditStyles(t *testing.T) {
	edit, made := editEmber(t)
	rows := edit.rows(made)
	keyword := rowOf(t, rows, rowStyle, "syntax.keyword")
	_, own := edit.text(keyword)
	assert.False(t, own)
	rowOf(t, rows, rowStyle, "syntax.punctuation") // the later kinds too

	require.NoError(t, edit.set(keyword, "bold italic", made))
	made, err := edit.make()
	require.NoError(t, err)
	assert.Equal(t, look.Bold|look.Italic, made.CodeStyle(syntax.Keyword, syntax.Keyword))
	assert.ErrorContains(t, edit.set(keyword, "heavy", made), "not a style")
	require.NoError(t, edit.clear(keyword, made))
	assert.False(t, edit.dirty(), "cleared: as it was")
}

func TestThemeEditEffect(t *testing.T) {
	edit, made := editEmber(t)
	rows := edit.rows(made)
	name := rowOf(t, rows, rowEffect, "name")
	tint := rowOf(t, rows, rowEffect, "tint")
	assert.ErrorContains(t, edit.set(tint, "flame", made), "name an effect", "a tint needs an effect")

	require.NoError(t, edit.set(name, "glow", made))
	require.NoError(t, edit.set(tint, "flame", made))
	made, err := edit.make()
	require.NoError(t, err)
	assert.Equal(t, "glow", made.Effect.Name)
	assert.Contains(t, usersOf(edit.source, "flame"), "effect.tint", "the tint uses the palette")

	require.NoError(t, edit.set(rowOf(t, rows, rowPalette, "flame"), "fire: #ff8a3d", made))
	assert.Equal(t, "fire", must(edit.text(tint)), "renamed in the tint too")

	require.NoError(t, edit.clear(tint, made))
	require.NoError(t, edit.clear(name, made))
	assert.Nil(t, edit.source.Effect, "nothing left: no effect")
	_, ok := themeRowColour(tint, made)
	assert.True(t, ok, "a tint has a swatch, so it can be picked")
}

func TestThemeEditorCopiesOnceAndSavePicks(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	require.True(t, application.applySetting("display.theme", "retro"))
	application.openThemeEditor()
	editorPage := application.themeEditor
	require.Equal(t, "retro-copy", editorPage.edit.name)
	assert.Equal(t, "retro", application.settings.Display.Theme, "a copy isn't picked until it is saved")
	application.closeThemeEditor()

	application.openThemeEditor()
	assert.Equal(t, "retro-copy", editorPage.edit.name, "the unchanged copy again, not another")
	assert.NotContains(t, application.settings.Themes, "retro-copy-2")

	selectRow(t, application, rowColour, "background")
	typeInRow(application, "#000080")
	application.saveThemeEdit()
	assert.Contains(t, editorPage.status.Label, "and in use")
	assert.Equal(t, "retro-copy", application.settings.Display.Theme, "saved: picked")

	application.switchEditedTheme("retro")
	assert.Equal(t, "retro-copy-2", editorPage.edit.name, "the copy changed: a new one")
	application.switchEditedTheme("dark")
	assert.Equal(t, "dark-copy", editorPage.edit.name)
	application.closeThemeEditor()
	assert.Equal(t, rgba(color.NRGBA{0, 0, 0x80, 0xff}), rgba(application.theme.Background), "closed: the theme saved and picked")
}

func TestThemeEditorSavesTo(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	application.openThemeEditor() // dark, copied to the user file
	editorPage := application.themeEditor
	require.Len(t, editorPage.targets, len(application.layers), "a Save to button per settings file")
	assert.Equal(t, application.layerIndex("user"), editorPage.target, "where the copy is")

	private := application.layerIndex("private")
	application.chooseThemeTarget(private)
	assert.Contains(t, editorPage.status.Label, "to the private file")
	application.saveThemeEdit()
	assert.Contains(t, fileText(t, application.layers[private].Base), "dark-copy")
	assert.Equal(t, "dark-copy", application.settings.Display.Theme, "picked there")
	assert.Contains(t, editorPage.status.Label, "Saved dark-copy to the private file, and in use")

	application.closeThemeEditor()
	application.openThemeEditor()
	assert.Equal(t, private, editorPage.target, "opened again: where it is defined last")
	application.chooseThemeTarget(application.layerIndex("user"))
	application.saveThemeEdit()
	assert.Contains(t, editorPage.status.Label, "the private file defines it too, and wins")
}
