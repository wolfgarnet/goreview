package scope

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// Go ---------------------------------------------------------------------

// goFinder knows the line span of every top-level declaration, doc comment
// included.
type goFinder struct {
	declarations []span
	maxLines     int
}

// newGoFinder parses source; nil when it yields no declarations at all, so
// the caller can fall back. A file with syntax errors still gives the
// declarations the parser could read.
func newGoFinder(source string, maxLines int) *goFinder {
	fileSet := token.NewFileSet()
	file, _ := parser.ParseFile(fileSet, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	line := func(position token.Pos) int { return fileSet.Position(position).Line - 1 }
	finder := &goFinder{maxLines: maxLines}
	for _, declaration := range file.Decls {
		var doc *ast.CommentGroup
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			doc = typed.Doc
		case *ast.GenDecl:
			doc = typed.Doc
		case *ast.BadDecl:
			continue
		}
		start := declaration.Pos()
		if doc != nil {
			start = doc.Pos()
		}
		finder.declarations = append(finder.declarations, span{first: line(start), last: line(declaration.End())})
	}
	if len(finder.declarations) == 0 {
		return nil
	}
	return finder
}

func (finder *goFinder) around(first int, last int) ([]span, bool) {
	var spans []span
	whole := true
	for _, declaration := range finder.declarations {
		if declaration.last < first || declaration.first > last {
			continue
		}
		if declaration.size() <= finder.maxLines {
			spans = append(spans, declaration)
			continue
		}
		// Too long to show whole: its first and last line still say which
		// declaration this is.
		whole = false
		spans = append(spans, span{declaration.first, declaration.first}, span{declaration.last, declaration.last})
	}
	return spans, whole && len(spans) > 0
}

// JSON -------------------------------------------------------------------

// container is one {} or [] and the index of the container around it.
type container struct {
	span
	parent int
}

type jsonFinder struct {
	containers []container
	maxLines   int
}

// newJSONFinder scans the brackets of source, skipping strings; nil when they
// do not balance.
func newJSONFinder(source string, maxLines int) *jsonFinder {
	finder := &jsonFinder{maxLines: maxLines}
	var open []int
	line := 0
	inString := false
	for index := 0; index < len(source); index++ {
		character := source[index]
		switch {
		case character == '\n':
			line++
		case inString && character == '\\':
			index++
		case character == '"':
			inString = !inString
		case inString:
		case character == '{' || character == '[':
			parent := -1
			if len(open) > 0 {
				parent = open[len(open)-1]
			}
			finder.containers = append(finder.containers, container{span: span{first: line, last: -1}, parent: parent})
			open = append(open, len(finder.containers)-1)
		case character == '}' || character == ']':
			if len(open) == 0 {
				return nil
			}
			finder.containers[open[len(open)-1]].last = line
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 || len(finder.containers) == 0 {
		return nil
	}
	return finder
}

// around starts at the innermost container holding the whole change and
// widens a level at a time while the wider container still fits the cap.
func (finder *jsonFinder) around(first int, last int) ([]span, bool) {
	innermost := -1
	for index, candidate := range finder.containers {
		if candidate.first <= first && candidate.last >= last {
			if innermost < 0 || candidate.size() <= finder.containers[innermost].size() {
				innermost = index
			}
		}
	}
	if innermost < 0 {
		return nil, false
	}
	chosen := finder.containers[innermost]
	if chosen.size() > finder.maxLines {
		// Even the innermost is too long: keep its opening line, which
		// names it, and let fixed lines show the change.
		return []span{{chosen.first, chosen.first}}, false
	}
	for chosen.parent >= 0 && finder.containers[chosen.parent].size() <= finder.maxLines {
		chosen = finder.containers[chosen.parent]
	}
	return []span{chosen.span}, true
}

// Indentation ------------------------------------------------------------

type indentationFinder struct {
	lines    []string
	maxLines int
	tabWidth int
}

func newIndentationFinder(source string, settings Settings) *indentationFinder {
	return &indentationFinder{
		lines:    strings.Split(strings.TrimSuffix(source, "\n"), "\n"),
		maxLines: settings.IndentationMaxLines,
		tabWidth: max(1, settings.TabWidth),
	}
}

// indent is a line's indentation in columns, or -1 for a blank line.
func (finder *indentationFinder) indent(line int) int {
	columns := 0
	for _, character := range finder.lines[line] {
		switch character {
		case ' ':
			columns++
		case '\t':
			columns += finder.tabWidth - columns%finder.tabWidth
		default:
			return columns
		}
	}
	return -1
}

// around finds the block the change is indented within: up to the nearest
// line above indented less (the block's header), down to where indentation
// returns to the header's, taking a closing line at the header's indent
// with it.
func (finder *indentationFinder) around(first int, last int) ([]span, bool) {
	if first >= len(finder.lines) {
		return nil, false
	}
	last = min(last, len(finder.lines)-1)
	base := -1
	for line := first; line <= last; line++ {
		if indent := finder.indent(line); indent >= 0 && (base < 0 || indent < base) {
			base = indent
		}
	}
	if base <= 0 {
		return nil, false // top level, or only blank lines: no enclosing block
	}

	header := -1
	for line := first - 1; line >= 0; line-- {
		if indent := finder.indent(line); indent >= 0 && indent < base {
			header = line
			break
		}
	}
	if header < 0 {
		return nil, false
	}
	headerIndent := finder.indent(header)

	end := len(finder.lines) - 1
	for line := last + 1; line < len(finder.lines); line++ {
		indent := finder.indent(line)
		if indent < 0 || indent > headerIndent {
			continue
		}
		end = line - 1
		if indent == headerIndent && closes(finder.lines[line]) {
			end = line
		}
		break
	}
	for end > last && finder.indent(end) < 0 {
		end-- // trailing blank lines are not part of the block
	}

	block := span{header, end}
	if block.size() > finder.maxLines {
		return []span{{header, header}}, false
	}
	return []span{block}, true
}

// closes reports whether a line ends a block: a closing bracket or tag, or an
// end keyword.
func closes(line string) bool {
	trimmed := strings.TrimSpace(line)
	for _, prefix := range []string{"}", "]", ")", "</", "end"} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}
