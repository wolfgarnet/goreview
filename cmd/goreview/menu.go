package main

import (
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/scope"
)

// contextMenu gives the entries for a right-click, most specific first.
// The menu takes the keys from a text input that has them, except the note
// editor's, which it leaves alone.
func (app *app) contextMenu(target codeview.Target) []codeview.MenuItem {
	if app.editor.isOpen() || app.replyOpen() {
		return nil
	}
	app.asker.input.Focus(false)
	app.search.input.Focus(false)
	if app.pullListOpen() {
		app.pull.list.input.Focus(false)
	}
	if target.Annotation != "" {
		return app.threadItems(target.Annotation)
	}
	if target.HasRangeNote && target.File != nil {
		return app.rangeNoteItems(target.File, target.RangeNote)
	}
	if target.HasOldNote && target.File != nil {
		return app.oldNoteItems(target.File, target.OldNote)
	}
	var ai, navigation, actions []codeview.MenuItem
	var change, unit, selection *askTarget
	if target.File != nil && target.Change >= 0 && target.Change < len(target.File.Changes) {
		changed := app.changeTarget(target.File, target.Change, target.Selection)
		change = &changed
		actions = app.changeActions(target.File, target.Change)
	}
	found, hasUnit := app.unitTarget(target)
	if hasUnit {
		unit = &found.askTarget
	}
	var notes []codeview.MenuItem
	if target.Selection != "" {
		selected := app.selectionTarget(target, firstOf(change, unit))
		selection = &selected
		notes = append(notes, codeview.MenuItem{Label: "Write note on selection…", Hint: "c", Action: app.noteSelection})
		ai = append(ai,
			codeview.MenuItem{Label: "Explain the selection", Action: func() { app.askNowAbout(selected, app.explain.Selection) }},
			codeview.MenuItem{Label: "Ask about the selection…", Action: func() { app.startAskAbout(selected) }},
		)
		navigation = append(navigation, codeview.MenuItem{Label: "Copy selection", Hint: "Ctrl+C", Action: func() {
			app.copyToClipboard(target.Selection, "selection")
		}})
	}
	identifier, hasIdentifier := app.identifierTarget(target)
	if hasIdentifier {
		if identifier.declaration != nil && identifier.declaration.key != found.key {
			declared := *identifier.declaration
			ai = append(ai,
				codeview.MenuItem{Label: "Explain " + identifier.name, Action: func() { app.askNowAbout(declared, app.explain.Identifier) }},
				codeview.MenuItem{Label: "Ask about " + identifier.name + "…", Action: func() { app.startAskAbout(declared) }},
			)
		}
		request := identifier.request
		if identifier.declaration != nil && !identifier.isDeclaration {
			navigation = append(navigation, codeview.MenuItem{Label: "Go to definition", Hint: "Ctrl+click", Action: func() { app.navigate(request) }})
		}
		references := request
		references.References = true
		navigation = append(navigation, codeview.MenuItem{Label: "Find references", Hint: "Ctrl+Shift+click", Action: func() { app.navigate(references) }})
	}
	if change != nil {
		changed := *change
		ai = append(ai,
			codeview.MenuItem{Label: "Explain this change", Action: func() { app.askNowAbout(changed, app.explain.Change) }},
			codeview.MenuItem{Label: "Ask about this change…", Hint: "a", Action: func() { app.startAskAbout(changed) }},
		)
	}
	if unit != nil {
		ai = append(ai,
			codeview.MenuItem{Label: "Explain " + found.name, Action: func() { app.askNowAbout(found.askTarget, app.explain.Unit) }},
			codeview.MenuItem{Label: "Ask about " + found.name + "…", Action: func() { app.startAskAbout(found.askTarget) }},
		)
	}
	// Quick questions are about the review, so a change comes before an
	// identifier in it; a selection, made on purpose, comes first.
	var quickTarget *askTarget
	if identifier.declaration != nil {
		quickTarget = firstOf(selection, change, identifier.declaration, unit)
	} else {
		quickTarget = firstOf(selection, change, unit)
	}
	if quickTarget != nil {
		asked := *quickTarget
		for _, quick := range app.quick {
			ai = append(ai, codeview.MenuItem{Label: quick.Label, Action: func() { app.askNowAbout(asked, quick.Question) }})
		}
	}
	if app.browsing() {
		notes, ai = nil, nil // browsing reads: no notes, and the AI asks about a review
	}
	if target.Selection != "" && target.File != nil {
		// How the selection works, in its function alone: also while
		// browsing, since it asks nothing of the review.
		mechanics := app.mechanicsTarget(target, found, hasUnit)
		ai = append([]codeview.MenuItem{{Label: "Explain the selection's mechanics", Action: func() {
			app.askNowAbout(mechanics, app.explain.Mechanics)
		}}}, ai...)
	}
	var items []codeview.MenuItem
	for _, group := range [][]codeview.MenuItem{notes, ai, navigation, actions} {
		if len(group) == 0 {
			continue
		}
		if len(items) > 0 {
			items = append(items, codeview.MenuItem{Separator: true})
		}
		items = append(items, group...)
	}
	return items
}

