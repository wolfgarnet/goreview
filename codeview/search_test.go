package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/codereview/diff"
)

func linesOf(texts ...string) []diff.Line {
	lines := make([]diff.Line, len(texts))
	for index, text := range texts {
		lines[index] = diff.Line{Kind: diff.Context, Text: text}
	}
	return lines
}

func TestFindMatches(t *testing.T) {
	testCases := []struct {
		name  string
		lines []string
		query string
		want  []Match
	}{
		{name: "empty query finds nothing", lines: []string{"abc"}, query: "", want: nil},
		{name: "lower case ignores case", lines: []string{"Foo foo FOO"}, query: "foo", want: []Match{{0, 0, 3}, {0, 4, 7}, {0, 8, 11}}},
		{name: "an upper-case letter matches case", lines: []string{"Foo foo FOO"}, query: "Foo", want: []Match{{0, 0, 3}}},
		{name: "matches do not overlap", lines: []string{"aaaa"}, query: "aa", want: []Match{{0, 0, 2}, {0, 2, 4}}},
		{name: "across lines in order", lines: []string{"x", "ax", "", "xx"}, query: "x", want: []Match{{0, 0, 1}, {1, 1, 2}, {3, 0, 1}, {3, 1, 2}}},
		{name: "offsets stay byte offsets after non-ASCII", lines: []string{"ÆØ øl"}, query: "øl", want: []Match{{0, 5, 8}}},
		{name: "a rune whose lower case changes length is kept", lines: []string{"İx"}, query: "x", want: []Match{{0, 2, 3}}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, FindMatches(linesOf(testCase.lines...), testCase.query))
		})
	}
}

func TestColumnAtOffset(t *testing.T) {
	testCases := []struct {
		text   string
		offset int
		want   int
	}{
		{"abc", 0, 0},
		{"abc", 2, 2},
		{"\tx", 1, 4},
		{"a\tx", 2, 4},
		{"æx", 2, 1},
	}
	for _, testCase := range testCases {
		assert.Equal(t, testCase.want, ColumnAtOffset(testCase.text, testCase.offset, 4), "%q at %d", testCase.text, testCase.offset)
		assert.Equal(t, testCase.offset, OffsetAtColumn(testCase.text, testCase.want, 4), "inverse of %q at %d", testCase.text, testCase.offset)
	}
}

func TestNextMatch(t *testing.T) {
	matches := []Match{{1, 0, 1}, {1, 5, 6}, {4, 2, 3}}
	testCases := []struct {
		name      string
		line      int
		offset    int
		direction int
		want      int
	}{
		{name: "forward from the top", line: 0, offset: 0, direction: 1, want: 0},
		{name: "forward includes a match at the position", line: 1, offset: 5, direction: 1, want: 1},
		{name: "forward wraps", line: 5, offset: 0, direction: 1, want: 0},
		{name: "backward", line: 4, offset: 2, direction: -1, want: 1},
		{name: "backward wraps", line: 1, offset: 0, direction: -1, want: 2},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, NextMatch(matches, testCase.line, testCase.offset, testCase.direction))
		})
	}
	assert.Equal(t, -1, NextMatch(nil, 0, 0, 1))
}

func TestSearchInTheView(t *testing.T) {
	// A change, then twenty unchanged lines that fold, one holding "needle".
	pattern := "+...................."
	view := newTestView(t, pattern)
	view.SetLocation(image.Rect(0, 0, 800, 400))
	view.file.Diff.Lines[1].Text = "needle one"
	view.file.Diff.Lines[15].Text = "a needle two"
	view.Refresh()
	require.Equal(t, RowFold, view.rows[len(view.rows)-1].Kind, "the far lines start folded")

	view.SetSearch("needle")
	require.Len(t, view.matches, 2)
	assert.Equal(t, 0, view.currentMatch, "the first match at or after the top")

	view.StepMatch(1)
	assert.Equal(t, 1, view.currentMatch)
	row := view.rowOfLine(15)
	assert.Equal(t, RowLine, view.rows[row].Kind, "stepping to a match inside a fold opens it")

	view.StepMatch(1)
	assert.Equal(t, 0, view.currentMatch, "wraps to the first")
	view.StepMatch(-1)
	assert.Equal(t, 1, view.currentMatch, "and back")

	view.SetSearch("")
	assert.False(t, view.SearchActive())
	assert.Empty(t, view.matches)
}

func TestSearchFollowsToTheNextFile(t *testing.T) {
	view := newTestView(t, "+", "+")
	view.file.Diff.Lines[0].Text = "x"
	view.review.Files[1].Diff.Lines[0].Text = "x x"
	view.SetSearch("x")
	require.Len(t, view.matches, 1)

	view.ShowFile(1)

	assert.Len(t, view.matches, 2, "the query is searched again in the new file")
	assert.Equal(t, -1, view.currentMatch, "nothing stepped to yet")
}

func TestFindAgain(t *testing.T) {
	view := newTestView(t, "+.+.+")
	for index, text := range []string{"x", "y", "x", "y", "x"} {
		view.file.Diff.Lines[index].Text = text
	}

	view.FindAgain(1)
	assert.False(t, view.SearchActive(), "nothing searched yet: nothing to find again")

	view.SetSearch("x")
	view.StepMatch(1)
	assert.Equal(t, 1, view.currentMatch)
	view.SetSearch("") // the search is closed
	assert.False(t, view.SearchActive())

	view.FindAgain(1)
	assert.True(t, view.SearchActive(), "the last query comes back")
	assert.Equal(t, "x", view.search)
	assert.Equal(t, 0, view.currentMatch, "stepping from the top of the view")

	view.FindAgain(1)
	assert.Equal(t, 1, view.currentMatch, "with the search lit, F3 steps")
	view.FindAgain(-1)
	assert.Equal(t, 0, view.currentMatch, "and Shift+F3 steps back")

	view.SetSearch("")
	view.FindAgain(-1)
	assert.Equal(t, 2, view.currentMatch, "Shift+F3 after closing finds the last match before the top, wrapping")
}
