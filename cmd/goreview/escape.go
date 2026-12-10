package main

import (
	"github.com/wolfgarnet/goreview/coreframe"
)

// registerEscapes adds what Escape closes, first taker first. What the
// reviewer is typing in goes before a panel, and a panel before a mark on
// the code. With none open, a second Escape quits.
func (app *app) registerEscapes() {
	for _, handler := range []func() bool{
		coreframe.Closes(func() bool { return app.view.MenuOpen() }, func() { app.view.CloseMenu() }),
		coreframe.Closes(func() bool { return app.editor.isOpen() }, func() { app.finishNote("", false) }),
		coreframe.Closes(app.replyOpen, func() { app.finishReply("", false) }),
		coreframe.Closes(func() bool { return app.search.open }, app.closeSearch),
		// A question under way is stopped, not closed: the panel stays.
		coreframe.Closes(func() bool { return app.asker.running }, app.stopAsk),
		coreframe.Closes(func() bool { return app.grouper != nil && app.grouper.running }, app.stopGrouping),
		coreframe.Closes(func() bool { return app.asker.open }, app.closeAsk),
		coreframe.Closes(app.pullListOpen, app.closePullList),
		coreframe.Closes(app.sendOpen, app.closeSend),
		coreframe.Closes(app.descriptionOpen, app.closeDescription),
		coreframe.Closes(app.discussionOpen, app.closeDiscussion),
		coreframe.Closes(func() bool { return app.navigator.panelOpen }, app.closeReferences),
		// Search highlights brought back by F3.
		coreframe.Closes(func() bool { return app.view.SearchActive() }, func() { app.view.SetSearch("") }),
		coreframe.Closes(func() bool { return app.view.HasSelection() }, func() { app.view.ClearSelection() }),
	} {
		app.window.AddEscape(handler)
	}
}
