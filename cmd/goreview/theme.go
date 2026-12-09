package main

import (
	"fmt"
	"slices"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/themes"
)

// startTheme colours the window with theme, through a live copy, so it can
// switch later.
func (app *app) startTheme(theme themes.Theme) {
	app.palette = theme
	app.theme = app.palette.Live()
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
		app.view.Notify("There is no user settings file to copy the theme to")
		return
	}
	current := app.settings.Display.Theme
	names := app.settings.ThemeNames()
	name := current + "-copy"
	for number := 2; slices.Contains(names, name); number++ {
		name = fmt.Sprintf("%s-copy-%d", current, number)
	}
	// One of ours is copied as written, so it edits the same way; a
	// built-in one with every colour, so all the names are there.
	var err error
	if own, ok := app.settings.Themes[current]; ok {
		err = config.AddOwnTheme(app.layers, index, name, own)
	} else {
		err = config.AddTheme(app.layers, index, name, current, app.palette)
	}
	if err != nil {
		app.view.Notify("Copying the theme failed: " + err.Error())
		return
	}
	// The file decides again, as after a save on the page.
	delete(app.runSettings, "display.theme")
	if app.settingsPage != nil {
		app.readSettingsFiles()
	}
	if err := app.reloadSettings(); err != nil {
		app.view.Notify("Copied the theme, but the settings don't load: " + err.Error())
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
	app.view.Notify(notice)
}
