package main

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// escapeHandler closes one thing on Escape, if it is open, and says
// whether it did.
type escapeHandler func() bool

// closes is a handler that runs close when open says so.
func closes(open func() bool, close func()) escapeHandler {
	return func() bool {
		if !open() {
			return false
		}
		close()
		return true
	}
}

// registerEscapes lists what Escape closes, first taker first. The order
// is by priority, not by what opened last: what the reviewer is typing in
// goes before a panel, and a panel before a mark on the code.
func (app *app) registerEscapes() {
	app.escapes = []escapeHandler{
		closes(func() bool { return app.view.MenuOpen() }, func() { app.view.CloseMenu() }),
		closes(func() bool { return app.editor.isOpen() }, func() { app.finishNote("", false) }),
		closes(app.replyOpen, func() { app.finishReply("", false) }),
		closes(func() bool { return app.search.open }, app.closeSearch),
		// A question under way is stopped, not closed: the panel stays.
		closes(func() bool { return app.asker.running }, app.stopAsk),
		closes(func() bool { return app.grouper != nil && app.grouper.running }, app.stopGrouping),
		closes(func() bool { return app.asker.open }, app.closeAsk),
		closes(app.pullListOpen, app.closePullList),
		closes(app.sendOpen, app.closeSend),
		closes(app.descriptionOpen, app.closeDescription),
		closes(app.discussionOpen, app.closeDiscussion),
		closes(func() bool { return app.navigator.panelOpen }, app.closeReferences),
		// Search highlights brought back by F3.
		closes(func() bool { return app.view.SearchActive() }, func() { app.view.SetSearch("") }),
		closes(func() bool { return app.view.HasSelection() }, func() { app.view.ClearSelection() }),
	}
}

// handleEscape gives Escape to the first handler that takes it, and with
// none, quits on a second press within quitWindow, reported as true. It
// runs before the UI updates, so one press closes one thing: were the view
// to handle it too, cancelling the editor would let the same press reach
// the view and quit. Quitting loses nothing, since checks and notes are
// saved as they are made.
func (app *app) handleEscape() bool {
	if !inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return false
	}
	if app.escapeTaken() {
		app.quitArmed = time.Time{}
		return false
	}
	if time.Since(app.quitArmed) < quitWindow {
		return true
	}
	app.quitArmed = time.Now()
	app.notices.Notify("Press esc again to quit · ctrl+q quits at once")
	return false
}

// escapeTaken runs the handlers in order until one takes the press.
func (app *app) escapeTaken() bool {
	for _, handler := range app.escapes {
		if handler() {
			return true
		}
	}
	return false
}

// quitWindow is how soon a second Escape must follow to quit.
const quitWindow = 2 * time.Second
