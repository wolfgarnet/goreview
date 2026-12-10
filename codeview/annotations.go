package codeview

import (
	"image/color"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/review"
)

// Tone colours an annotation's label.
type Tone int

const (
	// ToneComment is a discussion, such as a review thread.
	ToneComment Tone = iota
	// ToneDone is a discussion that is over: resolved, outdated.
	ToneDone
	ToneWarning
	ToneFailure
)

// Annotation is text the app puts under a line: a review thread, a check's
// message. It shows as one row until opened, then its body follows,
// wrapped.
type Annotation struct {
	// Key keeps an annotation open or closed across rebuilds and files.
	Key string
	// Line is the index into Diff.Lines it goes under, or -1 for the top of
	// the file, for one whose line is not in the diff.
	Line int
	// Label shows in the line-number column of its first row.
	Label string
	Tone  Tone
	// Summary is its one row while closed; OpenSummary, when set, heads the
	// body instead while open, so the body needn't repeat the summary.
	Summary     string
	OpenSummary string
	Body        string
	// Open says it starts open.
	Open bool
	// Scope marks the lines from First to Line as what it is about, with a
	// bar beside them, and a box around them while open; Old puts them in
	// the old pane of split rows.
	Scope bool
	First int
	Old   bool
}

// SetAnnotations gives a file its annotations, replacing those it had.
func (view *CodeView) SetAnnotations(file *review.File, annotations []Annotation) {
	if view.annotations == nil {
		view.annotations = map[*review.File][]Annotation{}
	}
	if len(annotations) == 0 {
		delete(view.annotations, file)
	} else {
		view.annotations[file] = annotations
	}
	if file == view.file {
		view.relayout()
	}
}

// HideNotes hides the notes of a file's changes that an annotation already
// shows, such as a note posted as a thread's comment.
func (view *CodeView) HideNotes(file *review.File, changes map[int]bool) {
	if view.hiddenNotes == nil {
		view.hiddenNotes = map[*review.File]map[int]bool{}
	}
	view.hiddenNotes[file] = changes
	if file == view.file {
		view.relayout()
	}
}

// ClearAnnotations removes every file's annotations, and shows every note.
func (view *CodeView) ClearAnnotations() {
	view.annotations = nil
	view.hiddenNotes = nil
	view.rangeStates = nil
	if view.file != nil {
		view.relayout()
	}
}

// isOpen says whether an annotation shows its body: as the reviewer left
// it, else as it starts.
func (view *CodeView) isOpen(annotation Annotation) bool {
	if open, set := view.opened[annotation.Key]; set {
		return open
	}
	return annotation.Open
}

// toggleAnnotation opens or closes the annotation of a row.
func (view *CodeView) toggleAnnotation(row Row) {
	annotation := view.annotations[view.file][row.Annotation]
	if view.opened == nil {
		view.opened = map[string]bool{}
	}
	view.opened[annotation.Key] = !view.isOpen(annotation)
	view.relayout()
}

// toggleAllAnnotations opens the file's annotations, or closes them all
// when every one is open.
func (view *CodeView) toggleAllAnnotations() {
	annotations := view.annotations[view.file]
	if len(annotations) == 0 {
		view.Notices.Notify("No threads or check messages in this file")
		return
	}
	allOpen := true
	for _, annotation := range annotations {
		allOpen = allOpen && view.isOpen(annotation)
	}
	if view.opened == nil {
		view.opened = map[string]bool{}
	}
	for _, annotation := range annotations {
		view.opened[annotation.Key] = !allOpen
	}
	view.relayout()
}

// annotatedLines are the lines that have annotations, kept out of folds.
func annotatedLines(annotations []Annotation) []int {
	var lines []int
	for _, annotation := range annotations {
		if annotation.Line >= 0 {
			lines = append(lines, annotation.Line)
		}
	}
	return lines
}

// AddAnnotations puts each annotation's rows after the row that shows its
// line, on either side in split rows, and those with no line at the top.
// An open annotation's body follows its summary, wrapped to columns.
func AddAnnotations(rows []Row, annotations []Annotation, open func(Annotation) bool, columns int, tabWidth int, split bool) []Row {
	if len(annotations) == 0 {
		return rows
	}
	rowsOf := func(index int, line int) []Row {
		annotation := annotations[index]
		summary := annotation.Summary
		if open(annotation) && annotation.OpenSummary != "" {
			summary = annotation.OpenSummary
		}
		result := []Row{{Kind: RowAnnotation, Line: line, Right: line, Change: -1, Annotation: index, Note: summary, NoteFirst: true}}
		if open(annotation) {
			for _, text := range Wrap(annotation.Body, columns, tabWidth) {
				result = append(result, Row{Kind: RowAnnotation, Line: line, Right: line, Change: -1, Annotation: index, Note: text})
			}
		}
		return result
	}
	byLine := map[int][]int{}
	var result []Row
	for index, annotation := range annotations {
		if annotation.Line < 0 {
			result = append(result, rowsOf(index, 0)...)
			continue
		}
		byLine[annotation.Line] = append(byLine[annotation.Line], index)
	}
	for _, row := range rows {
		result = append(result, row)
		if row.Kind != RowLine {
			continue
		}
		lines := []int{row.Line}
		if split && row.Right != row.Line {
			lines = append(lines, row.Right)
		}
		for _, line := range lines {
			for _, index := range byLine[line] {
				result = append(result, rowsOf(index, row.AnyLine())...)
			}
			delete(byLine, line) // a line shows once, but only its first row gets them
		}
	}
	// Any left over were on lines no row shows: they go at the top.
	var left []int
	for _, indexes := range byLine {
		left = append(left, indexes...)
	}
	slices.Sort(left)
	var top []Row
	for _, index := range left {
		top = append(top, rowsOf(index, 0)...)
	}
	return append(top, result...)
}

// toneColour is the colour of an annotation's label.
func (view *CodeView) toneColour(tone Tone) color.Color {
	switch tone {
	case ToneDone:
		return view.theme.Dim
	case ToneWarning:
		return view.theme.ModifiedMarker
	case ToneFailure:
		return view.theme.RemovedMarker
	}
	return view.theme.Fresh
}

// drawAnnotationRow draws a row of an annotation: its label on the first
// row, its summary, dim with "…" while closed, and its body under it.
func (view *CodeView) drawAnnotationRow(body *ebiten.Image, geometry layout, row Row, left float64, top float64, width float64) {
	annotation := view.annotations[view.file][row.Annotation]
	fillFloat(body, left, top, width, view.lineHeight, view.theme.AnnotationBackground)
	colour := view.theme.Text
	open := view.isOpen(annotation)
	if row.NoteFirst {
		labelX := geometry.newNumberX
		if geometry.split {
			labelX = geometry.oldNumberX
		}
		view.drawText(body, annotation.Label, labelX, top, view.toneColour(annotation.Tone), text.AlignEnd)
		if !open {
			colour = view.theme.Dim
		}
	}
	line := row.Note
	if row.NoteFirst && !open && annotation.Body != "" {
		line += " …"
	}
	view.drawText(body, line, geometry.codeX, top, colour, text.AlignStart)
}
