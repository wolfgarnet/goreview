package main

import (
	stdimage "image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/github"
)

// replyPlaceholder is what the reply row says while empty. Unlike a note,
// a click elsewhere doesn't send: what is sent is public.
const replyPlaceholder = "Write a reply — Enter sends it to GitHub, Shift+Enter adds a line, Escape cancels"

// replyEditor is the row under the code where a reply to a thread is
// written; replyTo is the thread, nil while closed.
type replyEditor struct {
	*noteEditor
	replyTo *github.Thread
}

func (app *app) newReplyEditor(face *text.Face) {
	app.replier = &replyEditor{}
	app.replier.noteEditor = app.newNoteEditor(face, replyPlaceholder, func(reply string) { app.finishReply(reply, true) })
}

// threadItems are the entries for a thread's row: reply, and resolve or
// unresolve. Check messages have none.
func (app *app) threadItems(key string) []codeview.MenuItem {
	pull := app.pull
	if pull == nil {
		return nil
	}
	thread, ok := pull.threads[key]
	if !ok || thread.ID == "" {
		return nil
	}
	return app.threadActions(thread)
}

// threadActions are what can be done with a thread, under its line or in
// the Discussion panel: reply, resolve or unresolve, and ask the AI.
func (app *app) threadActions(thread github.Thread) []codeview.MenuItem {
	items := []codeview.MenuItem{{Label: "Reply…", Action: func() { app.openReply(thread) }}}
	if thread.Resolved {
		items = append(items, codeview.MenuItem{Label: "Unresolve thread", Action: func() { app.resolveThread(thread, false) }})
	} else {
		items = append(items, codeview.MenuItem{Label: "Resolve thread", Action: func() { app.resolveThread(thread, true) }})
	}
	asked := app.threadTarget(thread)
	return append(items,
		codeview.MenuItem{Separator: true},
		codeview.MenuItem{Label: "Explain this thread", Action: func() { app.askNowAbout(asked, app.explain.Thread) }},
		codeview.MenuItem{Label: "Ask about this thread…", Action: func() { app.startAskAbout(asked) }},
	)
}

// openReply opens the reply row on a thread.
func (app *app) openReply(thread github.Thread) {
	replier := app.replier
	if !app.replyOpen() && !replier.removePending {
		app.right.AddChild(replier.row)
	}
	replier.removePending = false
	replier.replyTo = &thread
	author := "the thread"
	if len(thread.Comments) > 0 {
		author = thread.Comments[0].Author
	}
	replier.label.Label = "Reply to " + author
	replier.input.SetText("")
	replier.focusPending = true
}

func (app *app) replyOpen() bool { return app.replier != nil && app.replier.replyTo != nil }

// finishReply sends the reply, or with send false drops it. An empty reply
// sends nothing.
func (app *app) finishReply(reply string, send bool) {
	if !app.replyOpen() {
		return
	}
	thread := *app.replier.replyTo
	app.replier.replyTo = nil
	app.replier.input.Focus(false)
	app.replier.removePending = true
	if !send || reply == "" {
		return
	}
	client := app.pull.client
	app.window.RunBlocked("Sending the reply",
		func() error { return client.Reply(thread.ID, reply) },
		func(err error) {
			if err != nil {
				app.notices.SetProblem("Reply not sent: " + err.Error())
				return
			}
			app.notices.Notify("Reply sent")
			app.readDiscussion()
		})
}

// updateReply runs before the UI each tick, as updateEditor does for notes,
// except a click elsewhere only takes the keys away.
func (app *app) updateReply() {
	replier := app.replier
	if replier == nil {
		return
	}
	if replier.removePending {
		app.right.RemoveChild(replier.row)
		replier.removePending = false
	}
	if !app.replyOpen() {
		return
	}
	if replier.focusPending {
		replier.input.Focus(true)
		replier.focusPending = false
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		inside := stdimage.Pt(ebiten.CursorPosition()).In(replier.row.GetWidget().Rect)
		replier.input.Focus(inside)
	}
}

// replyHasKeys reports whether typing goes to the reply.
func (app *app) replyHasKeys() bool {
	return app.replyOpen() && (app.replier.focusPending || app.replier.input.IsFocused())
}

// resolveThread resolves a thread, or unresolves it, then reads the
// threads again.
func (app *app) resolveThread(thread github.Thread, resolved bool) {
	client := app.pull.client
	message, done := "Resolving the thread", "Thread resolved"
	if !resolved {
		message, done = "Unresolving the thread", "Thread unresolved"
	}
	app.window.RunBlocked(message,
		func() error { return client.Resolve(thread.ID, resolved) },
		func(err error) {
			if err != nil {
				app.notices.SetProblem(message + " failed: " + err.Error())
				return
			}
			app.notices.Notify(done)
			app.readDiscussion()
		})
}
