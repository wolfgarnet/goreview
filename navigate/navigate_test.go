package navigate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeModule writes a module of files (path → content) into a fresh
// directory and returns it.
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for path, content := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	return root
}

var module = map[string]string{
	"go.mod": "module example.com/m\n\ngo 1.22\n",
	"shape/shape.go": `package shape

type Square struct {
	Side int
}

func (square Square) Area() int {
	return square.Side * square.Side
}
`,
	"main.go": `package main

import "example.com/m/shape"

func main() {
	square := shape.Square{Side: 2}
	println(square.Area(), len("x"))
}
`,
	"main_test.go": `package main

import (
	"testing"

	"example.com/m/shape"
)

func TestArea(t *testing.T) {
	_ = shape.Square{Side: 3}.Area()
}
`,
}

// at is the line (1-based) and byte column of the first occurrence of
// marker in the file, offset by shift bytes.
func at(t *testing.T, path string, marker string, shift int) (int, int) {
	t.Helper()
	for index, line := range strings.Split(module[path], "\n") {
		if column := strings.Index(line, marker); column >= 0 {
			return index + 1, column + shift
		}
	}
	t.Fatalf("%q not in %s", marker, path)
	return 0, 0
}

func loadModule(t *testing.T, overlay map[string][]byte) (*Index, string) {
	t.Helper()
	root := writeModule(t, module)
	directory, err := ModuleDirectory(root)
	require.NoError(t, err)
	index, err := Load(context.Background(), directory, root, overlay)
	require.NoError(t, err)
	return index, root
}

func TestDefinition(t *testing.T) {
	index, _ := loadModule(t, nil)
	testCases := []struct {
		name       string
		path       string
		marker     string
		shift      int
		wantPath   string
		wantMarker string
		wantName   string
	}{
		{name: "a method across packages", path: "main.go", marker: "Area()", shift: 1, wantPath: "shape/shape.go", wantMarker: "Area()", wantName: "Area"},
		{name: "a type across packages", path: "main.go", marker: "Square{", shift: 0, wantPath: "shape/shape.go", wantMarker: "Square struct", wantName: "Square"},
		{name: "a field", path: "main.go", marker: "Side:", shift: 0, wantPath: "shape/shape.go", wantMarker: "Side int", wantName: "Side"},
		{name: "a local variable", path: "main.go", marker: "square.Area", shift: 2, wantPath: "main.go", wantMarker: "square :=", wantName: "square"},
		{name: "from a test file", path: "main_test.go", marker: "Area()", shift: 0, wantPath: "shape/shape.go", wantMarker: "Area()", wantName: "Area"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			line, column := at(t, testCase.path, testCase.marker, testCase.shift)
			location, name, ok := index.Definition(testCase.path, line, column)
			require.True(t, ok)
			wantLine, wantColumn := at(t, testCase.wantPath, testCase.wantMarker, 0)
			assert.Equal(t, Location{Path: testCase.wantPath, Line: wantLine, Column: wantColumn, Length: len(testCase.wantName)}, location)
			assert.Equal(t, testCase.wantName, name)
		})
	}
}

func TestDefinitionNotFound(t *testing.T) {
	index, _ := loadModule(t, nil)
	line, column := at(t, "main.go", "len(", 0)
	_, _, ok := index.Definition("main.go", line, column)
	assert.False(t, ok, "a built-in has no source")

	line, column = at(t, "main.go", "{Side", 0)
	_, _, ok = index.Definition("main.go", line, column)
	assert.False(t, ok, "punctuation is no identifier")

	_, _, ok = index.Definition("missing.go", 1, 0)
	assert.False(t, ok)
}

func TestReferences(t *testing.T) {
	index, _ := loadModule(t, nil)
	line, column := at(t, "shape/shape.go", "Area()", 0)
	references, name, ok := index.References("shape/shape.go", line, column)
	require.True(t, ok)
	assert.Equal(t, "Area", name)

	var places []string
	for _, reference := range references {
		places = append(places, reference.Path)
	}
	assert.Equal(t, []string{"main.go", "main_test.go", "shape/shape.go"}, places,
		"the definition and the uses in another package and in its test, sorted, each once")
	assert.Equal(t, "\tprintln(square.Area(), len(\"x\"))", references[0].Text)
}

func TestOverlayReplacesTheWorkingTree(t *testing.T) {
	// The reviewed shape.go adds a blank line, so Area moves down one line.
	reviewed := strings.Replace(module["shape/shape.go"], "type Square", "\ntype Square", 1)
	root := writeModule(t, module)
	overlay := map[string][]byte{filepath.Join(root, "shape", "shape.go"): []byte(reviewed)}
	index, err := Load(context.Background(), root, root, overlay)
	require.NoError(t, err)

	line, column := at(t, "main.go", "Area()", 0)
	location, _, ok := index.Definition("main.go", line, column)
	require.True(t, ok)
	wantLine, _ := at(t, "shape/shape.go", "Area()", 0)
	assert.Equal(t, wantLine+1, location.Line)
}

func TestModuleDirectoryOutsideAModule(t *testing.T) {
	t.Setenv("GO111MODULE", "on")
	_, err := ModuleDirectory(t.TempDir())
	assert.ErrorIs(t, err, ErrNoModule)
}

func TestIdentifier(t *testing.T) {
	index, _ := loadModule(t, nil)
	testCases := []struct {
		name        string
		marker      string
		shift       int
		wantMarker  string
		wantLength  int
		wantDefined bool
		wantOK      bool
	}{
		{name: "anywhere in a name gives the whole name", marker: "Area()", shift: 2, wantMarker: "Area()", wantLength: 4, wantDefined: true, wantOK: true},
		{name: "a built-in names something, defined nowhere", marker: "len(", shift: 1, wantMarker: "len(", wantLength: 3, wantDefined: false, wantOK: true},
		{name: "punctuation is nothing", marker: "{Side", shift: 0, wantOK: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			line, column := at(t, "main.go", testCase.marker, testCase.shift)
			start, length, defined, ok := index.Identifier("main.go", line, column)
			require.Equal(t, testCase.wantOK, ok)
			if !ok {
				return
			}
			_, wantStart := at(t, "main.go", testCase.wantMarker, 0)
			assert.Equal(t, wantStart, start)
			assert.Equal(t, testCase.wantLength, length)
			assert.Equal(t, testCase.wantDefined, defined)
		})
	}
}
