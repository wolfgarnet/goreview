package codeview

import (
	"math"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// Request asks the host to navigate from an identifier: to its definition,
// or with References set, to the list of its uses. Path names the file as
// the diff or the source view does; Line is 1-based in the file as it is
// now; Column is a byte offset in the line.
type Request struct {
	Path       string
	Line       int
	Column     int
	References bool
}

// Place is where the view was, for going back to: a review file or a source
// file, and the scroll position and change in focus.
type Place struct {
	fileIndex int
	// review is the review fileIndex is in: browsing shows the changes of
	// several commits, each its own review.
	review       *review.Review
	source       *review.File
	scroll       float64
	scrollColumn int
	current      int
	// mark is the identifier clicked to leave, marked again on return.
	mark jumpMark
}

// jumpMark is the identifier navigation landed on, highlighted until the
// next click or file: bytes [start, end) of line, in pane. An unchanged
// line shows in both panes when split, so pane says which one to mark.
type jumpMark struct {
	line   int
	start  int
	end    int
	active bool
	pane   pane
}

// pane is where a mark shows when the view is split.
type pane int

const (
	bothPanes pane = iota
	leftPane
	rightPane
)

// shows reports whether the mark is on line in the left or right pane.
// Unified, both panes mean the one there is.
func (mark jumpMark) shows(line int, right bool) bool {
	if !mark.active || mark.line != line {
		return false
	}
	switch mark.pane {
	case leftPane:
		return !right
	case rightPane:
		return right
	}
	return true
}

// requestAt is the navigation request for a screen point in the code of a
// pane (right for the new file's, when split): the identifier's place in the
// file as it is now. ok is false off the code, and on a removed line, which
// is in no file on disk — the view says so.
func (view *CodeView) requestAt(row int, column int, right bool, references bool) (Request, bool) {
	request, ok := view.quietRequestAt(row, column, right, references)
	if lineIndex := view.lineAt(row, right); !ok && lineIndex >= 0 && view.file.Diff.Lines[lineIndex].Kind == diff.Removed {
		view.Notices.Notify("Removed lines are in no file now, so they cannot be navigated from")
	}
	return request, ok
}

// lineAt is the line a row shows in a pane, or -1 for none: off the rows, a
// fold or note row, or an empty cell.
func (view *CodeView) lineAt(row int, right bool) int {
	if row < 0 || row >= len(view.rows) || view.rows[row].Kind != RowLine {
		return -1
	}
	if right && view.splitRows {
		return view.rows[row].Right
	}
	return view.rows[row].Line
}

// quietRequestAt is requestAt without the message, for hovering.
func (view *CodeView) quietRequestAt(row int, column int, right bool, references bool) (Request, bool) {
	lineIndex := view.lineAt(row, right)
	if lineIndex < 0 {
		return Request{}, false
	}
	line := view.file.Diff.Lines[lineIndex]
	if line.Kind == diff.Removed {
		return Request{}, false
	}
	return Request{
		Path:       view.file.Diff.NewPath,
		Line:       line.New,
		Column:     OffsetAtColumn(line.Text, column, view.tabWidth),
		References: references,
	}, true
}

// hoverMark is the identifier under the mouse while Ctrl is held, when a
// click on it would navigate; query is the last place asked about, so the
// host is asked again only when the mouse leaves it.
type hoverMark struct {
	jumpMark
	query      Request
	queryValid bool
}

// hoverAt underlines the identifier at a row and display column when a
// click there would navigate, asking the host through OnHover only when
// the place is new: moving within the marked identifier, or along a stretch
// that names nothing, asks nothing.
func (view *CodeView) hoverAt(row int, column int, right bool, references bool) {
	request, ok := view.quietRequestAt(row, column, right, references)
	if !ok || view.OnHover == nil {
		view.clearHover()
		return
	}
	lineIndex := view.lineAt(row, right)
	markPane := view.markPane(right)
	hover := &view.hover
	if hover.active && hover.line == lineIndex && hover.pane == markPane && hover.query.References == references &&
		request.Column >= hover.start && request.Column < hover.end {
		return
	}
	if hover.queryValid && hover.query == request {
		hover.pane = markPane // the same place, seen from the other pane
		return
	}
	hover.query, hover.queryValid = request, true
	start, length, clickable := view.OnHover(request)
	hover.jumpMark = jumpMark{line: lineIndex, start: start, end: start + length, active: clickable, pane: markPane}
}

func (view *CodeView) clearHover() { view.hover = hoverMark{} }

// Hovering reports whether an identifier is marked as clickable.
func (view *CodeView) Hovering() bool { return view.hover.active }

// InSource reports whether a file outside the diff is on show.
func (view *CodeView) InSource() bool { return view.fileIndex < 0 && view.file != nil }

// ShowSource shows a file outside the diff, read-only. The review file left
// is remembered, so the review keys return to it.
func (view *CodeView) ShowSource(file *review.File) {
	if !view.InSource() && view.file != nil {
		view.reviewPlace = view.Place()
	}
	view.fileIndex = -1
	view.showFile(file)
}

// ShowSourceTop shows a file outside the diff with line (1-based) at the
// top, as it was in the file left.
func (view *CodeView) ShowSourceTop(file *review.File, line int) {
	if view.file != file {
		view.ShowSource(file)
	}
	index := LineOfNew(view.file.Diff.Lines, line)
	if index < 0 {
		return
	}
	view.scrollTarget = view.clampScroll(float64(view.rowOfLine(index)))
	view.scroll = view.scrollTarget
}

// TopLine is the new line number of the first line at the top of the
// view, 0 when there is none.
func (view *CodeView) TopLine() int {
	if view.file == nil {
		return 0
	}
	for index := max(0, int(view.scroll)); index < len(view.rows); index++ {
		line := view.rows[index].AnyLine()
		if line >= 0 && line < len(view.file.Diff.Lines) && view.file.Diff.Lines[line].Kind != diff.Removed {
			return view.file.Diff.Lines[line].New
		}
	}
	return 0
}

// returnToReview goes back to the review file left for a source file.
func (view *CodeView) returnToReview() {
	if view.InSource() {
		view.Restore(view.reviewPlace)
	}
}

// Place is where the view is now.
func (view *CodeView) Place() Place {
	place := Place{fileIndex: view.fileIndex, scroll: view.scrollTarget, scrollColumn: view.scrollColumn, current: view.current}
	if view.file == nil {
		return place
	}
	if view.InSource() {
		place.source = view.file
	} else {
		place.review = view.review
	}
	// The identifier clicked: under the mouse for a Ctrl+click, else the
	// one the last jump landed on, as when leaving from the references list.
	switch {
	case view.hover.active:
		place.mark = view.hover.jumpMark
	case view.jump.active:
		place.mark = view.jump
	}
	return place
}

// Restore goes back to a place. A review file no longer in the review, as
// after a reload, is skipped to the nearest one.
func (view *CodeView) Restore(place Place) {
	if place.source != nil {
		if view.file != place.source {
			view.ShowSource(place.source)
		}
	} else {
		// While browsing, places are in the changes of several commits;
		// a review's place after a reload stays in the new review.
		if view.Browsing && place.review != nil && place.review != view.review {
			view.SetReview(place.review)
		}
		if len(view.review.Files) == 0 {
			return
		}
		index := min(max(place.fileIndex, 0), len(view.review.Files)-1)
		view.ShowFile(index)
		if view.OnFileShown != nil {
			view.OnFileShown(index)
		}
		if place.current >= 0 && place.current < len(view.file.Changes) {
			view.current = place.current
		}
	}
	view.scrollTarget = view.clampScroll(place.scroll)
	view.scroll = view.scrollTarget
	view.scrollColumn = place.scrollColumn
	if place.mark.active && place.mark.line < len(view.file.Diff.Lines) {
		view.jump = place.mark
	}
}

// SetHistory says whether there is somewhere to go back and forward to; the
// header shows the key for each way there is.
func (view *CodeView) SetHistory(back bool, forward bool) {
	view.canBack, view.canForward = back, forward
}

// ShowReviewLine shows the review file at index, scrolled to the line with
// new line number line, the identifier at column (bytes) and length marked.
func (view *CodeView) ShowReviewLine(index int, line int, column int, length int) {
	if index != view.fileIndex {
		view.ShowFile(index)
		if view.OnFileShown != nil {
			view.OnFileShown(index)
		}
	}
	view.revealNewLine(line, column, length)
}

// ShowReviewIndex shows the review file at index, scrolled to its diff line
// at lineIndex, marked as a jump's target.
func (view *CodeView) ShowReviewIndex(index int, lineIndex int) {
	if index != view.fileIndex {
		view.ShowFile(index)
		if view.OnFileShown != nil {
			view.OnFileShown(index)
		}
	}
	if lineIndex < 0 || lineIndex >= len(view.file.Diff.Lines) {
		return
	}
	view.jump = jumpMark{line: lineIndex, active: true, pane: view.markPane(view.file.Diff.Lines[lineIndex].Kind != diff.Removed)}
	view.revealAt(lineIndex, 0)
	view.scroll = view.scrollTarget
}

// ShowSourceLine shows a file outside the diff scrolled to line (1-based),
// the identifier at column (bytes) and length marked.
func (view *CodeView) ShowSourceLine(file *review.File, line int, column int, length int) {
	if view.file != file {
		view.ShowSource(file)
	}
	view.revealNewLine(line, column, length)
}

func (view *CodeView) revealNewLine(line int, column int, length int) {
	index := LineOfNew(view.file.Diff.Lines, line)
	if index < 0 {
		return
	}
	// Navigation lands in the file as it is now: the right pane, when split.
	view.jump = jumpMark{line: index, start: column, end: column + length, active: true, pane: view.markPane(true)}
	view.revealAt(index, column)
	view.scroll = view.scrollTarget
}

// LineOfNew is the index of the line with new line number number, or -1.
func LineOfNew(lines []diff.Line, number int) int {
	for index, line := range lines {
		if line.Kind != diff.Removed && line.New == number {
			return index
		}
	}
	return -1
}

// revealAt brings a line into view, opening the fold that hides it, and
// scrolls sideways to the byte offset start when it is off screen.
func (view *CodeView) revealAt(line int, start int) {
	row := view.rowOfLine(line)
	if view.rows[row].Kind == RowFold {
		view.file.Expanded[view.rows[row].Line] = true
		view.rebuildRows()
		row = view.rowOfLine(line)
	}
	visible := view.visibleRows()
	if float64(row) < view.scrollTarget+2 || float64(row) > view.scrollTarget+visible-3 {
		view.scrollTarget = view.clampScroll(float64(row) - math.Floor(visible/3))
	}
	text := view.file.Diff.Lines[line].Text
	column := ColumnAtOffset(text, start, view.tabWidth)
	geometry := view.layout()
	columns := int((geometry.codeEnd - geometry.codeX) / view.characterWidth)
	if column < view.scrollColumn || column > view.scrollColumn+columns-5 {
		view.scrollColumn = max(0, column-10)
	}
}

// History is the back and forward stacks of navigation, as in a browser:
// a jump pushes where it left, going back keeps where it came from for
// going forward, and a new jump drops that forward path.
type History struct {
	back    []Place
	forward []Place
}

// Push remembers a place left by a jump.
func (history *History) Push(place Place) {
	history.back = append(history.back, place)
	history.forward = nil
}

// Back is the place to go back to from current, which is kept for going
// forward; ok is false when there is none.
func (history *History) Back(current Place) (Place, bool) {
	return move(&history.back, &history.forward, current)
}

// Forward is the place to go forward to from current, which is kept for
// going back; ok is false when there is none.
func (history *History) Forward(current Place) (Place, bool) {
	return move(&history.forward, &history.back, current)
}

func move(from *[]Place, to *[]Place, current Place) (Place, bool) {
	if len(*from) == 0 {
		return Place{}, false
	}
	place := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, current)
	return place, true
}

// Ways reports whether there is somewhere to go back and forward to.
func (history *History) Ways() (bool, bool) {
	return len(history.back) > 0, len(history.forward) > 0
}

// Clear forgets both ways, as after a reload.
func (history *History) Clear() { history.back, history.forward = nil, nil }
