package navigate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSymbols(t *testing.T) {
	index, _ := loadModule(t, nil)
	symbols := index.Symbols()
	byName := map[string]Symbol{}
	for _, symbol := range symbols {
		byName[symbol.Name] = symbol
	}
	require.Contains(t, byName, "Square")
	assert.Equal(t, "type", byName["Square"].Kind)
	assert.Equal(t, "shape", byName["Square"].Package)
	line, column := at(t, "shape/shape.go", "Square struct", 0)
	assert.Equal(t, Location{Path: "shape/shape.go", Line: line, Column: column, Length: len("Square")}, byName["Square"].Location)

	assert.Equal(t, "method", byName["Square.Area"].Kind, "a method by its receiver")
	assert.Equal(t, "func", byName["main"].Kind)
	assert.Equal(t, "func", byName["TestArea"].Kind, "tests too")
	assert.Equal(t, "Square", symbols[0].Name, "sorted by name")
}

func TestReceiverName(t *testing.T) {
	for source, want := range map[string]string{
		"func (box *Box[T]) Get() T":       "Box",
		"func (pair Pair[K, V]) Key() K":   "Pair",
		"func (plain Plain) Name() string": "Plain",
	} {
		assert.Equal(t, want, receiverOf(t, source))
	}
}

// receiverOf parses a method and names its receiver's type.
func receiverOf(t *testing.T, source string) string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "x.go", "package p\n"+source+" { panic(0) }", 0)
	require.NoError(t, err)
	return receiverName(file.Decls[0].(*ast.FuncDecl).Recv.List[0].Type)
}
