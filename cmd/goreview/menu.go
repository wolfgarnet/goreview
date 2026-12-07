package main

import (
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/review"
)

// contextMenu gives the entries for a right-click, most specific first.
// The menu takes the keys from a text input that has them, except the note
// editor's, which it leaves alone.
func (app *app) contextMenu(target codeview.Target) []codeview.MenuItem {
	if app.editor.isOpen() {
		return nil
	}
	app.asker.input.Focus(false)
	app.search.input.Focus(false)
	if app.pullListOpen() {
		app.pull.list.input.Focus(false)
	}
	var items []codeview.MenuItem
	if target.File != nil && target.Change >= 0 && target.Change < len(target.File.Changes) {
		items = append(items, app.changeItems(target.File, target.Change, target.Selection)...)
	}
	return items
}

// changeItems are the entries for a change: asking about it, then what its
// keys do.
func (app *app) changeItems(file *review.File, change int, selection string) []codeview.MenuItem {
	items := []codeview.MenuItem{
		{Label: "Explain this change", Action: func() { app.askNow(file, change, selection, app.explain.Change) }},
		{Label: "Ask about this change…", Hint: "a", Action: func() { app.startAsk(file, change, selection) }},
	}
	for _, quick := range app.quick {
		items = append(items, codeview.MenuItem{Label: quick.Label, Action: func() { app.askNow(file, change, selection, quick.Question) }})
	}
	items = append(items, codeview.MenuItem{Separator: true})
	if file.Checked[change] {
		items = append(items, codeview.MenuItem{Label: "Mark unreviewed", Hint: "Space", Action: func() { app.view.SetChecked(change, false) }})
	} else {
		items = append(items, codeview.MenuItem{Label: "Mark reviewed", Hint: "Space", Action: func() { app.view.SetChecked(change, true) }})
	}
	note := "Write note"
	if file.Notes[change] != "" {
		note = "Edit note"
	}
	items = append(items,
		codeview.MenuItem{Label: note, Hint: "c", Action: func() { app.editNote(file, change) }},
		codeview.MenuItem{Label: "Copy as Markdown", Hint: "Ctrl+Shift+C", Action: func() { app.view.CopyChange(change) }},
	)
	return items
}

// askNow asks a question about a change at once, in a fresh conversation,
// the answer streaming into the Ask panel.
func (app *app) askNow(file *review.File, change int, selection string, question string) {
	panel := app.asker
	if panel.running {
		app.view.Notify("Still answering — Escape stops it")
		return
	}
	if panel.agentErr != nil {
		app.view.Notify(panel.agentErr.Error())
		return
	}
	app.resetAsk()
	app.startAsk(file, change, selection)
	app.submitQuestion(question)
}
