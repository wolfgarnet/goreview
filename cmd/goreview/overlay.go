package main

import (
	stdimage "image"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// registerOverlays adds goreview's overlays, lowest first. The setting
// modal and the theme editor open from the settings page, so they lie over
// it; help and the command line open only from the window.
func (app *app) registerOverlays() {
	window := app.window
	window.AddOverlay(pixframe.Overlay{
		Open:    app.settingsPageOpen,
		Update:  app.updateSettingsPage,
		Draw:    app.drawSettingsPage,
		TextBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(app.settingsPage.ui.Container, point) },
	})
	window.AddOverlay(pixframe.Overlay{
		Open:    app.themeEditorOpen,
		Update:  app.updateThemeEditor,
		Draw:    app.drawThemeEditor,
		TextBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(app.themeEditor.ui.Container, point) },
	})
	window.AddOverlay(pixframe.Overlay{
		Open:    app.settingModalOpen,
		Update:  app.updateSettingModal,
		Draw:    app.drawSettingModal,
		TextBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(app.settingModal.ui.Container, point) },
	})
	window.AddOverlay(pixframe.Overlay{
		Open:   app.groupOverviewOpen,
		Update: app.updateGroupOverview,
		Draw:   app.drawGroupOverview,
	})
	window.AddOverlay(pixframe.Overlay{
		Open:   app.activityOpen,
		Update: app.updateActivity,
		Draw:   app.drawActivity,
		Cursor: func(point stdimage.Point) pixframe.Cursor {
			if app.activity == nil {
				return pixframe.CursorDefault
			}
			return app.activity.chart.CursorAt(point)
		},
	})
	// A name or an address, over the setting modal or the activity.
	app.valuePrompt.Register(window)
	app.popup.Register(window) // the activity's measure opens over it
	app.helpPage.Register(window)
	window.AddOverlay(pixframe.Overlay{
		Open:    app.commandLineOpen,
		Update:  app.updateCommandLine,
		Draw:    app.drawCommandLine,
		TextBox: func(point stdimage.Point) bool { return point.In(app.commands.input.GetWidget().Rect) },
	})
	app.details.Register(window) // over everything: it opens from the others
	window.AddOpener(func(typing bool) {
		if app.commands != nil {
			app.watchCommandKeys(typing)
		}
	})
}

// registerKeyTakers adds the panels that take the keys while a box in
// them has the focus.
func (app *app) registerKeyTakers() {
	for _, takes := range []func() bool{
		func() bool { return app.editor.isOpen() },
		app.searchHasKeys,
		app.askHasKeys,
		app.pullListHasKeys,
		app.sendHasKeys,
		app.replyHasKeys,
	} {
		app.window.AddKeyTaker(takes)
	}
}
