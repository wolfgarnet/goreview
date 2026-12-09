// Package review holds what is being reviewed: the changed files, the changes
// within each, and which of those have been checked off.
package review

import (
	"crypto/sha256"
	"encoding/hex"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/syntax"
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

// Range is an inclusive range of line indices.
type Range struct {
	First int
	Last  int
}

// Checks remembers which changes have been reviewed, by Change.ID.
type Checks interface {
	Reviewed(id string) bool
	// MarkMany checks or unchecks changes, recorded together.
	MarkMany(ids []string, reviewed bool) error
}

// Notes remembers the reviewer's notes, by Change.ID.
type Notes interface {
	Note(id string) string
	SetNote(id string, note string) error
}

// File is one changed file under review.
type File struct {
	Diff    *diff.File
	Changes []Change
	Checked []bool
	// Fresh marks the changes that were not in the previous load; all false
	// on a first load. See Compare.
	Fresh []bool
	// Notes holds the reviewer's note on each change, "" for none.
	Notes []string

	// Spans colours each line of Diff.Lines; nil for files without colours.
	Spans [][]syntax.Span
	// Language is how Spans were made.
	Language syntax.Language

	// Keep lists the unchanged lines that stay visible around the changes,
	// as ranges of indices into Diff.Lines; everything else unchanged folds.
	// Nil means the fold settings' fixed lines either side of each change.
	Keep []Range

	// Generated says the file is made by a tool: its name ("go-swagger")
	// when the file says, else "generated"; "" for a file written by hand.
	Generated string

	// Old are the notes on changes of this file that the diff no longer
	// has (see OldNote).
	Old []OldNote

	// Placed are the notes on selected lines of this file (see RangeNote),
	// in the order they were kept.
	Placed []PlacedNote

	// Expanded holds the folds opened by the reviewer, keyed by the index of
	// the fold's first line. It lives here so a file keeps its folds when the
	// reviewer moves away and back.
	Expanded map[int]bool
}

// Review is the whole set of files.
type Review struct {
	Files      []*File
	checks     Checks
	notes      Notes
	records    NoteRecords
	rangeNotes RangeNotes
}

// New builds a review from parsed diff files.
func New(files []*diff.File) *Review {
	result := &Review{}
	for _, file := range files {
		reviewed := &File{Diff: file, Expanded: map[int]bool{}}
		reviewed.Changes = findChanges(file.Lines)
		seen := map[string]int{}
		for index := range reviewed.Changes {
			id := identify(file, reviewed.Changes[index])
			// Changes that read the same, context and all, are still two
			// changes: each after the first gets its place among them. The
			// first keeps the plain identity, so checks made before stay.
			if count := seen[id]; count > 0 {
				seen[id]++
				id = again(id, count)
			} else {
				seen[id] = 1
			}
			reviewed.Changes[index].ID = id
		}
		reviewed.Checked = make([]bool, len(reviewed.Changes))
		reviewed.Fresh = make([]bool, len(reviewed.Changes))
		reviewed.Notes = make([]string, len(reviewed.Changes))
		result.Files = append(result.Files, reviewed)
	}
	colourAll(result.Files)
	return result
}

// colourAll colours files as their names and content suggest, several at
// once: colouring is most of the time a large review takes to build, and
// files colour independently.
func colourAll(files []*File) {
	work := make(chan *File)
	var group sync.WaitGroup
	for range min(runtime.NumCPU(), len(files)) {
		group.Go(func() {
			for file := range work {
				file.Colour(guess(file.Diff), syntax.DefaultMaxBytes)
			}
		})
	}
	for _, file := range files {
		work <- file
	}
	close(work)
	group.Wait()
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
	return review.SetCheckedMany(file, []int{index}, checked)
}

// SetCheckedMany is SetChecked for several changes of a file, recorded in
// one go.
func (review *Review) SetCheckedMany(file *File, indexes []int, checked bool) error {
	var ids []string
	for _, index := range indexes {
		if file.Checked[index] == checked {
			continue
		}
		file.Checked[index] = checked
		ids = append(ids, file.Changes[index].ID)
	}
	if review.checks == nil || len(ids) == 0 {
		return nil
	}
	return review.checks.MarkMany(ids, checked)
}

// Compare relates a reload to the review it replaces. It marks every change
// whose identity the previous review did not have as Fresh, carries opened
// folds over for files that are unchanged, and counts the changes that are
// fresh and the ones that are gone.
func (review *Review) Compare(previous *Review) (int, int) {
	before := map[string]bool{}
	previousFiles := map[string]*File{}
	for _, file := range previous.Files {
		previousFiles[file.Diff.Path()] = file
		for _, change := range file.Changes {
			before[change.ID] = true
		}
	}
	after := map[string]bool{}
	fresh := 0
	for _, file := range review.Files {
		for index, change := range file.Changes {
			after[change.ID] = true
			if !before[change.ID] {
				file.Fresh[index] = true
				fresh++
			}
		}
		if old, ok := previousFiles[file.Diff.Path()]; ok && sameLines(old.Diff, file.Diff) {
			file.Expanded = old.Expanded
		}
	}
	gone := 0
	for id := range before {
		if !after[id] {
			gone++
		}
	}
	return fresh, gone
}

// sameLines reports whether two loads of a file show the same diff, so line
// indices in one mean the same lines in the other.
func sameLines(first *diff.File, second *diff.File) bool {
	if len(first.Lines) != len(second.Lines) {
		return false
	}
	for index := range first.Lines {
		if first.Lines[index] != second.Lines[index] {
			return false
		}
	}
	return true
}

// FreshOpen counts the fresh changes not yet checked.
func (file *File) FreshOpen() int {
	count := 0
	for index, fresh := range file.Fresh {
		if fresh && !file.Checked[index] {
			count++
		}
	}
	return count
}

// UseNotes takes every change's note from notes, and records later edits
// there.
func (review *Review) UseNotes(notes Notes) {
	review.notes = notes
	for _, file := range review.Files {
		for index, change := range file.Changes {
			file.Notes[index] = notes.Note(change.ID)
		}
	}
	if records, ok := notes.(NoteRecords); ok {
		review.records = records
		review.placeOld()
	}
}

// SetNote sets the note on a change and records it; "" removes it. Like
// SetChecked, the note is set even when recording fails.
func (review *Review) SetNote(file *File, index int, note string) error {
	if file.Notes[index] == note {
		return nil
	}
	file.Notes[index] = note
	if review.notes == nil {
		return nil
	}
	id := file.Changes[index].ID
	if err := review.notes.SetNote(id, note); err != nil {
		return err
	}
	if review.records == nil {
		return nil
	}
	record := NoteRecord{}
	if note != "" {
		record = recordOf(file.Diff, file.Changes[index])
	}
	return review.records.SetNoteRecord(id, record)
}

// NoteCount counts the notes: on changes, and on selected lines.
func (file *File) NoteCount() int {
	count := len(file.Placed) + len(file.Old)
	for _, note := range file.Notes {
		if note != "" {
			count++
		}
	}
	return count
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

// again is the identity of the change that reads as the one with id, after
// count others that do.
func again(id string, count int) string {
	sum := sha256.Sum256([]byte(id + "#" + strconv.Itoa(count)))
	return hex.EncodeToString(sum[:16])
}

// guess picks the language from the file's name and content: the new side's,
// or the old side's for a deleted file.
func guess(file *diff.File) syntax.Language {
	oldSide, newSide := file.Sides()
	source := newSide.Source
	if file.Status == diff.DeletedFile {
		source = oldSide.Source
	}
	return syntax.Guess(file.Path(), source)
}

// Colour colours the file as language, or leaves it plain when a side is
// over maxBytes. Colours that wouldn't change aren't made again.
func (reviewed *File) Colour(language syntax.Language, maxBytes int) {
	oldSide, newSide := reviewed.Diff.Sides()
	if max(len(oldSide.Source), len(newSide.Source)) > maxBytes {
		language = syntax.None
	}
	if language != reviewed.Language {
		reviewed.Highlight(language)
	}
}

// Highlight colours the file as language: the old and the new file
// separately, each as a whole source, then every diff line takes the spans of
// the side it comes from. Context lines are identical on both sides and take
// the new side's.
func (reviewed *File) Highlight(language syntax.Language) {
	reviewed.Language = language
	if language == syntax.None {
		reviewed.Spans = nil
		return
	}
	file := reviewed.Diff
	oldSide, newSide := file.Sides()
	oldSpans := syntax.Highlight(oldSide.Source, language)
	newSpans := syntax.Highlight(newSide.Source, language)

	spans := make([][]syntax.Span, len(file.Lines))
	for index := range file.Lines {
		if line := newSide.Index[index]; line >= 0 {
			spans[index] = newSpans[line]
		} else if line := oldSide.Index[index]; line >= 0 {
			spans[index] = oldSpans[line]
		}
	}
	reviewed.Spans = spans
}

// Source is a file outside the diff, shown read-only when navigation leads
// to it: every line unchanged, nothing folded, no changes to check. path is
// how it is named, relative to the repository or absolute.
func Source(path string, content string) *File {
	content = strings.TrimSuffix(content, "\n")
	texts := strings.Split(content, "\n")
	lines := make([]diff.Line, len(texts))
	for index, line := range texts {
		lines[index] = diff.Line{Kind: diff.Context, Old: index + 1, New: index + 1, Text: strings.TrimSuffix(line, "\r")}
	}
	file := &diff.File{OldPath: path, NewPath: path, Lines: lines}
	source := &File{Diff: file, Expanded: map[int]bool{}, Keep: []Range{{First: 0, Last: len(lines) - 1}}}
	source.Colour(syntax.Guess(path, content), syntax.DefaultMaxBytes)
	return source
}
