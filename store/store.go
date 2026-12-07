// Package store keeps a repository's review checks on disk, inside the
// repository's git directory, so they are never committed and go away with
// the clone.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wolfgarnet/goreview/review"
)

// formatVersion is written into the file; a file of a newer version is
// refused rather than rewritten in the old shape. Version 2 added notes,
// version 3 notes on selected lines, version 4 records of where change notes
// were written; older files read as having none.
const formatVersion = 4

// Store is the reviewed change ids and the notes of one repository. Every
// change writes the file straight away, so there is nothing to save on exit.
type Store struct {
	path     string
	reviewed map[string]time.Time
	notes    map[string]string
	ranges   []review.RangeNote
	records  map[string]review.NoteRecord
	now      func() time.Time
}

type document struct {
	Version int `json:"version"`
	// Reviewed maps a change id to when it was checked. The time is unused
	// today; it is kept so old checks could be expired later without a
	// format change.
	Reviewed map[string]time.Time `json:"reviewed"`
	// Notes maps a change id to the reviewer's note on it.
	Notes map[string]string `json:"notes,omitempty"`
	// Ranges are the notes on selected lines.
	Ranges []review.RangeNote `json:"ranges,omitempty"`
	// Records say where each change note was written.
	Records map[string]review.NoteRecord `json:"records,omitempty"`
}

// Locate is where checks for the repository at directory are kept:
// goreview/checks.json in git's common directory, so every worktree of a
// clone shares one set.
func Locate(directory string) (string, error) {
	output, err := exec.Command("git", "-C", directory, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("finding the git directory: %s", strings.TrimSpace(string(exitError.Stderr)))
		}
		return "", fmt.Errorf("finding the git directory: %w", err)
	}
	return filepath.Join(strings.TrimSpace(string(output)), "goreview", "checks.json"), nil
}

// Open reads the checks at path. A missing file is an empty set. A file that
// cannot be read is an error, never an empty set: starting empty would wipe
// every check on the next Mark.
func Open(path string) (*Store, error) {
	store := &Store{path: path, reviewed: map[string]time.Time{}, notes: map[string]string{}, records: map[string]review.NoteRecord{}, now: time.Now}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading checks: %w", err)
	}
	var stored document
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("reading checks %s: %w", path, err)
	}
	if stored.Version > formatVersion {
		return nil, fmt.Errorf("checks %s are format %d; this build reads up to %d", path, stored.Version, formatVersion)
	}
	if stored.Reviewed != nil {
		store.reviewed = stored.Reviewed
	}
	if stored.Notes != nil {
		store.notes = stored.Notes
	}
	store.ranges = stored.Ranges
	if stored.Records != nil {
		store.records = stored.Records
	}
	return store, nil
}

// Path is the file the store writes.
func (store *Store) Path() string { return store.path }

// Reviewed reports whether the change with id has been checked.
func (store *Store) Reviewed(id string) bool {
	_, ok := store.reviewed[id]
	return ok
}

// Mark checks or unchecks a change and writes the file.
func (store *Store) Mark(id string, reviewed bool) error {
	if reviewed == store.Reviewed(id) {
		return nil
	}
	if reviewed {
		store.reviewed[id] = store.now().UTC().Truncate(time.Second)
	} else {
		delete(store.reviewed, id)
	}
	return store.write()
}

// Note is the note on the change with id, or "".
func (store *Store) Note(id string) string { return store.notes[id] }

// SetNote sets the note on a change and writes the file; an empty note
// removes it.
func (store *Store) SetNote(id string, note string) error {
	if note == store.notes[id] {
		return nil
	}
	if note == "" {
		delete(store.notes, id)
	} else {
		store.notes[id] = note
	}
	return store.write()
}

// NoteRecords are where change notes were written, by change id.
func (store *Store) NoteRecords() map[string]review.NoteRecord {
	records := make(map[string]review.NoteRecord, len(store.records))
	for id, record := range store.records {
		records[id] = record
	}
	return records
}

// SetNoteRecord records where a change note was written, a zero record
// forgetting it, and writes the file.
func (store *Store) SetNoteRecord(id string, record review.NoteRecord) error {
	if store.records[id] == record {
		return nil
	}
	if record == (review.NoteRecord{}) {
		delete(store.records, id)
	} else {
		store.records[id] = record
	}
	return store.write()
}

// RangeNotes is every note on selected lines.
func (store *Store) RangeNotes() []review.RangeNote {
	return append([]review.RangeNote(nil), store.ranges...)
}

// SetRangeNote adds a note on selected lines, or replaces the one with its
// id, and writes the file.
func (store *Store) SetRangeNote(note review.RangeNote) error {
	for index, kept := range store.ranges {
		if kept.ID == note.ID {
			store.ranges[index] = note
			return store.write()
		}
	}
	store.ranges = append(store.ranges, note)
	return store.write()
}

// DeleteRangeNote removes a note on selected lines and writes the file.
func (store *Store) DeleteRangeNote(id string) error {
	for index, kept := range store.ranges {
		if kept.ID == id {
			store.ranges = append(store.ranges[:index], store.ranges[index+1:]...)
			return store.write()
		}
	}
	return nil
}

// write replaces the file through a temporary one, so a crash mid-write
// leaves the old checks rather than half a file.
func (store *Store) write() error {
	data, err := json.MarshalIndent(document{Version: formatVersion, Reviewed: store.reviewed, Notes: store.notes, Ranges: store.ranges, Records: store.records}, "", "\t")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(store.path), 0o755); err != nil {
		return fmt.Errorf("saving checks: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(store.path), "checks-*.json")
	if err != nil {
		return fmt.Errorf("saving checks: %w", err)
	}
	defer os.Remove(temporary.Name()) // a no-op once renamed
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return fmt.Errorf("saving checks: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("saving checks: %w", err)
	}
	if err := os.Rename(temporary.Name(), store.path); err != nil {
		return fmt.Errorf("saving checks: %w", err)
	}
	return nil
}
