package codeview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wolfgarnet/codereview/diff"
)

// Match is one hit of a search: bytes [Start, End) of the file's line Line.
type Match struct {
	Line  int
	Start int
	End   int
}

// FindMatches finds every occurrence of query in the lines, in file order,
// added and removed lines alike. The search ignores case unless the query
// has an upper-case letter. Matches do not overlap.
func FindMatches(lines []diff.Line, query string) []Match {
	if query == "" {
		return nil
	}
	foldCase := !hasUpper(query)
	needle := query
	if foldCase {
		needle = strings.ToLower(query)
	}
	var matches []Match
	for index, line := range lines {
		haystack := line.Text
		if foldCase {
			haystack = lowerSameLength(haystack)
		}
		for offset := 0; offset <= len(haystack)-len(needle); {
			found := strings.Index(haystack[offset:], needle)
			if found < 0 {
				break
			}
			start := offset + found
			matches = append(matches, Match{Line: index, Start: start, End: start + len(needle)})
			offset = start + max(1, len(needle))
		}
	}
	return matches
}

func hasUpper(text string) bool {
	for _, character := range text {
		if unicode.IsUpper(character) {
			return true
		}
	}
	return false
}

// lowerSameLength lowers text rune by rune, keeping any rune whose lower
// case has a different byte length as it is, so byte offsets found in the
// result are offsets in the original.
func lowerSameLength(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))
	for _, character := range text {
		lower := unicode.ToLower(character)
		if utf8.RuneLen(lower) != utf8.RuneLen(character) {
			lower = character
		}
		builder.WriteRune(lower)
	}
	return builder.String()
}

// ColumnAtOffset is the display column of the byte offset in text, with tabs
// expanded to tabWidth: the inverse of OffsetAtColumn.
func ColumnAtOffset(text string, offset int, tabWidth int) int {
	column := 0
	for index, character := range text {
		if index >= offset {
			break
		}
		if character == '\t' {
			column += tabWidth - column%tabWidth
		} else {
			column++
		}
	}
	return column
}

// NextMatch is the index of the first match at or after (line, offset) when
// direction is 1, or the last one before it when -1, wrapping around the
// file; -1 when there are no matches.
func NextMatch(matches []Match, line int, offset int, direction int) int {
	if len(matches) == 0 {
		return -1
	}
	if direction > 0 {
		for index, match := range matches {
			if match.Line > line || (match.Line == line && match.Start >= offset) {
				return index
			}
		}
		return 0
	}
	for index := len(matches) - 1; index >= 0; index-- {
		match := matches[index]
		if match.Line < line || (match.Line == line && match.Start < offset) {
			return index
		}
	}
	return len(matches) - 1
}
