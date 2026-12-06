// Package syntax colours source code: it splits each line into spans of token
// kinds. Only Go is understood; other files come back without spans.
package syntax

import (
	"go/scanner"
	"go/token"
	"path"
	"strings"
)

// Kind is the colour class of a span.
type Kind int

const (
	Plain Kind = iota
	Keyword
	String
	Number
	Comment
	Builtin
	Function
)

// Span is a byte range [Start, End) within one line.
type Span struct {
	Start int
	End   int
	Kind  Kind
}

// Supported reports whether files with this name get colours.
func Supported(name string) bool {
	return path.Ext(name) == ".go"
}

// Highlight tokenizes a whole Go source and returns the spans of each line;
// the result has one entry per line of source. Tokenizing the whole file,
// rather than line by line, keeps raw strings and block comments that span
// several lines coloured correctly.
func Highlight(source string) [][]Span {
	lineStarts := []int{0}
	for index := 0; index < len(source); index++ {
		if source[index] == '\n' {
			lineStarts = append(lineStarts, index+1)
		}
	}
	spans := make([][]Span, len(lineStarts))

	fileSet := token.NewFileSet()
	file := fileSet.AddFile("", fileSet.Base(), len(source))
	var tokenizer scanner.Scanner
	tokenizer.Init(file, []byte(source), func(token.Position, string) {}, scanner.ScanComments)

	line := 0
	add := func(start int, end int, kind Kind) {
		for line+1 < len(lineStarts) && lineStarts[line+1] <= start {
			line++
		}
		// Split a token that crosses line ends into one span per line.
		for current := line; start < end; current++ {
			lineEnd := len(source)
			if current+1 < len(lineStarts) {
				lineEnd = lineStarts[current+1] - 1
			}
			stop := min(end, lineEnd)
			if stop > start {
				spans[current] = append(spans[current], Span{
					Start: start - lineStarts[current],
					End:   stop - lineStarts[current],
					Kind:  kind,
				})
			}
			if current+1 >= len(lineStarts) {
				break
			}
			start = lineStarts[current+1]
		}
	}

	type pending struct {
		start int
		end   int
		valid bool
	}
	var lastIdentifier pending

	for {
		position, kind, literal := tokenizer.Scan()
		if kind == token.EOF {
			break
		}
		if kind == token.SEMICOLON && literal == "\n" {
			continue // inserted automatically, not in the source
		}
		start := file.Offset(position)

		if lastIdentifier.valid {
			identifierKind := Plain
			name := source[lastIdentifier.start:lastIdentifier.end]
			if kind == token.LPAREN {
				identifierKind = Function
			}
			if builtins[name] {
				identifierKind = Builtin
			}
			if identifierKind != Plain {
				add(lastIdentifier.start, lastIdentifier.end, identifierKind)
			}
			lastIdentifier.valid = false
		}

		length := len(literal)
		if literal == "" {
			length = len(kind.String())
		}
		end := min(start+length, len(source))
		if kind == token.COMMENT || kind == token.STRING {
			end = tokenEnd(source, start, kind)
		}

		switch {
		case kind == token.IDENT:
			lastIdentifier = pending{start: start, end: end, valid: true}
		case kind.IsKeyword():
			add(start, end, Keyword)
		case kind == token.STRING || kind == token.CHAR:
			add(start, end, String)
		case kind == token.INT || kind == token.FLOAT || kind == token.IMAG:
			add(start, end, Number)
		case kind == token.COMMENT:
			add(start, end, Comment)
		}
	}
	if lastIdentifier.valid {
		name := source[lastIdentifier.start:lastIdentifier.end]
		if builtins[name] {
			add(lastIdentifier.start, lastIdentifier.end, Builtin)
		}
	}
	return spans
}

// tokenEnd measures comments and strings in the source itself: the scanner's
// literal drops carriage returns, so its length can fall short.
func tokenEnd(source string, start int, kind token.Token) int {
	rest := source[start:]
	switch {
	case kind == token.COMMENT && strings.HasPrefix(rest, "//"):
		if index := strings.IndexByte(rest, '\n'); index >= 0 {
			return start + index
		}
		return len(source)
	case kind == token.COMMENT:
		if index := strings.Index(rest[2:], "*/"); index >= 0 {
			return start + 2 + index + 2
		}
		return len(source)
	case strings.HasPrefix(rest, "`"):
		if index := strings.IndexByte(rest[1:], '`'); index >= 0 {
			return start + 1 + index + 1
		}
		return len(source)
	}
	// An interpreted string ends at the first unescaped quote on its line.
	for index := 1; index < len(rest); index++ {
		switch rest[index] {
		case '\\':
			index++
		case '"', '\n':
			return start + index + 1
		}
	}
	return len(source)
}

var builtins = map[string]bool{
	"true": true, "false": true, "nil": true, "iota": true,
	"bool": true, "byte": true, "rune": true, "string": true, "error": true, "any": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
	"float32": true, "float64": true, "complex64": true, "complex128": true, "comparable": true,
	"append": true, "cap": true, "clear": true, "close": true, "complex": true, "copy": true,
	"delete": true, "imag": true, "len": true, "make": true, "max": true, "min": true,
	"new": true, "panic": true, "print": true, "println": true, "real": true, "recover": true,
}
