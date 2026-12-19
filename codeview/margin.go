package codeview

import (
	"image"

	"github.com/ebitenui/ebitenui/input"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/review"
)

// Margin is text beside the lines of a file, as blame: who last changed
// them.
type Margin struct {
	// Lines are by new line number from 1.
	Lines map[int]MarginLine
	// Width is the margin's width in characters; longer text is cut.
	Width int
}

// MarginLine is a line's text in the margin.
type MarginLine struct {
	// Text shows on the first line of a run.
	Text string
	// Key tells runs apart: lines in a row with the same key are one run.
	Key string
	// Dim shows the text dimmed, as for old changes.
	Dim bool
}

// SetMargin shows a margin beside a file while it is on show, unified;
// nil hides it.
func (view *CodeView) SetMargin(file *review.File, margin *Margin) {
	view.margin, view.marginFile = margin, file
	view.marginHover = ""
}

// MarginFile is the file the margin is for, nil for none.
func (view *CodeView) MarginFile() *review.File {
	if view.margin == nil {
		return nil
	}
	return view.marginFile
}

// marginShown says the margin is beside the file on show.
func (view *CodeView) marginShown() bool {
	return view.margin != nil && view.file != nil && view.marginFile == view.file && !view.splitRows
}

// marginAt is the margin's line for a row: its new line number and its
// text, ok false for a row that is no line.
func (view *CodeView) marginAt(index int) (int, MarginLine, bool) {
	if index < 0 || index >= len(view.rows) {
		return 0, MarginLine{}, false
	}
	row := view.rows[index]
	if row.Kind != RowLine || row.Line < 0 || row.Line >= len(view.file.Diff.Lines) {
		return 0, MarginLine{}, false
	}
	number := view.file.Diff.Lines[row.Line].New
	line, ok := view.margin.Lines[number]
	return number, line, ok
}

// drawMargin draws the margin's text on the first row of each run on
// screen.
func (view *CodeView) drawMargin(body *ebiten.Image, geometry layout, first int, last int) {
	previous := ""
	for index := first; index <= last; index++ {
		_, line, ok := view.marginAt(index)
		if !ok {
			previous = ""
			continue
		}
		if line.Key == previous {
			continue
		}
		previous = line.Key
		top := float64(geometry.body.Min.Y) + (float64(index)-view.scroll)*view.lineHeight
		label := []rune(line.Text)
		if len(label) > view.margin.Width {
			label = label[:view.margin.Width]
		}
		colour := view.theme.Text
		switch {
		case line.Key == view.marginHover:
			colour = view.theme.Accent // what a click opens
		case line.Dim:
			colour = view.theme.Dim
		}
		view.drawText(body, string(label), geometry.marginX, top, colour, text.AlignStart)
	}
}

// handleMarginMouse tells the host of the run under the mouse and of a
// click on it; it reports whether the margin took the click.
func (view *CodeView) handleMarginMouse(cursor image.Point, geometry layout, pressed bool) bool {
	if !view.marginShown() {
		return false
	}
	over := cursor.In(geometry.body) && float64(cursor.X) >= geometry.marginX && float64(cursor.X) < geometry.marginEnd
	number, line, ok := 0, MarginLine{}, false
	if over {
		number, line, ok = view.marginAt(view.rowAt(cursor.Y))
	}
	key := ""
	if ok {
		key = line.Key
		input.SetCursorShape(input.CURSOR_POINTER)
	}
	if key != view.marginHover {
		view.marginHover = key
		if view.OnMarginHover != nil {
			view.OnMarginHover(key) // "" when the mouse leaves the runs
		}
	}
	if !pressed || !ok {
		return false
	}
	if view.OnMarginClick != nil {
		view.OnMarginClick(key, number)
	}
	return true
}