// firstOf is the first target given that is not nil.
func firstOf(targets ...*askTarget) *askTarget {
	for _, target := range targets {
		if target != nil {
			return target
		}
	}
	return nil
}

// selectionTarget is the selection as a target, asked about with the
// change or unit it is in, when there is one.
func (app *app) selectionTarget(target codeview.Target, around *askTarget) askTarget {
	path := target.File.Diff.Path()
	hash := fnv.New64a()
	hash.Write([]byte(target.Selection))
	selected := askTarget{
		key:     fmt.Sprintf("selection:%s:%x", path, hash.Sum64()),
		about:   "the selection in " + path,
		context: ask.Context{Reviewing: app.title, Subject: "the selected code in " + path},
		file:    target.File,
		change:  -1,
	}
	if around != nil {
		selected.context, selected.file, selected.change = around.context, around.file, around.change
	} else if first, last, _, ok := app.view.SelectedLines(); ok {
		selected.context.Notes = rangeNotesBetween(target.File, first, last)
	}
	selected.context.Selection = target.Selection
	return selected
}

// mechanicsAround is how many lines either side of a selection in no
// unit go with it, for its mechanics.
const mechanicsAround = 15

// mechanicsTarget is the selection asked about mechanically: with the
// code of the function or block around it, and nothing of the review, the
// pull request or the documents, so the answer stays inside that code. A
// selection in no unit goes with the lines around it.
func (app *app) mechanicsTarget(target codeview.Target, unit unitAsk, hasUnit bool) askTarget {
	path := target.File.Diff.Path()
	hash := fnv.New64a()
	hash.Write([]byte(target.Selection))
	var context ask.Context
	if hasUnit {
		context = unit.context
		context.Subject = "the selected code, inside " + unit.name + " in " + path
	} else {
		first, last, _, ok := app.view.SelectedLines()
		if !ok {
			first, last = target.Line, target.Line
		}
		lines := len(target.File.Diff.Lines)
		first, last = max(0, first-mechanicsAround), min(lines-1, last+mechanicsAround)
		line := min(max(target.Line, first), last)
		context = ask.UnitContext(target.File, first, last, line, "the code around it", "", "")
		context.Subject = "the selected code, with the lines around it, in " + path
	}
	return askTarget{
		key:   fmt.Sprintf("mechanics:%s:%x", path, hash.Sum64()),
		about: "how the selection works in " + path,
		context: ask.Context{
			Subject:   context.Subject,
			Code:      context.Code,
			Old:       context.Old,
			Selection: target.Selection,
		},
		file:   target.File,
		change: -1,
		plain:  true,
	}
}

