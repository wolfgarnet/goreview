package review

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wolfgarnet/goreview/diff"
)

// Location names a change's lines as path:first-last in the new file, or in
// the old file for a change that only removes lines.
func Location(file *diff.File, change Change) string {
	first, last, side := 0, 0, ""
	for _, line := range file.Lines[change.First : change.Last+1] {
		if line.Kind == diff.Added {
			if first == 0 {
				first = line.New
			}
			last = line.New
		}
	}
	if first == 0 {
		path := file.OldPath
		if path == "" {
			path = file.Path()
		}
		for _, line := range file.Lines[change.First : change.Last+1] {
			if first == 0 {
				first = line.Old
			}
			last = line.Old
		}
		side = " (removed; old line numbers)"
		return fmt.Sprintf("%s%s%s", path, lineRange(first, last), side)
	}
	return fmt.Sprintf("%s%s", file.Path(), lineRange(first, last))
}

func lineRange(first int, last int) string {
	if first == last {
		return fmt.Sprintf(":%d", first)
	}
	return fmt.Sprintf(":%d-%d", first, last)
}

// maxRecordLines caps the diff lines a note's record keeps.
const maxRecordLines = 30

// NoteRecord is where a change's note was written: the file, the change's
// location and its diff lines ("+x", "-y"), to show the note once the
// change is no longer in the diff.
type NoteRecord struct {
	Path  string `json:"path"`
	Where string `json:"where"`
	Diff  string `json:"diff"`
}

// NoteRecords keeps a record of each change note.
type NoteRecords interface {
	NoteRecords() map[string]NoteRecord
	// SetNoteRecord records a note's change; a zero record forgets it.
	SetNoteRecord(id string, record NoteRecord) error
}

// OldNote is a note whose change is not in the diff: reworked, or outside
// the range reviewed.
type OldNote struct {
	ID   string
	Note string
	NoteRecord
}

// recordOf records a change for its note.
func recordOf(file *diff.File, change Change) NoteRecord {
	var lines []string
	for index := change.First; index <= change.Last && len(lines) < maxRecordLines; index++ {
		prefix := "+"
		if file.Lines[index].Kind == diff.Removed {
			prefix = "-"
		}
		lines = append(lines, prefix+file.Lines[index].Text)
	}
	return NoteRecord{Path: file.Path(), Where: Location(file, change), Diff: strings.Join(lines, "\n")}
}

// placeOld puts each recorded note whose change the review lacks on the
// file of the review it was written on. Notes on files not reviewed stay
// unshown.
func (review *Review) placeOld() {
	for _, file := range review.Files {
		file.Old = nil
	}
	if review.records == nil || review.notes == nil {
		return
	}
	current := map[string]bool{}
	byPath := map[string]*File{}
	for _, file := range review.Files {
		byPath[file.Diff.Path()] = file
		for _, change := range file.Changes {
			current[change.ID] = true
		}
	}
	for id, record := range review.records.NoteRecords() {
		file := byPath[record.Path]
		note := review.notes.Note(id)
		if current[id] || file == nil || note == "" {
			continue
		}
		file.Old = append(file.Old, OldNote{ID: id, Note: note, NoteRecord: record})
	}
	for _, file := range review.Files {
		sort.Slice(file.Old, func(first int, second int) bool { return file.Old[first].Where < file.Old[second].Where })
	}
}

// SetOldNote edits an old note; "" removes it, and its record.
func (review *Review) SetOldNote(note OldNote, text string) error {
	if review.notes == nil {
		return nil
	}
	err := review.notes.SetNote(note.ID, text)
	if err == nil && text == "" && review.records != nil {
		err = review.records.SetNoteRecord(note.ID, NoteRecord{})
	}
	review.placeOld()
	return err
}
