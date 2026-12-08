package main

import (
	"github.com/wolfgarnet/goreview/codeview"
)

// startTheme colours the window with theme, through a live copy, so it can
// switch later.
func (app *app) startTheme(theme codeview.Theme) {
	app.palette = theme
	app.theme = app.palette.Live()
}

// switchTheme colours the window with another theme, keeping everything
// else as it is. Colours made into widgets read the theme in use when
// drawn; only text with colours written into it, Markdown, is set again.
func (app *app) switchTheme(theme codeview.Theme) {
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
}
