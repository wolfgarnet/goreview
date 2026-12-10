package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// numberLines gives every line of the view's files the line numbers git
// would: new numbers on all but removed lines, old on all but added.
func numberLines(view *CodeView) {
	for _, file := range view.review.Files {
		oldNumber, newNumber := 0, 0
		for index := range file.Diff.Lines {
			line := &file.Diff.Lines[index]
			if line.Kind != diff.Added {
				oldNumber++
				line.Old = oldNumber
			}
			if line.Kind != diff.Removed {
				newNumber++
				line.New = newNumber
			}
		}
	}
}

func TestRequestAt(t *testing.T) {
	view := newTestView(t, "-+.")
	numberLines(view)
	view.file.Diff.Lines[1].Text = "\tcall(x)"

	request, ok := view.requestAt(view.rowOfLine(1), 5, false, true)
	require.True(t, ok)
	assert.Equal(t, Request{Path: "x.txt", Line: 1, Column: 2, References: true}, request,
		"the new line number, and the display column made a byte offset past the tab")

	_, ok = view.requestAt(view.rowOfLine(0), 0, false, false)
	assert.False(t, ok, "a removed line is in no file on disk")
	assert.NotEmpty(t, view.Notices.Notice(), "and the view says so")

	_, ok = view.requestAt(-1, 0, false, false)
	assert.False(t, ok)
}

func TestShowReviewLineOpensTheFoldAndMarks(t *testing.T) {
	view := newTestView(t, "+....................", "+")
	view.SetLocation(image.Rect(0, 0, 800, 400))
	numberLines(view)
	view.ShowFile(1)

	view.ShowReviewLine(0, 16, 0, 1)

	assert.Equal(t, 0, view.FileIndex())
	row := view.rowOfLine(15)
	assert.Equal(t, RowLine, view.rows[row].Kind, "the fold holding the line is opened")
	assert.Equal(t, jumpMark{line: 15, start: 0, end: 1, active: true}, view.jump)
	assert.LessOrEqual(t, view.scroll, float64(row))
	assert.Greater(t, view.scroll+view.visibleRows(), float64(row), "the line is in view")
}

func TestSourceFileAndBack(t *testing.T) {
	view := newTestView(t, "+.+", "+")
	view.SetLocation(image.Rect(0, 0, 800, 400))
	view.focusChange(1, true)
	before := view.Place()

	source := review.Source("lib/other.go", "package lib\n\nfunc Other() {}\n")
	require.Len(t, source.Diff.Lines, 3, "the final newline makes no empty line")
	view.ShowSourceLine(source, 3, 5, 5)

	assert.True(t, view.InSource())
	assert.Equal(t, -1, view.FileIndex())
	assert.Len(t, view.rows, 3, "nothing folded")
	assert.Equal(t, jumpMark{line: 2, start: 5, end: 10, active: true}, view.jump)

	view.Restore(before)
	assert.False(t, view.InSource())
	assert.Equal(t, 0, view.FileIndex())
	assert.Equal(t, 1, view.current, "the change in focus comes back")

	view.ShowSource(source)
	view.step(1, false)
	assert.False(t, view.InSource(), "a review key returns to the review")
	assert.Equal(t, position{1, 0}, position{view.FileIndex(), view.current},
		"and acts from where the reviewer left it: the change after change 1")
}

func TestRestoreClampsAFileGoneAfterReload(t *testing.T) {
	view := newTestView(t, "+", "+", "+")
	view.ShowFile(2)
	place := view.Place()
	view.SetReview(review.New([]*diff.File{fileFrom("+").Diff}))

	view.Restore(place)

	assert.Equal(t, 0, view.FileIndex())
}

func TestHoverAsksOncePerPlace(t *testing.T) {
	view := newTestView(t, "+-")
	numberLines(view)
	view.file.Diff.Lines[0].Text = "foo(bar)"
	asked := 0
	// The fake host: "foo" (bytes 0-3) is clickable, "bar" only for references.
	view.OnHover = func(request Request) (int, int, bool) {
		asked++
		switch {
		case request.Column < 3:
			return 0, 3, true
		case request.Column >= 4 && request.Column < 7:
			return 4, 3, request.References
		}
		return 0, 0, false
	}
	row := view.rowOfLine(0)

	view.hoverAt(row, 1, false, false)
	assert.True(t, view.Hovering())
	assert.Equal(t, jumpMark{line: 0, start: 0, end: 3, active: true}, view.hover.jumpMark)
	view.hoverAt(row, 2, false, false)
	assert.Equal(t, 1, asked, "moving within the marked name asks nothing")

	view.hoverAt(row, 5, false, false)
	assert.False(t, view.Hovering(), "bar has no definition")
	view.hoverAt(row, 5, false, false)
	assert.Equal(t, 2, asked, "the same place is not asked twice")

	view.hoverAt(row, 5, false, true)
	assert.True(t, view.Hovering(), "with Shift, references make bar clickable")
	assert.Equal(t, 3, asked)

	view.hoverAt(view.rowOfLine(1), 0, false, false)
	assert.False(t, view.Hovering(), "a removed line marks nothing")
	assert.Equal(t, 3, asked, "and asks nothing")
	assert.Empty(t, view.Notices.Notice(), "hovering never shows the removed-line message")
}

func TestPlaceRemembersTheClickedIdentifier(t *testing.T) {
	view := newTestView(t, "..+..", "+")
	view.SetLocation(image.Rect(0, 0, 800, 400))
	numberLines(view)
	view.hover = hoverMark{jumpMark: jumpMark{line: 2, start: 1, end: 4, active: true}}

	place := view.Place()

	view.ShowReviewLine(1, 1, 0, 1)
	view.clearHover()
	view.Restore(place)
	assert.Equal(t, jumpMark{line: 2, start: 1, end: 4, active: true}, view.jump, "marked again on return")
}

func TestHistory(t *testing.T) {
	// Places told apart by the change in focus.
	at := func(change int) Place { return Place{current: change} }
	var history History

	_, ok := history.Back(at(0))
	assert.False(t, ok, "nothing to go back to")

	history.Push(at(1)) // jumped 1 → 2
	history.Push(at(2)) // jumped 2 → 3
	assert.Equal(t, [2]bool{true, false}, ways(&history))

	place, ok := history.Back(at(3))
	require.True(t, ok)
	assert.Equal(t, 2, place.current)
	assert.Equal(t, [2]bool{true, true}, ways(&history), "back keeps where it came from")

	place, _ = history.Back(at(2))
	assert.Equal(t, 1, place.current)
	assert.Equal(t, [2]bool{false, true}, ways(&history))

	place, ok = history.Forward(at(1))
	require.True(t, ok)
	assert.Equal(t, 2, place.current)
	place, _ = history.Forward(at(2))
	assert.Equal(t, 3, place.current, "forward retraces the way back")
	assert.Equal(t, [2]bool{true, false}, ways(&history))

	history.Back(at(3))
	history.Push(at(2)) // a new jump from 2
	assert.Equal(t, [2]bool{true, false}, ways(&history), "a new jump drops the forward path")

	history.Clear()
	assert.Equal(t, [2]bool{false, false}, ways(&history))
}

func ways(history *History) [2]bool {
	back, forward := history.Ways()
	return [2]bool{back, forward}
}
