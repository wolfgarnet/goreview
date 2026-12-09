package scope

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"strings"
)

// Unit is a code unit around a line, whole, for asking about it.
type Unit struct {
	// First and Last are lines of the source, 0-based and inclusive.
	First int
	Last  int
	// Name says which unit it is, for a menu: "func fetch", "type Pull",
	// "scripts.test", or a block's first line.
	Name string
}

// maxNameLength cuts long names, such as a block's first line.
const maxNameLength = 40

// Enclosing finds the innermost unit around one line of source: a Go
// declaration, a JSON object or array, a TypeScript function, type, member
// or test, a CSS rule, or an indented block. Unlike the
// context shown around changes, it is never capped: the caller decides how
// much to send.
func Enclosing(source string, kind Kind, line int, tabWidth int) (Unit, bool) {
	var unit Unit
	var ok bool
	switch kind {
	case Go:
		unit, ok = enclosingGo(source, line)
	case JSON:
		unit, ok = enclosingJSON(source, line)
	case Script, ScriptJSX, CSS, SCSS:
		unit, ok = enclosingBrackets(source, kind, line)
		if !ok {
			unit, ok = enclosingBlock(source, line, tabWidth)
		}
	case Indentation, Auto:
		unit, ok = enclosingBlock(source, line, tabWidth)
	}
	if ok {
		unit.Name = cut(unit.Name)
	}
	return unit, ok
}

func cut(name string) string {
	runes := []rune(name)
	if len(runes) > maxNameLength {
		return string(runes[:maxNameLength-1]) + "…"
	}
	return name
}

// enclosingGo is the top-level declaration around a line, doc comment
// included. In a group, a type is its own unit; a const or var group is
// one unit. Imports are no unit.
func enclosingGo(source string, line int) (Unit, bool) {
	fileSet := token.NewFileSet()
	file, _ := parser.ParseFile(fileSet, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return Unit{}, false
	}
	lineOf := func(position token.Pos) int { return fileSet.Position(position).Line - 1 }
	spans := func(doc *ast.CommentGroup, node ast.Node) (int, int) {
		start := node.Pos()
		if doc != nil {
			start = doc.Pos()
		}
		return lineOf(start), lineOf(node.End())
	}
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			first, last := spans(typed.Doc, typed)
			if line >= first && line <= last {
				return Unit{First: first, Last: last, Name: functionName(typed)}, true
			}
		case *ast.GenDecl:
			if typed.Tok == token.IMPORT {
				continue
			}
			first, last := spans(typed.Doc, typed)
			if line < first || line > last {
				continue
			}
			if !typed.Lparen.IsValid() {
				return Unit{First: first, Last: last, Name: specName(typed.Tok, typed.Specs[0])}, true
			}
			for _, spec := range typed.Specs {
				if typeSpec, isType := spec.(*ast.TypeSpec); isType {
					specFirst, specLast := spans(typeSpec.Doc, typeSpec)
					if line >= specFirst && line <= specLast {
						return Unit{First: specFirst, Last: specLast, Name: "type " + typeSpec.Name.Name}, true
					}
				}
			}
			return Unit{First: first, Last: last, Name: typed.Tok.String() + " (…)"}, true
		}
	}
	return Unit{}, false
}

func functionName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return "func " + function.Name.Name
	}
	return fmt.Sprintf("method (%s) %s", typeName(function.Recv.List[0].Type), function.Name.Name)
}

// typeName writes a receiver's type the way it reads in code.
func typeName(expression ast.Expr) string {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.StarExpr:
		return "*" + typeName(typed.X)
	case *ast.IndexExpr:
		return typeName(typed.X) + "[" + typeName(typed.Index) + "]"
	case *ast.IndexListExpr:
		var names []string
		for _, index := range typed.Indices {
			names = append(names, typeName(index))
		}
		return typeName(typed.X) + "[" + strings.Join(names, ", ") + "]"
	case *ast.SelectorExpr:
		return typeName(typed.X) + "." + typed.Sel.Name
	}
	return "?"
}

func specName(keyword token.Token, spec ast.Spec) string {
	switch typed := spec.(type) {
	case *ast.TypeSpec:
		return "type " + typed.Name.Name
	case *ast.ValueSpec:
		var names []string
		for _, name := range typed.Names {
			names = append(names, name.Name)
		}
		return keyword.String() + " " + strings.Join(names, ", ")
	}
	return keyword.String()
}

// jsonContainer is one {} or [] with the path that leads to it.
type jsonContainer struct {
	span
	path string
	// object, key and index track where the next child goes.
	object bool
	key    string
	index  int
}

// enclosingJSON is the innermost object or array around a line, named by
// the keys and indices that lead to it.
func enclosingJSON(source string, line int) (Unit, bool) {
	var all []*jsonContainer
	var open []*jsonContainer
	current := 0
	inString := false
	var text strings.Builder
	lastString := ""
	for index := 0; index < len(source); index++ {
		character := source[index]
		if inString {
			switch character {
			case '\\':
				index++
			case '"':
				inString, lastString = false, text.String()
			default:
				text.WriteByte(character)
			}
			if character == '\n' {
				current++
			}
			continue
		}
		switch character {
		case '\n':
			current++
		case '"':
			inString = true
			text.Reset()
		case ':':
			if len(open) > 0 && open[len(open)-1].object {
				open[len(open)-1].key = lastString
			}
		case ',':
			if len(open) > 0 && !open[len(open)-1].object {
				open[len(open)-1].index++
			}
		case '{', '[':
			path := ""
			if len(open) > 0 {
				parent := open[len(open)-1]
				switch {
				case parent.object && parent.path == "":
					path = parent.key
				case parent.object:
					path = parent.path + "." + parent.key
				default:
					path = fmt.Sprintf("%s[%d]", parent.path, parent.index)
				}
			}
			container := &jsonContainer{span: span{first: current, last: -1}, path: path, object: character == '{'}
			all = append(all, container)
			open = append(open, container)
		case '}', ']':
			if len(open) == 0 {
				return Unit{}, false
			}
			open[len(open)-1].last = current
			open = open[:len(open)-1]
		}
	}
	var innermost *jsonContainer
	for _, container := range all {
		if container.last >= 0 && container.first <= line && container.last >= line &&
			(innermost == nil || container.size() <= innermost.size()) {
			innermost = container
		}
	}
	if innermost == nil {
		return Unit{}, false
	}
	name := innermost.path
	switch {
	case name == "" && innermost.object:
		name = "the top-level object"
	case name == "":
		name = "the top-level array"
	}
	return Unit{First: innermost.first, Last: innermost.last, Name: name}, true
}

// enclosingBlock is the indented block a line is in, or the one it heads.
// A line at the top level with nothing indented under it is in no block.
func enclosingBlock(source string, line int, tabWidth int) (Unit, bool) {
	finder := newIndentationFinder(source, Settings{IndentationMaxLines: math.MaxInt, TabWidth: tabWidth})
	if line < 0 || line >= len(finder.lines) || finder.indent(line) < 0 {
		return Unit{}, false
	}
	// A header: the block starts here, so ask about its first child.
	asked := line
	for next := line + 1; next < len(finder.lines); next++ {
		if indent := finder.indent(next); indent >= 0 {
			if indent > finder.indent(line) {
				asked = next
			}
			break
		}
	}
	spans, _ := finder.around(asked, asked)
	if len(spans) == 0 {
		return Unit{}, false
	}
	block := spans[0]
	return Unit{First: block.first, Last: block.last, Name: strings.TrimSpace(finder.lines[block.first])}, true
}
