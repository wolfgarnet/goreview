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

	"github.com/wolfgarnet/goreview/coreframe/atomicfile"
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
		if exitError := (*exec.ExitError)(nil); errors.As(err, &exitError) {
			return "", fmt.Errorf("finding the git directory: %s: %w", strings.TrimSpace(string(exitError.Stderr)), err)
		}
		return "", fmt.Errorf("finding the git directory: %w", err)
	}
	return filepath.Join(strings.TrimSpace(string(output)), "goreview", "checks.json"), nil
}

// Open reads the checks at path. A missing file is an empty set. A file that
// cannot be read is an error, never an empty set: starting empty would wipe
// every check on the next Mark.
func Open(path string) (*Store, error) {
	stored, err := read(path)
	if err != nil {
		return nil, err
	}
	store := &Store{path: path, now: time.Now}
	store.use(stored)
	return store, nil
}

// read reads the file at path, a missing one as empty.
func read(path string) (document, error) {
	stored := document{Reviewed: map[string]time.Time{}, Notes: map[string]string{}, Records: map[string]review.NoteRecord{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return stored, nil
	}
	if err != nil {
		return document{}, fmt.Errorf("reading checks: %w", err)
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return document{}, fmt.Errorf("reading checks %s: %w", path, err)
	}
	if stored.Version > formatVersion {
		return document{}, fmt.Errorf("checks %s are format %d; this build reads up to %d", path, stored.Version, formatVersion)
	}
	// A file without a section reads it as null.
	if stored.Reviewed == nil {
		stored.Reviewed = map[string]time.Time{}
	}
	if stored.Notes == nil {
		stored.Notes = map[string]string{}
	}
	if stored.Records == nil {
		stored.Records = map[string]review.NoteRecord{}
	}
	return stored, nil
}

// use makes what was read the store's.
func (store *Store) use(stored document) {
	store.reviewed, store.notes, store.ranges, store.records = stored.Reviewed, stored.Notes, stored.Ranges, stored.Records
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
	return store.MarkMany([]string{id}, reviewed)
}

// MarkMany checks or unchecks changes and writes the file once: each write
// locks, reads and syncs the file, so a whole file or group checked one
// change at a time would wait on the disk for each.
func (store *Store) MarkMany(ids []string, reviewed bool) error {
	return store.update(func(stored *document) bool {
		changed := false
		for _, id := range ids {
			if _, ok := stored.Reviewed[id]; ok == reviewed {
				continue
			}
			if reviewed {
				stored.Reviewed[id] = store.now().UTC().Truncate(time.Second)
			} else {
				delete(stored.Reviewed, id)
			}
			changed = true
		}
		return changed
	})
}

// Note is the note on the change with id, or "".
func (store *Store) Note(id string) string { return store.notes[id] }

// SetNote sets the note on a change and writes the file; an empty note
// removes it.
func (store *Store) SetNote(id string, note string) error {
	return store.update(func(stored *document) bool {
		if note == stored.Notes[id] {
			return false
		}
		if note == "" {
			delete(stored.Notes, id)
		} else {
			stored.Notes[id] = note
		}
		return true
	})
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
	return store.update(func(stored *document) bool {
		if stored.Records[id] == record {
			return false
		}
		if record == (review.NoteRecord{}) {
			delete(stored.Records, id)
		} else {
			stored.Records[id] = record
		}
		return true
	})
}

// RangeNotes is every note on selected lines.
func (store *Store) RangeNotes() []review.RangeNote {
	return append([]review.RangeNote(nil), store.ranges...)
}

// SetRangeNote adds a note on selected lines, or replaces the one with its
// id, and writes the file.
func (store *Store) SetRangeNote(note review.RangeNote) error {
	return store.update(func(stored *document) bool {
		for index, kept := range stored.Ranges {
			if kept.ID == note.ID {
				if kept == note {
					return false
				}
				stored.Ranges[index] = note
				return true
			}
		}
		stored.Ranges = append(stored.Ranges, note)
		return true
	})
}

// DeleteRangeNote removes a note on selected lines and writes the file.
func (store *Store) DeleteRangeNote(id string) error {
	return store.update(func(stored *document) bool {
		for index, kept := range stored.Ranges {
			if kept.ID == id {
				stored.Ranges = append(stored.Ranges[:index], stored.Ranges[index+1:]...)
				return true
			}
		}
		return false
	})
}

// update changes the file. Another goreview, in this worktree or another
// of the clone, may have written it since this one read it: so, under a
// lock, update reads it again, makes the change there, and writes it back,
// rather than writing what this one holds over theirs. change reports
// whether it changed anything; the store then holds what the file does.
func (store *Store) update(change func(stored *document) bool) error {
	unlock, err := lock(store.path + ".lock")
	if err != nil {
		return fmt.Errorf("saving checks: %w", err)
	}
	defer unlock()
	stored, err := read(store.path)
	if err != nil {
		return fmt.Errorf("saving checks: %w", err)
	}
	if change(&stored) {
		stored.Version = formatVersion
		data, err := json.MarshalIndent(stored, "", "\t")
		if err != nil {
			return fmt.Errorf("saving checks: %w", err)
		}
		if err := atomicfile.Write(store.path, data, 0o644); err != nil {
			return fmt.Errorf("saving checks: %w", err)
		}
	}
	store.use(stored)
	return nil
}
