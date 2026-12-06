package codeview

import (
	"unicode/utf8"

	"github.com/wolfgarnet/codereview/diff"
	"github.com/wolfgarnet/codereview/review"
	"github.com/wolfgarnet/codereview/syntax"
)

// RowKind says what a visible row shows.
type RowKind int

const (
	// RowLine shows one line of the file.
	RowLine RowKind = iota
	// RowFold stands in for a run of unchanged lines the reviewer can open.
	RowFold
)

// Row is one visible row. For RowLine, Line indexes the file's lines; for
// RowFold, Line and FoldEnd bound the hidden lines, inclusive.
type Row struct {
	Kind    RowKind
	Line    int
	FoldEnd int
	// Change is the change the line belongs to, or -1.
	Change int
}

// FoldSettings decide how much unchanged code stays around a change.
type FoldSettings struct {
	// Context is how many unchanged lines stay visible next to a change in a
	// file without Keep ranges.
	Context int
	// Minimum is the fewest lines worth folding; shorter runs stay open,
	// since a fold row costs a row of its own.
	Minimum int
}

// BuildRows lays the file out as rows: every changed line, the unchanged
// lines the file keeps (its Keep ranges, or Context lines either side of
// each change when it has none), and a fold row for each run of other
// unchanged lines at least Minimum long that the reviewer has not opened.
func BuildRows(file *review.File, settings FoldSettings) []Row {
	lines := file.Diff.Lines
	visible := make([]bool, len(lines))
	for index, line := range lines {
		visible[index] = line.Kind != diff.Context
	}
	keep := file.Keep
	if keep == nil {
		for _, change := range file.Changes {
			keep = append(keep, review.Range{First: change.First - settings.Context, Last: change.Last + settings.Context})
		}
	}
	for _, kept := range keep {
		for index := max(0, kept.First); index <= min(len(lines)-1, kept.Last); index++ {
			visible[index] = true
		}
	}

	rows := make([]Row, 0, len(lines))
	for index := 0; index < len(lines); {
		if visible[index] {
			change := -1
			if lines[index].Kind != diff.Context {
				change = file.ChangeAt(index)
			}
			rows = append(rows, Row{Kind: RowLine, Line: index, Change: change})
			index++
			continue
		}
		hiddenStart := index
		for index < len(lines) && !visible[index] {
			index++
		}
		hiddenEnd := index - 1
		if hiddenEnd-hiddenStart+1 >= settings.Minimum && !file.Expanded[hiddenStart] {
			rows = append(rows, Row{Kind: RowFold, Line: hiddenStart, FoldEnd: hiddenEnd, Change: -1})
			continue
		}
		for line := hiddenStart; line <= hiddenEnd; line++ {
			rows = append(rows, Row{Kind: RowLine, Line: line, Change: -1})
		}
	}
	return rows
}

// Segment is a run of text of one colour at a display column.
type Segment struct {
	Column int
	Text   string
	Kind   syntax.Kind
}

// LayoutLine expands tabs and cuts a line into coloured segments. It returns
// the segments and the line's width in columns. Whitespace between segments
// is not drawn; it only moves the column on. Spaces inside a run of one
// colour stay in the run, so a comment is one draw call, not one per word.
func LayoutLine(text string, spans []syntax.Span, tabWidth int) ([]Segment, int) {
	var segments []Segment
	column := 0
	spanIndex := 0
	var current []byte
	currentKind := syntax.Plain
	currentColumn := 0

	flush := func() {
		if len(current) > 0 {
			segments = append(segments, Segment{Column: currentColumn, Text: string(current), Kind: currentKind})
			current = current[:0]
		}
	}

	for offset := 0; offset < len(text); {
		character, size := utf8.DecodeRuneInString(text[offset:])

		for spanIndex < len(spans) && spans[spanIndex].End <= offset {
			spanIndex++
		}
		kind := syntax.Plain
		if spanIndex < len(spans) && spans[spanIndex].Start <= offset {
			kind = spans[spanIndex].Kind
		}

		switch {
		case character == '\t':
			flush()
			column += tabWidth - column%tabWidth
		case character == ' ' && (len(current) == 0 || kind != currentKind):
			flush()
			column++
		default:
			if len(current) > 0 && kind != currentKind {
				flush()
			}
			if len(current) == 0 {
				currentKind = kind
				currentColumn = column
			}
			current = append(current, text[offset:offset+size]...)
			column++
		}
		offset += size
	}
	flush()
	return segments, column
}
