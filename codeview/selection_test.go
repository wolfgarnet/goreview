package codeview

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/goreview/diff"
)

func TestOffsetAtColumn(t *testing.T) {
	testCases := []struct {
		name   string
		text   string
		column int
		want   int
	}{
		{name: "start", text: "abc", column: 0, want: 0},
		{name: "middle", text: "abc", column: 2, want: 2},
		{name: "past the end", text: "abc", column: 9, want: 3},
		{name: "after a tab", text: "\tx", column: 4, want: 1},
		{name: "inside a tab lands after it", text: "\tx", column: 2, want: 1},
		{name: "multibyte runes", text: "æøå", column: 2, want: 4},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, OffsetAtColumn(testCase.text, testCase.column, 4))
		})
	}
}

func TestSelectedText(t *testing.T) {
	lines := []diff.Line{
		{Kind: diff.Context, Text: "func a() {"},
		{Kind: diff.Removed, Text: "\treturn 1"},
		{Kind: diff.Added, Text: "\treturn 2"},
		{Kind: diff.Context, Text: "}"},
	}
	rows := []Row{
		{Kind: RowLine, Line: 0},
		{Kind: RowLine, Line: 1},
		{Kind: RowNote, Line: 2, Note: "a note"},
		{Kind: RowLine, Line: 2},
		{Kind: RowFold, Line: 3, FoldEnd: 3},
	}
	testCases := []struct {
		name      string
		selection Selection
		want      string
	}{
		{name: "empty", selection: Selection{}, want: ""},
		{name: "within a line", selection: Selection{Anchor: Position{0, 5}, Head: Position{0, 6}}, want: "a"},
		{
			name:      "across lines, tabs kept, note rows skipped",
			selection: Selection{Anchor: Position{0, 9}, Head: Position{3, 8}},
			want:      "{\n\treturn 1\n\tretu",
		},
		{name: "dragged backwards", selection: Selection{Anchor: Position{1, 11}, Head: Position{1, 4}}, want: "return "},
		{name: "fold rows add nothing", selection: Selection{Anchor: Position{3, 0}, Head: Position{4, 3}}, want: "\treturn 2"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, SelectedText(rows, lines, testCase.selection, 4))
		})
	}
}

func TestColumnsOnRow(t *testing.T) {
	selection := Selection{Anchor: Position{3, 6}, Head: Position{1, 2}}
	testCases := []struct {
		row       int
		wantFirst int
		wantLast  int
		wantOK    bool
	}{
		{row: 0, wantOK: false},
		{row: 1, wantFirst: 2, wantLast: 11, wantOK: true},
		{row: 2, wantFirst: 0, wantLast: 11, wantOK: true},
		{row: 3, wantFirst: 0, wantLast: 6, wantOK: true},
		{row: 4, wantOK: false},
	}
	for _, testCase := range testCases {
		first, last, ok := selection.ColumnsOnRow(testCase.row, 10)
		assert.Equal(t, testCase.wantOK, ok, "row %d", testCase.row)
		if testCase.wantOK {
			assert.Equal(t, []int{testCase.wantFirst, testCase.wantLast}, []int{first, last}, "row %d", testCase.row)
		}
	}
}

func TestChangeText(t *testing.T) {
	lines := []diff.Line{
		{Kind: diff.Removed, Text: "old"},
		{Kind: diff.Added, Text: "new"},
		{Kind: diff.Added, Text: "more"},
		{Kind: diff.Removed, Text: "gone"},
	}
	assert.Equal(t, "new\nmore", ChangeText(lines, 0, 2), "a replacement copies its new lines")
	assert.Equal(t, "gone", ChangeText(lines, 3, 3), "a removal copies what it removed")
}
