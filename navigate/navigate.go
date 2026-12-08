// Package navigate answers "where is this defined" and "where is this used"
// for Go code, from the compiler's own type information
// (golang.org/x/tools/go/packages).
//
// Loading type-checks the whole module, tests included — seconds on a large
// one — so callers run Load in the background and query the Index once it
// is ready. Queries are quick and safe to make from the UI.
package navigate

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/objectpath"
)

// Location is a place in a file: Path is relative to the repository root for
// files inside it, absolute for others (the standard library, the module
// cache). Line is 1-based, Column a 0-based byte offset in the line.
type Location struct {
	Path   string
	Line   int
	Column int
	// Length is the identifier's length in bytes, for highlighting.
	Length int
}

// Reference is one use of an identifier: where, and the line's text.
type Reference struct {
	Location
	Text string
}

// Index is a type-checked module.
type Index struct {
	root     string // repository root, that Location paths are relative to
	fileSet  *token.FileSet
	packages []*packages.Package
	// files maps an absolute file path to its syntax and the package that
	// type-checked it. A file in several packages (a package and its test
	// variant) keeps the first.
	files map[string]indexedFile
	// symbols are kept once Symbols works them out.
	symbols []Symbol
}

type indexedFile struct {
	syntax  *ast.File
	pkg     *packages.Package
	content []byte
	lines   []string // content split into lines on first need, by lineText
}

// ErrNoModule is returned by ModuleDirectory when the repository is not a Go
// module, so there is nothing to navigate.
var ErrNoModule = errors.New("not a Go module")

// ModuleDirectory is the directory of the Go module the repository at
// directory belongs to.
func ModuleDirectory(directory string) (string, error) {
	command := exec.Command("go", "env", "GOMOD")
	command.Dir = directory
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("go env GOMOD: %w", err)
	}
	module := strings.TrimSpace(string(output))
	if module == "" || module == "/dev/null" || module == "NUL" {
		return "", ErrNoModule
	}
	return filepath.Dir(module), nil
}

// Load type-checks every package of the module at moduleDirectory, tests
// included. root is the repository root Location paths are made relative to.
// overlay replaces the content of files (absolute path → content), so a
// review of a commit range navigates the reviewed code, not whatever the
// working tree holds.
func Load(ctx context.Context, moduleDirectory string, root string, overlay map[string][]byte) (*Index, error) {
	config := &packages.Config{
		Context: ctx,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo,
		Dir:     moduleDirectory,
		Tests:   true,
		Overlay: overlay,
		Fset:    token.NewFileSet(),
	}
	loaded, err := packages.Load(config, "./...")
	if err != nil {
		return nil, fmt.Errorf("loading the module's packages: %w", err)
	}
	index := &Index{root: root, fileSet: config.Fset, packages: loaded, files: map[string]indexedFile{}}
	for _, pkg := range loaded {
		for _, syntax := range pkg.Syntax {
			tokenFile := config.Fset.File(syntax.Pos())
			if tokenFile == nil {
				continue
			}
			path := tokenFile.Name()
			if _, seen := index.files[path]; seen {
				continue
			}
			content := overlay[path]
			if content == nil {
				content, _ = os.ReadFile(path) // only for reference lines; nil is fine
			}
			index.files[path] = indexedFile{syntax: syntax, pkg: pkg, content: content}
		}
	}
	return index, nil
}

// Definition is where the identifier at a place is defined. ok is false when
// there is no identifier there, or it has no definition in source (a
// built-in such as len or int).
func (index *Index) Definition(path string, line int, column int) (Location, string, bool) {
	object, _, ok := index.objectAt(path, line, column)
	if !ok || !object.Pos().IsValid() {
		return Location{}, "", false
	}
	return index.location(object.Pos(), len(object.Name())), object.Name(), true
}

// Identifier is the identifier at a place, for showing it as clickable:
// its start (a byte offset in the line) and length, and whether it has a
// definition in source. ok is false where there is no identifier naming
// anything.
func (index *Index) Identifier(path string, line int, column int) (start int, length int, defined bool, ok bool) {
	object, identifier, found := index.objectAt(path, line, column)
	if !found {
		return 0, 0, false, false
	}
	position := index.fileSet.Position(identifier.Pos())
	return position.Column - 1, len(identifier.Name), object.Pos().IsValid(), true
}

