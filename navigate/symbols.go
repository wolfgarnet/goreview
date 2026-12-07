package navigate

import (
	"go/ast"
	"go/token"
	"sort"
)

// Symbol is a declaration at package level: a function, a method, a type,
// a constant or a variable.
type Symbol struct {
	// Name is the name as written to find it: "Square", "Square.Area".
	Name string
	// Kind is func, method, type, const or var.
	Kind    string
	Package string
	Location
}

// Symbols are the module's package-level declarations, sorted by name,
// worked out on first need and kept.
func (index *Index) Symbols() []Symbol {
	if index.symbols != nil {
		return index.symbols
	}
	symbols := []Symbol{}
	for _, file := range index.files {
		add := func(name *ast.Ident, prefix string, kind string) {
			if name == nil || name.Name == "_" {
				return
			}
			symbols = append(symbols, Symbol{
				Name:     prefix + name.Name,
				Kind:     kind,
				Package:  file.syntax.Name.Name,
				Location: index.location(name.Pos(), len(name.Name)),
			})
		}
		for _, declaration := range file.syntax.Decls {
			switch declared := declaration.(type) {
			case *ast.FuncDecl:
				if declared.Recv == nil || len(declared.Recv.List) == 0 {
					add(declared.Name, "", "func")
					continue
				}
				add(declared.Name, receiverName(declared.Recv.List[0].Type)+".", "method")
			case *ast.GenDecl:
				for _, spec := range declared.Specs {
					switch named := spec.(type) {
					case *ast.TypeSpec:
						add(named.Name, "", "type")
					case *ast.ValueSpec:
						kind := "var"
						if declared.Tok == token.CONST {
							kind = "const"
						}
						for _, name := range named.Names {
							add(name, "", kind)
						}
					}
				}
			}
		}
	}
	sort.SliceStable(symbols, func(first int, second int) bool {
		if symbols[first].Name != symbols[second].Name {
			return symbols[first].Name < symbols[second].Name
		}
		return symbols[first].Path < symbols[second].Path
	})
	index.symbols = symbols
	return symbols
}

// receiverName is a method's receiver type without pointer or type
// parameters: "Square" for (square *Square[T]).
func receiverName(expression ast.Expr) string {
	for {
		switch typed := expression.(type) {
		case *ast.StarExpr:
			expression = typed.X
		case *ast.IndexExpr:
			expression = typed.X
		case *ast.IndexListExpr:
			expression = typed.X
		case *ast.ParenExpr:
			expression = typed.X
		case *ast.Ident:
			return typed.Name
		default:
			return "?"
		}
	}
}
