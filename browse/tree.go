package browse

import (
	"slices"
	"strings"
)

// Tree is a repository's files as folders.
type Tree struct {
	root *folder
	// open are the folders shown unfolded, by path.
	open map[string]bool
}

// folder holds its folders and files by name.
type folder struct {
	path    string
	folders map[string]*folder
	files   []string
}

// Row is a line of the tree as shown: a folder or a file, set in by
// depth.
type Row struct {
	// Path is the file's, or the folder's, from the top.
	Path string
	// Name is what the line shows: a file's name, or a folder's, joined
	// with the folders it alone holds ("cmd/goreview").
	Name   string
	Depth  int
	Folder bool
	// Open says a folder shows what it holds.
	Open bool
}

// NewTree makes the tree of paths, every folder folded: a large
// repository opens as its top folders only.
func NewTree(paths []string) *Tree {
	root := &folder{folders: map[string]*folder{}}
	for _, path := range paths {
		parts := strings.Split(path, "/")
		current := root
		for _, part := range parts[:len(parts)-1] {
			next, ok := current.folders[part]
			if !ok {
				next = &folder{path: join(current.path, part), folders: map[string]*folder{}}
				current.folders[part] = next
			}
			current = next
		}
		current.files = append(current.files, parts[len(parts)-1])
	}
	return &Tree{root: root, open: map[string]bool{}}
}

// Rows are the tree's lines: in each folder its folders first, then its
// files, each by name.
func (tree *Tree) Rows() []Row {
	var rows []Row
	var add func(current *folder, depth int)
	add = func(current *folder, depth int) {
		for _, name := range sortedNames(current.folders) {
			shown := current.folders[name]
			label := name
			for len(shown.files) == 0 && len(shown.folders) == 1 {
				// A folder holding one folder only shows as one line.
				for child, next := range shown.folders {
					label += "/" + child
					shown = next
				}
			}
			open := tree.open[shown.path]
			rows = append(rows, Row{Path: shown.path, Name: label, Depth: depth, Folder: true, Open: open})
			if open {
				add(shown, depth+1)
			}
		}
		files := slices.Clone(current.files)
		slices.SortFunc(files, byName)
		for _, name := range files {
			rows = append(rows, Row{Path: join(current.path, name), Name: name, Depth: depth})
		}
	}
	add(tree.root, 0)
	return rows
}

// Toggle folds a folder, or unfolds it.
func (tree *Tree) Toggle(path string) {
	tree.open[path] = !tree.open[path]
}

// Reveal unfolds the folders holding a file, so its row shows. It reports
// whether the tree holds the file.
func (tree *Tree) Reveal(path string) bool {
	parts := strings.Split(path, "/")
	current := tree.root
	for _, part := range parts[:len(parts)-1] {
		next, ok := current.folders[part]
		if !ok {
			return false
		}
		current = next
		tree.open[current.path] = true
	}
	return slices.Contains(current.files, parts[len(parts)-1])
}

func sortedNames(folders map[string]*folder) []string {
	names := make([]string, 0, len(folders))
	for name := range folders {
		names = append(names, name)
	}
	slices.SortFunc(names, byName)
	return names
}

// byName orders names as a reader looks for them: case aside, then as
// written.
func byName(first string, second string) int {
	if compared := strings.Compare(strings.ToLower(first), strings.ToLower(second)); compared != 0 {
		return compared
	}
	return strings.Compare(first, second)
}

func join(folder string, name string) string {
	if folder == "" {
		return name
	}
	return folder + "/" + name
}
