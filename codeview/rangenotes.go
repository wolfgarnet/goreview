package codeview

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// SelectedLines are the lines the selection touches, as diff line indexes
// first to last, and whether a note on them is on the old side: the left
// pane's in the split layout, or only removed lines in the unified one. A
// selection that ends at the start of a line leaves that line out.
func (view *CodeView) SelectedLines() (int, int, bool, bool) {
	if view.file == nil || view.selection.Empty() {
		return 0, 0, false, false
	}
	start, end := view.selection.Ordered()
	if end.Column == 0 && end.Row > start.Row {
		end.Row--
	}
	first, last := -1, -1
	for row := start.Row; row <= end.Row && row < len(view.rows); row++ {
		line := view.lineAt(row, view.selection.Right)
		if line < 0 {
			continue
		}
		if first < 0 || line < first {
			first = line
		}
		last = max(last, line)
	}
	if first < 0 {
		return 0, 0, false, false
	}
	old := review.OnlyRemoved(view.file.Diff, first, last)
	if view.splitRows {
		old = !view.selection.Right
	}
	return first, last, old, true
}

// rangeLines are the lines the file's notes on selections cover, kept out
// of folds.
func rangeLines(file *review.File) []int {
	var lines []int
	for _, placed := range file.Placed {
		for line := placed.First; line >= 0 && line <= placed.Last; line++ {
			lines = append(lines, line)
		}
	}
	return lines
}

// AddOldNotes puts the notes whose change is gone at the top, each saying
// where it was, wrapped to columns.
func AddOldNotes(rows []Row, old []review.OldNote, columns int, tabWidth int) []Row {
	var top []Row
	for index, note := range old {
		text := fmt.Sprintf("(on %s, no longer in this diff) %s", note.Where, note.Note)
		for wrapped, part := range Wrap(text, columns, tabWidth) {
			top = append(top, Row{Kind: RowOldNote, Line: 0, Right: 0, Change: -1, OldNote: index, Note: part, NoteFirst: wrapped == 0})
		}
	}
	return append(top, rows...)
}

// RangeNoteState is what became of a note on selected lines on GitHub.
type RangeNoteState int

const (
	// RangeNoteShown is a note not posted, or edited since.
	RangeNoteShown RangeNoteState = iota
	// RangeNotePosted was posted; it shows, labelled so.
	RangeNotePosted
	// RangeNoteHidden was posted, and a thread on its lines shows it.
	RangeNoteHidden
)

// SetRangeNoteStates says which notes on selected lines were posted, by
// note id. ClearAnnotations forgets them.
func (view *CodeView) SetRangeNoteStates(states map[string]RangeNoteState) {
	view.rangeStates = states
	if view.file != nil {
		view.relayout()
	}
}

// AddRangeNotes puts each note on selected lines after the row that shows
// its last line, on its side's pane in split rows, wrapped to columns. A
// note whose lines are lost goes at the top, saying where they were. A
// note states hides is left out.
func AddRangeNotes(rows []Row, placed []review.PlacedNote, columns int, tabWidth int, split bool, states map[string]RangeNoteState) []Row {
	if len(placed) == 0 {
		return rows
	}
	rowsOf := func(index int, line int) []Row {
		note := placed[index]
		text := note.Note
		if note.Lost() {
			text = fmt.Sprintf("(on lines %d–%d, no longer found) %s", note.RangeNote.First, note.RangeNote.Last, note.Note)
		}
		var result []Row
		posted := states[note.ID] == RangeNotePosted
		for wrapped, part := range Wrap(text, columns, tabWidth) {
			result = append(result, Row{Kind: RowRangeNote, Line: line, Right: line, Change: -1, RangeNote: index, Note: part, NoteFirst: wrapped == 0, Posted: posted})
		}
		return result
	}
	var top, result []Row
	byLine := map[int][]int{}
	for index, note := range placed {
		if states[note.ID] == RangeNoteHidden {
			continue
		}
		if note.Lost() {
			top = append(top, rowsOf(index, 0)...)
			continue
		}
		byLine[note.Last] = append(byLine[note.Last], index)
	}
	for _, row := range rows {
		result = append(result, row)
		if row.Kind != RowLine {
			continue
		}
		var indexes []int
		for _, index := range byLine[row.Line] {
			if !split || placed[index].Side == review.SideOld {
				indexes = append(indexes, index)
			}
		}
		if split {
			for _, index := range byLine[row.Right] {
				if placed[index].Side == review.SideNew {
					indexes = append(indexes, index)
				}
			}
		}
		for _, index := range indexes {
			result = append(result, rowsOf(index, row.AnyLine())...)
		}
		delete(byLine, row.Line)
		if split {
			delete(byLine, row.Right)
		}
	}
	return append(top, result...)
}

// covered says whether a line is under a note on selected lines, on a side:
// old for the left pane of split rows, new for the right. Unified, "" goes
// by the line: a removed line is on the old side, an added one on the new,
// an unchanged one on both.
func (view *CodeView) covered(line int, side string) bool {
	if line < 0 || view.file == nil {
		return false
	}
	if side == "" {
		switch view.file.Diff.Lines[line].Kind {
		case diff.Removed:
			side = review.SideOld
		case diff.Added:
			side = review.SideNew
		}
	}
	for _, placed := range view.file.Placed {
		if line >= placed.First && line <= placed.Last && (side == "" || placed.Side == side) {
			return true
		}
	}
	return false
}

// drawRangeBar marks a line under a note on selected lines with a bar in
// the note colour, just left of its marker.
func (view *CodeView) drawRangeBar(body *ebiten.Image, x float64, top float64) {
	fillFloat(body, x-0.75*view.characterWidth, top, 2*view.scale, view.lineHeight, view.theme.Note)
}

// drawRangeNoteRow draws a row of a note on selected lines, as a change's
// note row is drawn.
func (view *CodeView) drawRangeNoteRow(body *ebiten.Image, geometry layout, row Row, left float64, top float64, width float64) {
	fillFloat(body, left, top, width, view.lineHeight, view.theme.NoteBackground)
	if row.NoteFirst {
		labelX := geometry.newNumberX
		if geometry.split {
			labelX = geometry.oldNumberX
		}
		label := "note"
		if row.Posted {
			label = "posted"
		}
		view.drawText(body, label, labelX, top, view.theme.Note, text.AlignEnd)
	}
	view.drawText(body, row.Note, geometry.codeX, top, view.theme.Text, text.AlignStart)
}
