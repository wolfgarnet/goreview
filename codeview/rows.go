package codeview

import (
	"strings"
	"unicode/utf8"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/syntax"
)

// RowKind says what a visible row shows.
type RowKind int

const (
	// RowLine shows one line of the file.
	RowLine RowKind = iota
	// RowFold stands in for a run of unchanged lines the reviewer can open.
	RowFold
	// RowNote shows one wrapped line of the note on Change, under its last line.
	RowNote
	// RowAnnotation shows a row of an annotation (see Annotation) under Line.
	RowAnnotation
	// RowRangeNote shows a row of a note on selected lines (review.Placed).
	RowRangeNote
	// RowOldNote shows a row of a note whose change is gone (review.Old).
	RowOldNote
)

// Row is one visible row. For RowLine, Line indexes the file's lines; for
// RowFold, Line and FoldEnd bound the hidden lines, inclusive.
//
// In split rows (see SplitRows), a RowLine row shows Line in the left pane
// and Right in the right pane; either may be -1, an empty cell. Unified rows
// leave Right unset.
type Row struct {
	Kind    RowKind
	Line    int
	Right   int
	FoldEnd int
	// Change is the change the line belongs to, or -1.
	Change int
	// Note is the text of a RowNote row; NoteFirst marks a note's first row.
	Note      string
	NoteFirst bool
	// Annotation indexes the file's annotations for a RowAnnotation row,
	// whose text is in Note; NoteFirst marks its summary.
	Annotation int
	// RangeNote indexes the file's Placed notes for a RowRangeNote row;
	// Posted says it was posted.
	RangeNote int
	Posted    bool
	// OldNote indexes the file's Old notes for a RowOldNote row.
	OldNote int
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
// each change when it has none), the lines in show, and a fold row for each
// run of other unchanged lines at least Minimum long that the reviewer has
// not opened.
func BuildRows(file *review.File, settings FoldSettings, show ...int) []Row {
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
	for _, line := range show {
		if line >= 0 && line < len(lines) {
			visible[line] = true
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

// AddNotes inserts the rows of each change's note after its last line,
// wrapped to columns, except the notes of the changes in hidden.
func AddNotes(file *review.File, rows []Row, columns int, tabWidth int, hidden map[int]bool) []Row {
	if file.NoteCount() == 0 {
		return rows
	}
	result := make([]Row, 0, len(rows)+file.NoteCount())
	for _, row := range rows {
		result = append(result, row)
		if row.Kind != RowLine || row.Change < 0 || file.Changes[row.Change].Last != row.Line {
			continue
		}
		note := file.Notes[row.Change]
		if note == "" || hidden[row.Change] {
			continue
		}
		for index, line := range Wrap(note, columns, tabWidth) {
			result = append(result, Row{Kind: RowNote, Line: row.Line, Change: row.Change, Note: line, NoteFirst: index == 0})
		}
	}
	return result
}

// SplitRows pairs unified rows for the side-by-side layout. An unchanged
// line shows on both sides. Within each change, the removed lines go left
// and the added lines right, in order, so the k-th removed line sits beside
// the k-th added one; the shorter side gets empty cells. Fold and note rows
// pass through and span both panes.
func SplitRows(rows []Row, lines []diff.Line) []Row {
	result := make([]Row, 0, len(rows))
	for index := 0; index < len(rows); {
		row := rows[index]
		if row.Kind != RowLine {
			result = append(result, row)
			index++
			continue
		}
		if row.Change < 0 {
			row.Right = row.Line
			result = append(result, row)
			index++
			continue
		}
		var removed, added []int
		for ; index < len(rows) && rows[index].Kind == RowLine && rows[index].Change == row.Change; index++ {
			if lines[rows[index].Line].Kind == diff.Removed {
				removed = append(removed, rows[index].Line)
			} else {
				added = append(added, rows[index].Line)
			}
		}
		for pair := 0; pair < max(len(removed), len(added)); pair++ {
			left, right := -1, -1
			if pair < len(removed) {
				left = removed[pair]
			}
			if pair < len(added) {
				right = added[pair]
			}
			result = append(result, Row{Kind: RowLine, Line: left, Right: right, Change: row.Change})
		}
	}
	return result
}

// AnyLine is a line the row shows: Line, or Right when the left cell of a
// split row is empty.
func (row Row) AnyLine() int {
	if row.Line < 0 {
		return row.Right
	}
	return row.Line
}

// Wrap breaks text into lines of at most columns characters: at the last
// space that fits, dropping it, or mid-word when a word is longer than a
// line. Newlines start new lines. Spaces are kept as written, leading ones
// too, so code in a note keeps its shape; tabs are spaces to the next
// multiple of tabWidth.
func Wrap(text string, columns int, tabWidth int) []string {
	columns = max(columns, 1)
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		runes := []rune(strings.TrimRight(expandTabs(line, max(tabWidth, 1)), " "))
		indent := 0
		for indent < len(runes) && runes[indent] == ' ' {
			indent++
		}
		for len(runes) > columns {
			cut := -1
			// Not within the indentation: a break there leaves an empty row.
			for at := columns; at > indent; at-- {
				if runes[at] == ' ' {
					cut = at
					break
				}
			}
			if cut < 0 {
				lines = append(lines, string(runes[:columns]))
				runes = runes[columns:]
			} else {
				lines = append(lines, strings.TrimRight(string(runes[:cut]), " "))
				runes = runes[cut+1:]
			}
			// A row wrapped on starts at its text, not at the spaces the
			// break left.
			for len(runes) > 0 && runes[0] == ' ' {
				runes = runes[1:]
			}
			indent = 0
		}
		lines = append(lines, string(runes))
	}
	return lines
}

// expandTabs turns each tab into spaces to the next multiple of tabWidth.
func expandTabs(line string, tabWidth int) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var builder strings.Builder
	column := 0
	for _, character := range line {
		if character == '\t' {
			width := tabWidth - column%tabWidth
			builder.WriteString(strings.Repeat(" ", width))
			column += width
			continue
		}
		builder.WriteRune(character)
		column++
	}
	return builder.String()
}

// Segment is a run of text of one colour at a display column. Base is
// the kind it shows as where a theme doesn't colour Kind.
type Segment struct {
	Column int
	Text   string
	Kind   syntax.Kind
	Base   syntax.Kind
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
	currentKind, currentBase := syntax.Plain, syntax.Plain
	currentColumn := 0

	flush := func() {
		if len(current) > 0 {
			segments = append(segments, Segment{Column: currentColumn, Text: string(current), Kind: currentKind, Base: currentBase})
			current = current[:0]
		}
	}

	for offset := 0; offset < len(text); {
		character, size := utf8.DecodeRuneInString(text[offset:])

		for spanIndex < len(spans) && spans[spanIndex].End <= offset {
			spanIndex++
		}
		kind, base := syntax.Plain, syntax.Plain
		if spanIndex < len(spans) && spans[spanIndex].Start <= offset {
			kind, base = spans[spanIndex].Kind, spans[spanIndex].Base
		}
		changed := kind != currentKind || base != currentBase

		switch {
		case character == '\t':
			flush()
			column += tabWidth - column%tabWidth
		case character == ' ' && (len(current) == 0 || changed):
			flush()
			column++
		default:
			if len(current) > 0 && changed {
				flush()
			}
			if len(current) == 0 {
				currentKind, currentBase = kind, base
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
