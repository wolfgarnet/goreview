package main

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/review"
)

// noteSelection opens the note editor on the lines the selection touches.
func (app *app) noteSelection() {
	file := app.view.File()
	first, last, old, ok := app.view.SelectedLines()
	if file == nil || !ok {
		return
	}
	note, ok := review.RangeNoteOn(file.Diff, first, last, old)
	if !ok {
		app.view.Notify("Nothing to note: the selection has no lines on that side")
		return
	}
	if app.pull != nil {
		note.Pull = app.pull.opened.Pull.Number
	}
	app.openRangeNote(file, note)
}

// editRangeNote opens the editor on a note on selected lines of a file.
func (app *app) editRangeNote(file *review.File, index int) {
	if index < 0 || index >= len(file.Placed) {
		return
	}
	app.openRangeNote(file, file.Placed[index].RangeNote)
}

func (app *app) openRangeNote(file *review.File, note review.RangeNote) {
	if !app.editor.isOpen() && !app.editor.removePending {
		app.right.AddChild(app.editor.row)
	}
	app.editor.removePending = false
	app.editor.file, app.editor.change, app.editor.rangeNote = file, -1, &note
	app.editor.label.Label = "Note on " + export.RangeLocation(note)
	app.editor.input.SetText(note.Note)
	app.editor.focusPending = true
	app.view.Suspended = true
}

// saveRangeNote keeps a note on selected lines, "" deleting it, and shows
// it on every file it is on.
func (app *app) saveRangeNote(note review.RangeNote, text string) {
	note.Note = strings.TrimSpace(text)
	if err := app.view.Review().SetRangeNote(note); err != nil {
		app.view.SetProblem("Not saved: " + err.Error())
	}
	app.placeSourceNotes()
	app.view.ClearSelection()
	app.view.Refresh()
}

// placeSourceNotes places the notes on selected lines again on the files
// navigation opened, which are not in the review.
func (app *app) placeSourceNotes() {
	if app.navigator == nil || app.navigator.rangeNotes == nil {
		return
	}
	all := app.navigator.rangeNotes()
	for _, file := range app.navigator.sources {
		file.PlaceRangeNotes(all)
	}
}

// rangeNoteItems are the context menu of a note on selected lines.
func (app *app) rangeNoteItems(file *review.File, index int) []codeview.MenuItem {
	if index >= len(file.Placed) {
		return nil
	}
	note := file.Placed[index].RangeNote
	return []codeview.MenuItem{
		{Label: "Edit note", Action: func() { app.openRangeNote(file, note) }},
		{Label: "Delete note", Action: func() { app.saveRangeNote(note, "") }},
	}
}

// rangeNotesBetween are the notes on selected lines that overlap the diff
// lines first to last of a file, written out for a question.
func rangeNotesBetween(file *review.File, first int, last int) string {
	var notes []string
	for _, placed := range file.Placed {
		if placed.Lost() || placed.Last < first || placed.First > last {
			continue
		}
		notes = append(notes, fmt.Sprintf("On %s:\n%s", export.RangeLocation(placed.RangeNote), placed.Note))
	}
	return capText(strings.Join(notes, "\n\n"), maxThreads)
}
