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
func AddNotes(file *review.File, rows []Row, columns int, hidden map[int]bool) []Row {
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
		for index, line := range Wrap(note, columns) {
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

// Wrap breaks text into lines of at most columns characters, at spaces
// where it can and mid-word where a word is longer than a line. Newlines in
// the text start new lines.
func Wrap(text string, columns int) []string {
	columns = max(columns, 1)
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		current := ""
		for _, word := range words {
			for utf8.RuneCountInString(word) > columns {
				if current != "" {
					lines = append(lines, current)
					current = ""
				}
				runes := []rune(word)
				lines = append(lines, string(runes[:columns]))
				word = string(runes[columns:])
			}
			switch {
			case current == "":
				current = word
			case utf8.RuneCountInString(current)+1+utf8.RuneCountInString(word) <= columns:
				current += " " + word
			default:
				lines = append(lines, current)
				current = word
			}
		}
		if current != "" {
			lines = append(lines, current)
		}
	}
	return lines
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
