package main

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/goreview/textedit/editor"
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
		over = textBoxAt(app.settingModal.ui.Container, point)
	case app.settingsPageOpen():
		over = textBoxAt(app.settingsPage.ui.Container, point)
	case app.helpPageOpen():
		over = textBoxAt(app.helpPage.ui.Container, point)
	case app.commands != nil && app.commands.open:
		// The window's UI waits meanwhile, so nothing puts the arrow back.
		input.SetCursorShape(input.CURSOR_DEFAULT)
		over = point.In(app.commands.input.GetWidget().Rect)
	case app.ui != nil:
		over = textBoxAt(app.ui.Container, point)
	}
	if over {
		input.SetCursorShape(input.CURSOR_TEXT)
	}
}

// textBoxAt says a text box shown in the tree under root is at a point. A
// panel closed is out of the tree, so only what shows is looked at.
func textBoxAt(root widget.PreferredSizeLocateableWidget, point stdimage.Point) bool {
	if !root.GetWidget().IsVisible() {
		return false
	}
	switch root.(type) {
	case *widget.TextInput, *editor.Editor:
		return point.In(root.GetWidget().Rect)
	}
	parent, ok := root.(interface {
		Children() []widget.PreferredSizeLocateableWidget
	})
	if !ok {
		return false
	}
	for _, child := range parent.Children() {
		if textBoxAt(child, point) {
			return true
		}
	}
	return false
}
