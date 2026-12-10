package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/notice"
	"github.com/wolfgarnet/goreview/diff"
)

func TestSplitLayout(t *testing.T) {
	view := newTestView(t, ".-+.")
	view.SetLocation(image.Rect(0, 0, 3000, 400))

	view.SetSplit(true)
	require.True(t, view.splitRows, "wide enough to split")
	assert.Equal(t, "split", view.layoutLabel())
	assert.Equal(t, view.rowOfLine(1), view.rowOfLine(2), "the removed line sits beside the added one")
	assert.Equal(t, 1, view.changeRow[0])
	geometry := view.layout()
	assert.True(t, geometry.split)
	assert.Greater(t, geometry.rightCodeX, geometry.dividerX)
	assert.Greater(t, geometry.dividerX, geometry.codeX)

	view.SetSplit(false)
	assert.False(t, view.splitRows)
	assert.Equal(t, "", view.layoutLabel())
	assert.NotEqual(t, view.rowOfLine(1), view.rowOfLine(2))
}

func TestSplitFallsBackToUnified(t *testing.T) {
	t.Run("narrow window", func(t *testing.T) {
		view := newTestView(t, ".-+.")
		view.SetLocation(image.Rect(0, 0, 3000, 400))
		view.SetSplit(true)
		require.True(t, view.splitRows)

		view.SetLocation(image.Rect(0, 0, 600, 400))
		assert.False(t, view.wantSplit())
		view.relayout()
		assert.False(t, view.splitRows)
		assert.Equal(t, "too narrow to split", view.layoutLabel())
	})

	t.Run("added file", func(t *testing.T) {
		view := newTestView(t, "++")
		view.file.Diff.Status = diff.AddedFile
		view.SetLocation(image.Rect(0, 0, 3000, 400))
		view.SetSplit(true)
		assert.False(t, view.splitRows)
		assert.Equal(t, "", view.layoutLabel(), "plain to see; nothing to explain")
	})
}

func TestSplitSearchRevealsTheRightSide(t *testing.T) {
	view := newTestView(t, "-+....................+")
	view.SetLocation(image.Rect(0, 0, 3000, 400))
	view.file.Diff.Lines[22].Text = "needle"
	view.SetSplit(true)

	view.SetSearch("needle")

	row := view.rowOfLine(22)
	assert.Equal(t, RowLine, view.rows[row].Kind, "the fold hiding the match opened")
	assert.Equal(t, 22, view.rows[row].Right)
	assert.Equal(t, -1, view.rows[row].Line)
}

// newSplitView is a test view wide enough to split, split.
func newSplitView(t *testing.T, patterns ...string) *CodeView {
	t.Helper()
	view := newTestView(t, patterns...)
	view.SetLocation(image.Rect(0, 0, 3000, 400))
	numberLines(view)
	view.SetSplit(true)
	require.True(t, view.splitRows)
	return view
}

func TestSplitSelectedTextKeepsToOnePane(t *testing.T) {
	view := newSplitView(t, ".-+-.")
	for index, text := range []string{"same", "old one", "new one", "old two", "after"} {
		view.file.Diff.Lines[index].Text = text
	}
	// Rows: same/same, old one/new one, old two/_, after/after.
	testCases := []struct {
		name      string
		selection Selection
		want      string
	}{
		{name: "left pane", selection: Selection{Anchor: Position{0, 0}, Head: Position{3, 5}}, want: "same\nold one\nold two\nafter"},
		{name: "right pane skips the empty cell", selection: Selection{Anchor: Position{0, 0}, Head: Position{3, 5}, Right: true}, want: "same\nnew one\nafter"},
		{name: "within one right line", selection: Selection{Anchor: Position{1, 4}, Head: Position{1, 7}, Right: true}, want: "one"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, SelectedText(view.rows, view.file.Diff.Lines, testCase.selection, 4))
		})
	}
}

func TestSplitCodeAt(t *testing.T) {
	view := newSplitView(t, ".-+.")
	geometry := view.layout()
	testCases := []struct {
		name   string
		x      float64
		right  bool
		onCode bool
	}{
		{name: "left code", x: geometry.codeX + 1, onCode: true},
		{name: "left gutter", x: geometry.codeX - 1},
		{name: "right gutter", x: geometry.dividerX + 1},
		{name: "right code", x: geometry.rightCodeX + 1, right: true, onCode: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			right, onCode := geometry.codeAt(int(testCase.x))
			assert.Equal(t, testCase.onCode, onCode)
			assert.Equal(t, testCase.right, right)
		})
	}
	unifiedView := newTestView(t, ".-+.")
	unifiedView.SetLocation(image.Rect(0, 0, 3000, 400))
	unified := unifiedView.layout()
	right, onCode := unified.codeAt(int(unified.codeX) + 2000)
	assert.True(t, onCode, "unified code runs to the edge")
	assert.False(t, right)
}

func TestSplitRequestAtEachPane(t *testing.T) {
	view := newSplitView(t, ".-+.")
	row := view.rowOfLine(2) // old line 1 beside new line 2

	request, ok := view.requestAt(row, 0, true, false)
	require.True(t, ok)
	assert.Equal(t, 2, request.Line, "the right pane is the file as it is now")

	_, ok = view.requestAt(row, 0, false, false)
	assert.False(t, ok, "the left pane shows the removed line")
	assert.NotEmpty(t, view.Notices.Notice())

	view.Notices = &notice.Board{}
	request, ok = view.requestAt(view.rowOfLine(0), 0, false, false)
	require.True(t, ok, "an unchanged line navigates from the left pane too")
	assert.Equal(t, 1, request.Line)
	assert.Empty(t, view.Notices.Notice())
}

func TestSplitMarksShowInTheirPane(t *testing.T) {
	view := newSplitView(t, "..+")
	view.OnHover = func(request Request) (int, int, bool) { return 0, 1, true }

	view.hoverAt(view.rowOfLine(0), 0, false, false)
	assert.True(t, view.hover.shows(0, false))
	assert.False(t, view.hover.shows(0, true), "hovered on the left, marked on the left only")

	view.hoverAt(view.rowOfLine(0), 0, true, false)
	assert.True(t, view.hover.shows(0, true), "the same place from the right moves the mark")
	assert.False(t, view.hover.shows(0, false))

	view.ShowReviewLine(0, 1, 0, 1)
	assert.True(t, view.jump.shows(0, true), "navigation lands in the right pane")
	assert.False(t, view.jump.shows(0, false))

	view.SetSplit(false)
	view.ShowReviewLine(0, 2, 0, 1)
	assert.True(t, view.jump.shows(1, false), "unified, the one pane there is")
}
