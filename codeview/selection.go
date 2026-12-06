package codeview

import (
	"strings"
	"unicode/utf8"

	"github.com/wolfgarnet/goreview/diff"
)

// Position is a caret place in the view: before display column Column of row
// Row. Rows are rebuilt by folding, reloads and notes, so a selection held as
// positions is cleared whenever they are.
type Position struct {
	Row    int
	Column int
}

func (position Position) before(other Position) bool {
	return position.Row < other.Row || (position.Row == other.Row && position.Column < other.Column)
}

// Selection is the text between an anchor, where the drag began, and a head,
// where it is now; either may come first. When split, a selection keeps to
// one pane: Right for the new file's, else the old file's.
type Selection struct {
	Anchor Position
	Head   Position
	Right  bool
}

// Ordered returns the selection's start and end.
func (selection Selection) Ordered() (Position, Position) {
	if selection.Head.before(selection.Anchor) {
		return selection.Head, selection.Anchor
	}
	return selection.Anchor, selection.Head
}

// Empty reports whether the selection covers nothing.
func (selection Selection) Empty() bool {
	return selection.Anchor == selection.Head
}

// ColumnsOnRow is the display-column range the selection covers on row,
// for highlighting: ok false for a row outside it. A row the selection runs
// through to the next includes one column past the line's end, standing for
// the line break.
func (selection Selection) ColumnsOnRow(row int, width int) (int, int, bool) {
	start, end := selection.Ordered()
	if row < start.Row || row > end.Row || selection.Empty() {
		return 0, 0, false
	}
	first, last := 0, width+1
	if row == start.Row {
		first = start.Column
	}
	if row == end.Row {
		last = end.Column
	}
	return first, last, last > first
}

// SelectedText is the text of the selection as shown: the code of each line
// row it touches, cut at the start and end columns, joined by newlines. Fold
// and note rows add nothing, nor do empty cells of split rows, so what is
// copied is what was seen. Tabs come out as tabs, not the spaces they are
// drawn as.
func SelectedText(rows []Row, lines []diff.Line, selection Selection, tabWidth int) string {
	if selection.Empty() {
		return ""
	}
	start, end := selection.Ordered()
	var parts []string
	for index := max(0, start.Row); index <= end.Row && index < len(rows); index++ {
		if rows[index].Kind != RowLine {
			continue
		}
		lineIndex := rows[index].Line
		if selection.Right {
			lineIndex = rows[index].Right
		}
		if lineIndex < 0 {
			continue
		}
		text := lines[lineIndex].Text
		from, to := 0, len(text)
		if index == start.Row {
			from = OffsetAtColumn(text, start.Column, tabWidth)
		}
		if index == end.Row {
			to = OffsetAtColumn(text, end.Column, tabWidth)
		}
		parts = append(parts, text[from:max(from, to)])
	}
	return strings.Join(parts, "\n")
}

// OffsetAtColumn is the byte offset in text of the caret before display
// column column, with tabs expanded to tabWidth. A column inside a tab's
// width lands after the tab; one past the end lands at the end.
func OffsetAtColumn(text string, column int, tabWidth int) int {
	current := 0
	for offset := 0; offset < len(text); {
		if current >= column {
			return offset
		}
		character, size := utf8.DecodeRuneInString(text[offset:])
		if character == '\t' {
			current += tabWidth - current%tabWidth
		} else {
			current++
		}
		offset += size
	}
	return len(text)
}

// ChangeText is the code of a change, for copying when nothing is selected:
// its new lines, or its old lines when it only removes.
func ChangeText(lines []diff.Line, first int, last int) string {
	var added, removed []string
	for _, line := range lines[first : last+1] {
		if line.Kind == diff.Added {
			added = append(added, line.Text)
		} else {
			removed = append(removed, line.Text)
		}
	}
	if len(added) > 0 {
		return strings.Join(added, "\n")
	}
	return strings.Join(removed, "\n")
}