// identifierAsk is a Go identifier under the mouse: where navigation asks
// about it, and its declaration as a target when it has one in source.
type identifierAsk struct {
	name        string
	request     codeview.Request
	declaration *askTarget
	// isDeclaration says the identifier clicked is where it is declared.
	isDeclaration bool
}

// identifierTarget is the Go identifier under the mouse, once the index is
// built. Its declaration is the unit it is declared in, read from the
// review when the file is in it, else from the file itself, as navigation
// opens it.
func (app *app) identifierTarget(target codeview.Target) (identifierAsk, bool) {
	navigator := app.navigator
	if !target.HasIdentifier || navigator == nil || navigator.index == nil {
		return identifierAsk{}, false
	}
	request := target.Identifier
	start, _, defined, ok := navigator.index.Identifier(request.Path, request.Line, request.Column)
	if !ok {
		return identifierAsk{}, false
	}
	result := identifierAsk{request: request}
	if !defined {
		return result, true // a built-in: references only
	}
	location, name, ok := navigator.index.Definition(request.Path, request.Line, request.Column)
	if !ok {
		return result, true
	}
	result.name = name
	result.isDeclaration = location.Path == request.Path && location.Line == request.Line && location.Column == start
	file, line, err := app.declarationFile(location)
	if err != nil {
		return result, true
	}
	unit, ok := app.unitTarget(codeview.Target{File: file, Line: line, Change: -1, Selection: target.Selection})
	if !ok {
		return result, true
	}
	declared := unit.askTarget
	used := strings.TrimSpace(target.File.Diff.Lines[target.Line].Text)
	declared.context.Subject = fmt.Sprintf("%s, as used at %s:%d (%s); it is declared in %s",
		name, request.Path, request.Line, used, declared.context.Subject)
	declared.about = name + " (" + unit.name + ")"
	result.declaration = &declared
	return result, true
}

// declarationFile is the file a definition is in and the index of its line:
// the review's file when the diff has it, so its changes go along, else the
// file as navigation reads it.
func (app *app) declarationFile(location navigate.Location) (*review.File, int, error) {
	for _, file := range app.view.Review().Files {
		if file.Diff.Status == diff.DeletedFile || file.Diff.NewPath != location.Path {
			continue
		}
		_, newSide := file.Diff.Sides()
		if location.Line < 1 || location.Line > len(newSide.Lines) {
			break
		}
		return file, newSide.Lines[location.Line-1], nil
	}
	source, err := app.navigator.source(location.Path)
	if err != nil {
		return nil, 0, err
	}
	if location.Line < 1 || location.Line > len(source.Diff.Lines) {
		return nil, 0, fmt.Errorf("line %d is past the end of %s", location.Line, location.Path)
	}
	return source, location.Line - 1, nil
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
	items = append(items,
		codeview.MenuItem{Label: note, Hint: "c", Action: func() { app.editNote(file, change) }},
		codeview.MenuItem{Label: "Copy as Markdown", Hint: "Ctrl+Shift+C", Action: func() { app.view.CopyChange(change) }},
	)
	if app.canMoveChanges() {
		items = append(items, codeview.MenuItem{Label: "Move to group…", Action: func() { app.startMoveToGroup(file, change) }})
	}
	return items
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
	context := ask.UnitContext(file, first, last, target.Line, unit.Name, app.title, target.Selection)
	context.Pull, context.Commits = app.pullBackground(), app.commitMessages()
	context.Threads = app.threadsBetween(file, first, last)
	context.Notes = rangeNotesBetween(file, first, last)
	return unitAsk{
		askTarget: askTarget{
			key:     fmt.Sprintf("unit:%s:%d:%s", path, first, unit.Name),
			about:   unit.Name + " in " + path,
			context: context,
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
		app.notices.Notify("Still answering — Escape stops it")
		return
	}
	if panel.agentErr != nil {
		app.notices.Notify(panel.agentErr.Error())
		return
	}
	app.resetAsk()
	app.startAskAbout(target)
	app.submitQuestion(question)
}
