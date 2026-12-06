// Package review holds what is being reviewed: the changed files, the changes
// within each, and which of those have been checked off.
package review

import (
	"strings"

	"github.com/wolfgarnet/codereview/diff"
	"github.com/wolfgarnet/codereview/syntax"
)

// Change is a maximal run of added and removed lines: the unit that is
// reviewed and checked off. First and Last index the file's Lines, inclusive.
type Change struct {
	First   int
	Last    int
	Added   int
	Removed int
}

// File is one changed file under review.
type File struct {
	Diff    *diff.File
	Changes []Change
	Checked []bool

	// Spans colours each line of Diff.Lines; nil for files without colours.
	Spans [][]syntax.Span

	// Expanded holds the folds opened by the reviewer, keyed by the index of
	// the fold's first line. It lives here so a file keeps its folds when the
	// reviewer moves away and back.
	Expanded map[int]bool
}

// Review is the whole set of files.
type Review struct {
	Files []*File
}

// New builds a review from parsed diff files.
func New(files []*diff.File) *Review {
	result := &Review{}
	for _, file := range files {
		reviewed := &File{Diff: file, Expanded: map[int]bool{}}
		reviewed.Changes = findChanges(file.Lines)
		reviewed.Checked = make([]bool, len(reviewed.Changes))
		if syntax.Supported(file.Path()) {
			reviewed.Spans = highlight(file.Lines)
		}
		result.Files = append(result.Files, reviewed)
	}
	return result
}

// Reviewed counts checked changes.
func (file *File) Reviewed() int {
	count := 0
	for _, checked := range file.Checked {
		if checked {
			count++
		}
	}
	return count
}

// Done reports whether every change in the file is checked.
func (file *File) Done() bool {
	return file.Reviewed() == len(file.Changes)
}

// ChangeAt returns the index of the change containing line, or -1.
func (file *File) ChangeAt(line int) int {
	for index, change := range file.Changes {
		if line >= change.First && line <= change.Last {
			return index
		}
	}
	return -1
}

// Progress counts checked and total changes across the review.
func (review *Review) Progress() (int, int) {
	reviewed, total := 0, 0
	for _, file := range review.Files {
		reviewed += file.Reviewed()
		total += len(file.Changes)
	}
	return reviewed, total
}

func findChanges(lines []diff.Line) []Change {
	var changes []Change
	for index := 0; index < len(lines); index++ {
		if lines[index].Kind == diff.Context {
			continue
		}
		change := Change{First: index}
		for index < len(lines) && lines[index].Kind != diff.Context {
			if lines[index].Kind == diff.Added {
				change.Added++
			} else {
				change.Removed++
			}
			index++
		}
		change.Last = index - 1
		changes = append(changes, change)
	}
	return changes
}

// highlight colours the old and the new file separately, each as a whole
// source, then hands every diff line the spans of the side it comes from.
// Context lines are identical on both sides and take the new side's.
func highlight(lines []diff.Line) [][]syntax.Span {
	var oldSource, newSource strings.Builder
	oldIndex := make([]int, len(lines))
	newIndex := make([]int, len(lines))
	oldCount, newCount := 0, 0
	for index, line := range lines {
		oldIndex[index], newIndex[index] = -1, -1
		if line.Kind != diff.Added {
			oldSource.WriteString(line.Text)
			oldSource.WriteByte('\n')
			oldIndex[index] = oldCount
			oldCount++
		}
		if line.Kind != diff.Removed {
			newSource.WriteString(line.Text)
			newSource.WriteByte('\n')
			newIndex[index] = newCount
			newCount++
		}
	}
	oldSpans := syntax.Highlight(oldSource.String())
	newSpans := syntax.Highlight(newSource.String())

	spans := make([][]syntax.Span, len(lines))
	for index := range lines {
		if newIndex[index] >= 0 {
			spans[index] = newSpans[newIndex[index]]
		} else if oldIndex[index] >= 0 {
			spans[index] = oldSpans[oldIndex[index]]
		}
	}
	return spans
}
