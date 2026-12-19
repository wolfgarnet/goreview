package main

import (
	"github.com/wolfgarnet/pixframe"
)

// registerEscapes adds what Escape closes, first taker first. What the
// reviewer is typing in goes before a panel, and a panel before a mark on
// the code. With none open, a second Escape quits.
func (app *app) registerEscapes() {
	for _, handler := range []func() bool{
		pixframe.Closes(func() bool { return app.view.MenuOpen() }, func() { app.view.CloseMenu() }),
		pixframe.Closes(func() bool { return app.editor.isOpen() }, func() { app.finishNote("", false) }),
		pixframe.Closes(app.replyOpen, func() { app.finishReply("", false) }),
		pixframe.Closes(func() bool { return app.search.open }, app.closeSearch),
		// A question under way is stopped, not closed: the panel stays.
		pixframe.Closes(func() bool { return app.asker.running }, app.stopAsk),
		pixframe.Closes(func() bool { return app.grouper != nil && app.grouper.running }, app.stopGrouping),
		pixframe.Closes(func() bool { return app.asker.open }, app.closeAsk),
		pixframe.Closes(app.pullListOpen, app.closePullList),
		pixframe.Closes(app.sendOpen, app.closeSend),
		pixframe.Closes(app.descriptionOpen, app.closeDescription),
		pixframe.Closes(app.discussionOpen, app.closeDiscussion),
		pixframe.Closes(func() bool { return app.navigator.panelOpen }, app.closeReferences),
		pixframe.Closes(app.historyOpen, app.closeHistory),
		// Search highlights brought back by F3.
		pixframe.Closes(func() bool { return app.view.SearchActive() }, func() { app.view.SetSearch("") }),
		pixframe.Closes(func() bool { return app.view.HasSelection() }, func() { app.view.ClearSelection() }),
	} {
		app.window.AddEscape(handler)
	}
}
