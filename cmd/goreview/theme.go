package main

import (
	"fmt"
	"image/color"
	"maps"
	"slices"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/themes"
)

// startTheme colours the window with theme, through a live copy, so it can
// switch later.
func (app *app) startTheme(theme themes.Theme) {
	app.palette = theme
	app.theme = app.palette.Live()
	// The parts draw with the lists' face; Go Mono, so it is monospaced too.
	app.kit = widgets.Kit{Theme: &app.theme.Theme, Scale: app.scale, Text: app.face}
}

// switchTheme colours the window with another theme, keeping everything
// else as it is. Colours made into widgets read the theme in use when
// drawn; only text with colours written into it, Markdown, is set again.
func (app *app) switchTheme(theme themes.Theme) {
	app.palette = theme
	if app.view != nil {
		app.view.SetTheme(theme)
	}
	if app.asker != nil {
		app.asker.dirty = true
	}
	if app.discussion != nil && app.pull != nil {
		if entry, ok := app.discussion.list.SelectedEntry().(*discussionEntry); ok {
			app.showDetail(entry)
		} else {
			app.discussion.area.SetText(app.discussionHint())
		}
	}
	if app.sender != nil && app.sender.open {
		app.sender.area.SetText(app.sender.plan.preview(app.theme))
	}
	if app.pull != nil && app.pull.area != nil {
		app.showDescription()
	}
	// Marks in the lists have their colour written into the label.
	for _, list := range []*widget.List{app.list, app.pickerList()} {
		if list == nil {
			continue
		}
		for _, entry := range list.Entries() {
			list.UpdateEntry(entry)
		}
	}
}

func (app *app) pickerList() *widget.List {
	if app.picker == nil {
		return nil
	}
	return app.picker.list
}

// copyTheme writes the theme in use into the user file under a free name,
// and picks it there: a theme of your own, for every repository, to change
// on the settings page, under themes. A built-in theme is written with every colour; one of
// yours as written, palette and expressions too.
func (app *app) copyTheme() {
	index := app.layerIndex("user")
	if index < 0 {
		app.notices.Notify("There is no user settings file to copy the theme to")
		return
	}
	current := app.settings.Display.Theme
	name := app.freeCopyName(current)
	// One of ours is copied as written, so it edits the same way; a
	// built-in one with every colour, so all the names are there.
	var err error
	if own, ok := app.settings.Themes[current]; ok {
		err = config.AddOwnTheme(app.layers, index, name, own)
	} else {
		err = config.AddTheme(app.layers, index, name, current, app.palette, true)
	}
	if err != nil {
		app.notices.Notify("Copying the theme failed: " + err.Error())
		return
	}
	// The file decides again, as after a save on the page.
	delete(app.runSettings, "display.theme")
	if app.settingsPage != nil {
		app.readSettingsFiles()
	}
	if err := app.reloadSettings(); err != nil {
		app.notices.Notify("Copied the theme, but the settings don't load: " + err.Error())
		return
	}
	if app.settingsPageOpen() {
		page := app.settingsPage
		page.list.SetEntries(page.shown) // labels again
		app.selectSetting(page.selected)
	}
	notice := "Copied " + current + " to " + name + " in the user file, and picked it · change its colours on the settings page, under themes"
	if source := app.settingSource("display.theme"); app.settingsPage != nil && source != "user" {
		// A file above picks a theme too, and goes on deciding it.
		notice = "Copied " + current + " to " + name + " in the user file · " + source + " still picks display.theme: remove it there to use the copy"
	}
	app.notices.Notify(notice)
}

// freeCopyName is a name for a copy of a theme that no theme has yet.
func (app *app) freeCopyName(current string) string {
	names := app.settings.ThemeNames()
	name := current + "-copy"
	for number := 2; slices.Contains(names, name); number++ {
		name = fmt.Sprintf("%s-copy-%d", current, number)
	}
	return name
}

// unchangedCopy is a theme of the reviewer's own that looks just as a
// built-in theme does, to edit instead of copying it again.
func (app *app) unchangedCopy(builtin string) (string, bool) {
	look := themes.Builtin[builtin]
	for _, name := range slices.Sorted(maps.Keys(app.settings.Themes)) {
		base := app.settings.Themes[name].Base
		if base != builtin && !(base == "" && builtin == themes.Names[0]) {
			continue
		}
		if made, err := app.settings.ThemeNamed(name); err == nil && sameLook(made, look) {
			return name, true
		}
	}
	return "", false
}

// sameLook says whether two themes draw the window alike: every colour,
// the group colours, fade, styles and effect.
func sameLook(one themes.Theme, other themes.Theme) bool {
	same := func(first color.Color, second color.Color) bool {
		if first == nil || second == nil {
			return first == nil && second == nil
		}
		return color.NRGBAModel.Convert(first) == color.NRGBAModel.Convert(second)
	}
	for _, name := range themes.ColourNames() {
		first, _ := one.Colour(name)
		second, _ := other.Colour(name)
		if !same(first, second) {
			return false
		}
	}
	if len(one.Groups) != len(other.Groups) {
		return false
	}
	for index := range one.Groups {
		if !same(one.Groups[index], other.Groups[index]) {
			return false
		}
	}
	return one.Fade == other.Fade && maps.Equal(one.Styles, other.Styles) &&
		one.Effect.Name == other.Effect.Name && one.Effect.Strength == other.Effect.Strength &&
		same(one.Effect.Tint, other.Effect.Tint)
}

// editBuiltin edits a built-in theme by a copy of it: one the reviewer
// has and hasn't changed, else a new one in the user file, not picked
// until it is saved.
func (app *app) editBuiltin(builtin string) {
	if name, ok := app.unchangedCopy(builtin); ok {
		app.editTheme(name)
		app.themeEditorNotice("Editing " + name + ", your copy of " + builtin + " · Ctrl+S saves it and uses it")
		return
	}
	index := app.layerIndex("user")
	if index < 0 {
		app.themeEditorNotice("There is no user settings file for a copy of " + builtin)
		return
	}
	name := app.freeCopyName(builtin)
	if err := config.AddTheme(app.layers, index, name, builtin, themes.Builtin[builtin], false); err != nil {
		app.themeEditorNotice("Copying " + builtin + " failed: " + err.Error())
		return
	}
	if app.settingsPage != nil {
		app.readSettingsFiles()
	}
	if err := app.reloadSettings(); err != nil {
		app.themeEditorNotice("Copied " + builtin + ", but the settings don't load: " + err.Error())
		return
	}
	app.editTheme(name)
	app.themeEditorNotice("Copied " + builtin + " to " + name + " in the user file · Ctrl+S saves it and uses it")
}

// themeEditorNotice says something in the editor's status when it is
// open, else at the foot of the window.
func (app *app) themeEditorNotice(text string) {
	if app.themeEditorOpen() {
		app.setThemeEditorText(app.themeEditor.status, text)
		return
	}
	app.notices.Notify(text)
}
