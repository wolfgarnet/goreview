package main

import (
	"fmt"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/scope"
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
	var ai, actions []codeview.MenuItem
	// The quick questions ask about the most specific target.
	var quickTarget *askTarget
	if target.File != nil && target.Change >= 0 && target.Change < len(target.File.Changes) {
		change := app.changeTarget(target.File, target.Change, target.Selection)
		ai = append(ai,
			codeview.MenuItem{Label: "Explain this change", Action: func() { app.askNowAbout(change, app.explain.Change) }},
			codeview.MenuItem{Label: "Ask about this change…", Hint: "a", Action: func() { app.startAskAbout(change) }},
		)
		quickTarget = &change
		actions = app.changeActions(target.File, target.Change)
	}
	if unit, ok := app.unitTarget(target); ok {
		ai = append(ai,
			codeview.MenuItem{Label: "Explain " + unit.name, Action: func() { app.askNowAbout(unit.askTarget, app.explain.Unit) }},
			codeview.MenuItem{Label: "Ask about " + unit.name + "…", Action: func() { app.startAskAbout(unit.askTarget) }},
		)
		if quickTarget == nil {
			quickTarget = &unit.askTarget
		}
	}
	if quickTarget != nil {
		asked := *quickTarget
		for _, quick := range app.quick {
			ai = append(ai, codeview.MenuItem{Label: quick.Label, Action: func() { app.askNowAbout(asked, quick.Question) }})
		}
	}
	items := ai
	if len(actions) > 0 {
		if len(items) > 0 {
			items = append(items, codeview.MenuItem{Separator: true})
		}
		items = append(items, actions...)
	}
	return items
}

// changeActions are what a change's keys do: mark, note, copy.
func (app *app) changeActions(file *review.File, change int) []codeview.MenuItem {
	var items []codeview.MenuItem
	if file.Checked[change] {
		items = append(items, codeview.MenuItem{Label: "Mark unreviewed", Hint: "Space", Action: func() { app.view.SetChecked(change, false) }})
	} else {
		items = append(items, codeview.MenuItem{Label: "Mark reviewed", Hint: "Space", Action: func() { app.view.SetChecked(change, true) }})
	}
	note := "Write note"
	if file.Notes[change] != "" {
		note = "Edit note"
	}
	return append(items,
		codeview.MenuItem{Label: note, Hint: "c", Action: func() { app.editNote(file, change) }},
		codeview.MenuItem{Label: "Copy as Markdown", Hint: "Ctrl+Shift+C", Action: func() { app.view.CopyChange(change) }},
	)
}

// unitAsk is a unit of code as a target, with its name for the menu.
type unitAsk struct {
	askTarget
	name string
}

// unitTarget is the code unit around the line right-clicked: from the old
// file for a removed line, else the new. A line in no unit gives none.
func (app *app) unitTarget(target codeview.Target) (unitAsk, bool) {
	file := target.File
	if file == nil || file.Diff.Binary || target.Line < 0 || target.Line >= len(file.Diff.Lines) {
		return unitAsk{}, false
	}
	oldSide, newSide := file.Diff.Sides()
	side := newSide
	if file.Diff.Lines[target.Line].Kind == diff.Removed {
		side = oldSide
	}
	line := side.Index[target.Line]
	if line < 0 {
		return unitAsk{}, false
	}
	settings := app.loader.Scope
	kind := scope.Detect(file.Diff, newSide, oldSide, settings.FileTypes)
	unit, ok := scope.Enclosing(side.Source, kind, line, settings.TabWidth)
	if !ok {
		return unitAsk{}, false
	}
	first, last := side.Lines[unit.First], side.Lines[unit.Last]
	path := file.Diff.Path()
	return unitAsk{
		askTarget: askTarget{
			key:     fmt.Sprintf("unit:%s:%d:%s", path, first, unit.Name),
			about:   unit.Name + " in " + path,
			context: ask.UnitContext(file, first, last, target.Line, unit.Name, app.title, target.Selection),
			file:    file,
			change:  -1,
		},
		name: unit.Name,
	}, true
}

// askNow asks a question about a change at once.
func (app *app) askNow(file *review.File, change int, selection string, question string) {
	app.askNowAbout(app.changeTarget(file, change, selection), question)
}

// askNowAbout asks a question about a target at once, in a fresh
// conversation, the answer streaming into the Ask panel.
func (app *app) askNowAbout(target askTarget, question string) {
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
	app.startAskAbout(target)
	app.submitQuestion(question)
}
