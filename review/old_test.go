package review

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
)

type memoryRecords struct {
	notes   map[string]string
	records map[string]NoteRecord
}

func (memory *memoryRecords) Note(id string) string { return memory.notes[id] }
func (memory *memoryRecords) SetNote(id string, note string) error {
	if note == "" {
		delete(memory.notes, id)
	} else {
		memory.notes[id] = note
	}
	return nil
}
func (memory *memoryRecords) NoteRecords() map[string]NoteRecord { return memory.records }
func (memory *memoryRecords) SetNoteRecord(id string, record NoteRecord) error {
	if record == (NoteRecord{}) {
		delete(memory.records, id)
	} else {
		memory.records[id] = record
	}
	return nil
}

func oldFile(added string) *diff.File {
	return &diff.File{NewPath: "a.go", OldPath: "a.go", Lines: []diff.Line{
		{Kind: diff.Context, Old: 1, New: 1, Text: "package a"},
		{Kind: diff.Removed, Old: 2, Text: "var x = 0"},
		{Kind: diff.Added, New: 2, Text: added},
	}}
}

func TestOldNotes(t *testing.T) {
	kept := &memoryRecords{notes: map[string]string{}, records: map[string]NoteRecord{}}
	first := New([]*diff.File{oldFile("var x = 1")})
	first.UseNotes(kept)
	require.NoError(t, first.SetNote(first.Files[0], 0, "Why 1?"))
	id := first.Files[0].Changes[0].ID
	assert.Equal(t, NoteRecord{Path: "a.go", Where: "a.go:2", Diff: "-var x = 0\n+var x = 1"}, kept.records[id])
	assert.Empty(t, first.Files[0].Old, "its change is in the diff")

	kept.notes["elsewhere"] = "On a file not reviewed"
	kept.records["elsewhere"] = NoteRecord{Path: "b.go", Where: "b.go:1", Diff: "+y"}

	reworked := New([]*diff.File{oldFile("var x = 2")})
	reworked.UseNotes(kept)
	file := reworked.Files[0]
	require.Len(t, file.Old, 1, "only the reviewed file's")
	assert.Equal(t, OldNote{ID: id, Note: "Why 1?", NoteRecord: kept.records[id]}, file.Old[0])
	assert.Equal(t, 1, file.NoteCount())

	require.NoError(t, reworked.SetOldNote(file.Old[0], "Still?"))
	assert.Equal(t, "Still?", file.Old[0].Note)
	require.NoError(t, reworked.SetOldNote(file.Old[0], ""))
	assert.Empty(t, file.Old)
	assert.NotContains(t, kept.records, id, "deleted with its record")

	require.NoError(t, first.SetNote(first.Files[0], 0, ""))
	assert.NotContains(t, kept.records, id)
}
