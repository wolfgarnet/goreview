// Package review holds what is being reviewed: the changed files, the changes
// within each, and which of those have been checked off.
package review

import (
	"crypto/sha256"
	"encoding/hex"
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
	// ID is the change's content identity; see identify.
	ID string
}

// Checks remembers which changes have been reviewed, by Change.ID.
type Checks interface {
	Reviewed(id string) bool
	Mark(id string, reviewed bool) error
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
	Files  []*File
	checks Checks
}

// New builds a review from parsed diff files.
func New(files []*diff.File) *Review {
	result := &Review{}
	for _, file := range files {
		reviewed := &File{Diff: file, Expanded: map[int]bool{}}
		reviewed.Changes = findChanges(file.Lines)
		for index := range reviewed.Changes {
			reviewed.Changes[index].ID = identify(file, reviewed.Changes[index])
		}
		reviewed.Checked = make([]bool, len(reviewed.Changes))
		if syntax.Supported(file.Path()) {
			reviewed.Spans = highlight(file.Lines)
		}
		result.Files = append(result.Files, reviewed)
	}
	return result
}

// UseChecks takes the checks of every change from checks, and records later
// checking and unchecking there.
func (review *Review) UseChecks(checks Checks) {
	review.checks = checks
	for _, file := range review.Files {
		for index, change := range file.Changes {
			file.Checked[index] = checks.Reviewed(change.ID)
		}
	}
}

// SetChecked checks or unchecks a change and records it. The check is set
// even when recording fails, so the reviewer's view stays true to what they
// did; the error says it will not be remembered.
func (review *Review) SetChecked(file *File, index int, checked bool) error {
	if file.Checked[index] == checked {
		return nil
	}
	file.Checked[index] = checked
	if review.checks == nil {
		return nil
	}
	return review.checks.Mark(file.Changes[index].ID, checked)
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

// identityContext is how many unchanged lines either side of a change are
// part of its identity.
const identityContext = 3

// identify hashes what makes a change the same change across revisions: the
// file's path, the change's own lines, and up to identityContext unchanged
// lines either side. Line numbers are left out, so an edit keeps its identity
// when code above it grows or shrinks. The context stops at a neighbouring
// change, so editing a neighbour does not reopen this one.
//
// The path is included so the same edit in two files is two reviews; the
// price is that renaming a file reopens its changes.
func identify(file *diff.File, change Change) string {
	hash := sha256.New()
	write := func(prefix string, text string) {
		hash.Write([]byte(prefix))
		hash.Write([]byte(text))
		hash.Write([]byte{0})
	}
	write("path:", file.Path())

	lines := file.Lines
	first := change.First
	for first > 0 && change.First-first < identityContext && lines[first-1].Kind == diff.Context {
		first--
	}
	last := change.Last
	for last < len(lines)-1 && last-change.Last < identityContext && lines[last+1].Kind == diff.Context {
		last++
	}
	for index := first; index <= last; index++ {
		switch lines[index].Kind {
		case diff.Added:
			write("+", lines[index].Text)
		case diff.Removed:
			write("-", lines[index].Text)
		default:
			write(" ", lines[index].Text)
		}
	}
	return hex.EncodeToString(hash.Sum(nil)[:16])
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