// References is every use of the identifier at a place, its definition
// included, in path and line order; name is the identifier's name.
func (index *Index) References(path string, line int, column int) ([]Reference, string, bool) {
	target, _, ok := index.objectAt(path, line, column)
	if !ok {
		return nil, "", false
	}
	key := objectKey(target)
	seen := map[Location]bool{}
	var references []Reference
	for _, pkg := range index.packages {
		if pkg.TypesInfo == nil {
			continue
		}
		add := func(identifier *ast.Ident, object types.Object) {
			// The name check first: objectKey is costly, and almost every
			// identifier in a module is ruled out by its name alone.
			if object == nil || object.Name() != target.Name() ||
				(object != target && (key == "" || objectKey(object) != key)) {
				return
			}
			location := index.location(identifier.Pos(), len(identifier.Name))
			if seen[location] {
				return // a file shared by a package and its test variant
			}
			seen[location] = true
			references = append(references, Reference{Location: location, Text: index.lineText(identifier.Pos())})
		}
		for identifier, object := range pkg.TypesInfo.Defs {
			add(identifier, object)
		}
		for identifier, object := range pkg.TypesInfo.Uses {
			add(identifier, object)
		}
	}
	sort.Slice(references, func(first int, second int) bool {
		a, b := references[first].Location, references[second].Location
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	return references, target.Name(), true
}

// objectAt finds the identifier covering a place and the object it names.
func (index *Index) objectAt(path string, line int, column int) (types.Object, *ast.Ident, bool) {
	file, ok := index.files[index.absolute(path)]
	if !ok || file.pkg.TypesInfo == nil {
		return nil, nil, false
	}
	tokenFile := index.fileSet.File(file.syntax.Pos())
	if tokenFile == nil || line < 1 || line > tokenFile.LineCount() {
		return nil, nil, false
	}
	position := tokenFile.LineStart(line) + token.Pos(column)

	var found *ast.Ident
	ast.Inspect(file.syntax, func(node ast.Node) bool {
		if node == nil || found != nil || position < node.Pos() || position >= node.End() {
			return false // not on the way to the position: skip the subtree
		}
		if identifier, isIdentifier := node.(*ast.Ident); isIdentifier {
			found = identifier
			return false
		}
		return true
	})
	if found == nil {
		return nil, nil, false
	}
	object := file.pkg.TypesInfo.Uses[found]
	if object == nil {
		object = file.pkg.TypesInfo.Defs[found]
	}
	if object == nil {
		return nil, nil, false
	}
	return object, found, true
}

// objectKey names a package-level object, or a field or method reachable
// from one, the same way in every package: packages that import each other
// see the other's objects through compiler export data, so the same function
// is a different types.Object in its own package and in a caller's. Local
// objects have no key ("") and are compared by identity, which suffices,
// being seen only by their own package.
func objectKey(object types.Object) string {
	if object.Pkg() == nil {
		return ""
	}
	path, err := objectpath.For(object)
	if err != nil {
		return ""
	}
	return object.Pkg().Path() + "#" + string(path)
}

func (index *Index) location(position token.Pos, length int) Location {
	resolved := index.fileSet.Position(position)
	return Location{Path: index.relative(resolved.Filename), Line: resolved.Line, Column: resolved.Column - 1, Length: length}
}

// lineText is the text of the line holding position, from the index's
// copy of the file.
func (index *Index) lineText(position token.Pos) string {
	resolved := index.fileSet.Position(position)
	file, ok := index.files[resolved.Filename]
	if !ok || file.content == nil {
		return ""
	}
	if file.lines == nil {
		file.lines = strings.Split(string(file.content), "\n")
		index.files[resolved.Filename] = file
	}
	if resolved.Line < 1 || resolved.Line > len(file.lines) {
		return ""
	}
	return strings.TrimRight(file.lines[resolved.Line-1], "\r")
}

func (index *Index) absolute(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(index.root, filepath.FromSlash(path))
}

// relative makes a path relative to the repository root, with forward
// slashes like git's, or leaves it absolute when it lies outside.
func (index *Index) relative(path string) string {
	relative, err := filepath.Rel(index.root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}
