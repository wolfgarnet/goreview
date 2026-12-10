package main

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/input"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

// overlay is drawn over the window with input of its own: a page, a modal,
// the command line. While one is open the window waits, but the polls run.
type overlay struct {
	open func() bool
	// update runs instead of the window's update while this is the top
	// overlay open.
	update func()
	draw   func(screen *ebiten.Image)
	// textBox says whether a point is on a box text is typed in, for the
	// text cursor.
	textBox func(point stdimage.Point) bool
}

// overlays are kept in the order they are drawn, lowest first. The top one
// open takes the input. The order is fixed rather than the order they
// opened in: the setting modal and the theme editor open from the settings
// page and so always lie over it.
func (app *app) registerOverlays() {
	app.overlays = []overlay{
		{
			open:    app.settingsPageOpen,
			update:  app.updateSettingsPage,
			draw:    app.drawSettingsPage,
			textBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(app.settingsPage.ui.Container, point) },
		},
		{
			open:    app.themeEditorOpen,
			update:  app.updateThemeEditor,
			draw:    app.drawThemeEditor,
			textBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(app.themeEditor.ui.Container, point) },
		},
		{
			open:    app.settingModalOpen,
			update:  app.updateSettingModal,
			draw:    app.drawSettingModal,
			textBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(app.settingModal.ui.Container, point) },
		},
		{
			open:    app.helpPageOpen,
			update:  app.updateHelpPage,
			draw:    app.drawHelpPage,
			textBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(app.helpPage.ui.Container, point) },
		},
		{
			open:    app.commandLineOpen,
			update:  app.updateCommandLine,
			draw:    app.drawCommandLine,
			textBox: func(point stdimage.Point) bool { return point.In(app.commands.input.GetWidget().Rect) },
		},
	}
}

// topOverlay is the highest overlay open, or nil.
func (app *app) topOverlay() *overlay {
	for index := len(app.overlays) - 1; index >= 0; index-- {
		if app.overlays[index].open() {
			return &app.overlays[index]
		}
	}
	return nil
}

// drawOverlays draws the overlays open, lowest first.
func (app *app) drawOverlays(screen *ebiten.Image) {
	for _, layer := range app.overlays {
		if layer.open() {
			layer.draw(screen)
		}
	}
}

// takesKeys says whether typing goes somewhere other than the window's
// keys: an overlay, or a panel with a text box focused.
func (app *app) takesKeys() bool {
	if app.topOverlay() != nil {
		return true
	}
	for _, takes := range app.keyTakers {
		if takes() {
			return true
		}
	}
	return false
}

// registerKeyTakers lists the panels that take the keys while a box in
// them has the focus.
func (app *app) registerKeyTakers() {
	app.keyTakers = []func() bool{
		func() bool { return app.editor.isOpen() },
		app.searchHasKeys,
		app.askHasKeys,
		app.pullListHasKeys,
		app.sendHasKeys,
		app.replyHasKeys,
	}
}

// updateTextCursor asks for the text cursor over a box text is typed in,
// in the top overlay open, or else the window. The UI puts the cursor back
// to the arrow on each update and sets, when it draws, the shape last
// asked for: so this runs every tick, after the UI's update.
func (app *app) updateTextCursor() {
	point := stdimage.Pt(ebiten.CursorPosition())
	var over bool
	switch top := app.topOverlay(); {
	case top != nil:
		over = top.textBox(point)
	case app.ui != nil:
		over = widgets.TextBoxAt(app.ui.Container, point)
	}
	if over {
		input.SetCursorShape(input.CURSOR_TEXT)
	}
}
