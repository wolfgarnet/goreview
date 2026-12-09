package main

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/input"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

// updateTextCursor asks for the text cursor over a box text is typed in,
// in whatever is on top: the setting modal, the settings page, the help,
// the command line, or the window. The UI puts the cursor back to the
// arrow on each update and sets, when it draws, the shape last asked for:
// so this runs every tick, after the UI's update.
func (app *app) updateTextCursor() {
	point := stdimage.Pt(ebiten.CursorPosition())
	var over bool
	switch {
	case app.settingModalOpen():
		over = widgets.TextBoxAt(app.settingModal.ui.Container, point)
	case app.settingsPageOpen():
		over = widgets.TextBoxAt(app.settingsPage.ui.Container, point)
	case app.helpPageOpen():
		over = widgets.TextBoxAt(app.helpPage.ui.Container, point)
	case app.commands != nil && app.commands.open:
		// The window's UI waits meanwhile, so nothing puts the arrow back.
		input.SetCursorShape(input.CURSOR_DEFAULT)
		over = point.In(app.commands.input.GetWidget().Rect)
	case app.ui != nil:
		over = widgets.TextBoxAt(app.ui.Container, point)
	}
	if over {
		input.SetCursorShape(input.CURSOR_TEXT)
	}
}
