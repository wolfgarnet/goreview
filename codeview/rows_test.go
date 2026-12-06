package codeview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/codereview/diff"
	"github.com/wolfgarnet/codereview/review"
	"github.com/wolfgarnet/codereview/syntax"
)

// fileFrom builds a review file from a pattern: one character per line,
// '.' unchanged, '+' added, '-' removed.
func fileFrom(pattern string) *review.File {
	file := &diff.File{NewPath: "x.txt", OldPath: "x.txt"}
	for _, character := range pattern {
		kind := diff.Context
		switch character {
		case '+':
			kind = diff.Added
		case '-':
			kind = diff.Removed
		}
		file.Lines = append(file.Lines, diff.Line{Kind: kind, Text: string(character)})
	}
	return review.New([]*diff.File{file}).Files[0]
}

// render writes rows back as a pattern, with "[n]" for a fold of n lines.
func render(file *review.File, rows []Row) string {
	var builder strings.Builder
	for _, row := range rows {
		if row.Kind == RowFold {
			builder.WriteString(fmt.Sprintf("[%02d]", row.FoldEnd-row.Line+1))
			continue
		}
		builder.WriteString(file.Diff.Lines[row.Line].Text)
	}
	return builder.String()
}

func TestBuildRows(t *testing.T) {
	settings := FoldSettings{Context: 2, Minimum: 3}
	testCases := []struct {
		name     string
		pattern  string
		expanded []int
		want     string
	}{
		{name: "leading and trailing context fold", pattern: "..........+..........", want: "[08]..+..[08]"},
		{name: "run between changes keeps context both sides", pattern: "-..........+", want: "-..[06]..+"},
		{name: "short run stays open", pattern: "-......+", want: "-......+"},
		{name: "run at the minimum folds", pattern: "-.......+", want: "-..[03]..+"},
		{name: "opened fold shows its lines", pattern: "..........+", expanded: []int{0}, want: "..........+"},
		{name: "adjacent add and remove are one block", pattern: "--++", want: "--++"},
		{name: "file without changes folds whole", pattern: "......", want: "[06]"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := fileFrom(testCase.pattern)
			for _, line := range testCase.expanded {
				file.Expanded[line] = true
			}
			assert.Equal(t, testCase.want, render(file, BuildRows(file, settings)))
		})
	}
}

func TestBuildRowsMarksChanges(t *testing.T) {
	file := fileFrom("-..........++")
	rows := BuildRows(file, FoldSettings{Context: 1, Minimum: 3})
	require.Len(t, file.Changes, 2)

	var changes []int
	for _, row := range rows {
		changes = append(changes, row.Change)
	}
	assert.Equal(t, []int{0, -1, -1, -1, 1, 1}, changes)
}

func TestLayoutLine(t *testing.T) {
	testCases := []struct {
		name     string
		text     string
		spans    []syntax.Span
		segments []Segment
		width    int
	}{
		{
			name:     "tabs expand to the next stop",
			text:     "\tx\ty",
			segments: []Segment{{Column: 4, Text: "x"}, {Column: 8, Text: "y"}},
			width:    9,
		},
		{
			name:     "spaces inside one colour stay in the run",
			text:     "a b",
			segments: []Segment{{Column: 0, Text: "a b"}},
			width:    3,
		},
		{
			name:  "colour change splits, leading space is skipped",
			text:  "  return x",
			spans: []syntax.Span{{Start: 2, End: 8, Kind: syntax.Keyword}},
			segments: []Segment{
				{Column: 2, Text: "return", Kind: syntax.Keyword},
				{Column: 9, Text: "x"},
			},
			width: 10,
		},
		{
			name:     "multibyte runes count one column each",
			text:     "é\tz",
			segments: []Segment{{Column: 0, Text: "é"}, {Column: 4, Text: "z"}},
			width:    5,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			segments, width := LayoutLine(testCase.text, testCase.spans, 4)
			assert.Equal(t, testCase.segments, segments)
			assert.Equal(t, testCase.width, width)
		})
	}
}

func TestWrap(t *testing.T) {
	testCases := []struct {
		name    string
		text    string
		columns int
		want    []string
	}{
		{name: "fits", text: "short note", columns: 20, want: []string{"short note"}},
		{name: "breaks at spaces", text: "one two three four", columns: 9, want: []string{"one two", "three", "four"}},
		{name: "long word is cut", text: "abcdefghij x", columns: 4, want: []string{"abcd", "efgh", "ij x"}},
		{name: "newlines start lines", text: "first\n\nthird", columns: 20, want: []string{"first", "", "third"}},
		{name: "runes count, not bytes", text: "ææ øø", columns: 2, want: []string{"ææ", "øø"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, Wrap(testCase.text, testCase.columns))
		})
	}
}

func TestAddNotes(t *testing.T) {
	file := fileFrom("+-.......+")
	file.Notes[0] = "first note is long"
	settings := FoldSettings{Context: 1, Minimum: 3}

	rows := AddNotes(file, BuildRows(file, settings), 10)

	var kinds []string
	for _, row := range rows {
		switch row.Kind {
		case RowNote:
			kinds = append(kinds, "note:"+row.Note)
		case RowFold:
			kinds = append(kinds, "fold")
		default:
			kinds = append(kinds, file.Diff.Lines[row.Line].Text)
		}
	}
	assert.Equal(t, []string{"+", "-", "note:first note", "note:is long", ".", "fold", ".", "+"}, kinds,
		"the note follows its change's last line, wrapped")
	assert.True(t, rows[2].NoteFirst)
	assert.False(t, rows[3].NoteFirst)
	assert.Equal(t, 0, rows[2].Change)
}
