package codeview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/syntax"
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
		{name: "leading spaces kept", text: "if x {\n    return\n}", columns: 20, want: []string{"if x {", "    return", "}"}},
		{name: "spaces inside kept", text: "a  :=  1", columns: 20, want: []string{"a  :=  1"}},
		{name: "tabs to the tab width", text: "\tx\n\t\ty", columns: 20, want: []string{"    x", "        y"}},
		{name: "a tab after text runs to the next stop", text: "ab\tc", columns: 20, want: []string{"ab  c"}},
		{name: "no break in the indentation", text: "      abcdef", columns: 8, want: []string{"      ab", "cdef"}},
		{name: "an indented line wraps at a space", text: "    one two three", columns: 12, want: []string{"    one two", "three"}},
		{name: "trailing spaces dropped", text: "x   ", columns: 20, want: []string{"x"}},
		{name: "empty", text: "", columns: 20, want: []string{""}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, Wrap(testCase.text, testCase.columns, 4))
		})
	}
}

func TestAddNotes(t *testing.T) {
	file := fileFrom("+-.......+")
	file.Notes[0] = "first note is long"
	settings := FoldSettings{Context: 1, Minimum: 3}

	rows := AddNotes(file, BuildRows(file, settings), 10, 4, nil)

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
	assert.Len(t, AddNotes(file, BuildRows(file, settings), 10, 4, map[int]bool{0: true}), len(rows)-2, "a hidden note has no rows")
	assert.True(t, rows[2].NoteFirst)
	assert.False(t, rows[3].NoteFirst)
	assert.Equal(t, 0, rows[2].Change)
}

func TestSplitRows(t *testing.T) {
	// Each wanted row is "left/right" as line indexes, "_" for an empty
	// cell, "fold" for a fold row and "note" for a note row.
	testCases := []struct {
		name    string
		pattern string
		note    bool
		want    []string
	}{
		{name: "unchanged lines show on both sides", pattern: "..", want: []string{"0/0", "1/1"}},
		{name: "replaced line sits beside its replacement", pattern: ".-+.", want: []string{"0/0", "1/2", "3/3"}},
		{name: "more removed than added", pattern: "---+", want: []string{"0/3", "1/_", "2/_"}},
		{name: "more added than removed", pattern: "-+++", want: []string{"0/1", "_/2", "_/3"}},
		{name: "only added", pattern: ".++.", want: []string{"0/0", "_/1", "_/2", "3/3"}},
		{name: "interleaved lines pair in order", pattern: "-+-+", want: []string{"0/1", "2/3"}},
		{name: "changes never share a row", pattern: "-.+", want: []string{"0/_", "1/1", "_/2"}},
		{name: "folds pass through", pattern: "-.........", want: []string{"0/_", "1/1", "2/2", "fold"}},
		{name: "a note follows its change", pattern: "-+.", note: true, want: []string{"0/1", "note", "2/2"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := fileFrom(testCase.pattern)
			if testCase.note {
				file.Notes[0] = "why"
			}
			rows := AddNotes(file, BuildRows(file, FoldSettings{Context: 2, Minimum: 3}), 40, 4, nil)
			var got []string
			for _, row := range SplitRows(rows, file.Diff.Lines) {
				switch row.Kind {
				case RowFold:
					got = append(got, "fold")
				case RowNote:
					got = append(got, "note")
				default:
					got = append(got, cell(row.Line)+"/"+cell(row.Right))
				}
			}
			assert.Equal(t, testCase.want, got)
		})
	}
}

func cell(line int) string {
	if line < 0 {
		return "_"
	}
	return fmt.Sprint(line)
}

func TestAnyLine(t *testing.T) {
	assert.Equal(t, 3, Row{Kind: RowLine, Line: 3, Right: 4}.AnyLine())
	assert.Equal(t, 4, Row{Kind: RowLine, Line: -1, Right: 4}.AnyLine())
}

func TestSplitAtWords(t *testing.T) {
	segment := Segment{Column: 4, Text: "value := old", Kind: syntax.Plain}
	tests := []struct {
		name   string
		words  [][2]int
		pieces []string
	}{
		{"no words", nil, []string{"value := old"}},
		{"a word inside", [][2]int{{13, 16}}, []string{"value := ", "[old]"}},
		{"a word across the start", [][2]int{{0, 9}}, []string{"[value]", " := old"}},
		{"two words", [][2]int{{4, 9}, {13, 16}}, []string{"[value]", " := ", "[old]"}},
		{"elsewhere", [][2]int{{30, 34}}, []string{"value := old"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var shown []string
			column := segment.Column
			for _, piece := range splitAtWords(segment, test.words) {
				assert.Equal(t, column, piece.Column, "pieces follow on")
				column += len([]rune(piece.Text))
				if piece.inWord {
					shown = append(shown, "["+piece.Text+"]")
					continue
				}
				shown = append(shown, piece.Text)
			}
			assert.Equal(t, test.pieces, shown)
		})
	}
}

func TestLayoutLineSplitsOnBase(t *testing.T) {
	spans := []syntax.Span{
		{Start: 0, End: 3, Kind: syntax.Type, Base: syntax.Builtin},
		{Start: 3, End: 6, Kind: syntax.Type, Base: syntax.Plain},
	}
	segments, _ := LayoutLine("intFoo", spans, 4)
	assert.Equal(t, []Segment{
		{Column: 0, Text: "int", Kind: syntax.Type, Base: syntax.Builtin},
		{Column: 3, Text: "Foo", Kind: syntax.Type, Base: syntax.Plain},
	}, segments, "one kind, two looks in a theme that doesn't colour it")
}
