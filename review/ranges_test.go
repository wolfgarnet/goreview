package review

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
)

// rangeFile is old "a b c d" becoming "a x b c": d removed, x added.
func rangeFile() *diff.File {
	return &diff.File{NewPath: "f.go", OldPath: "f.go", Lines: []diff.Line{
		{Kind: diff.Context, Old: 1, New: 1, Text: "a"},
		{Kind: diff.Added, New: 2, Text: "x"},
		{Kind: diff.Context, Old: 2, New: 3, Text: "b"},
		{Kind: diff.Context, Old: 3, New: 4, Text: "c"},
		{Kind: diff.Removed, Old: 4, Text: "d"},
	}}
}

type memoryRanges struct{ notes []RangeNote }

func (memory *memoryRanges) RangeNotes() []RangeNote { return memory.notes }
func (memory *memoryRanges) SetRangeNote(note RangeNote) error {
	for index, kept := range memory.notes {
		if kept.ID == note.ID {
			memory.notes[index] = note
			return nil
		}
	}
	memory.notes = append(memory.notes, note)
	return nil
}
func (memory *memoryRanges) DeleteRangeNote(id string) error {
	for index, kept := range memory.notes {
		if kept.ID == id {
			memory.notes = append(memory.notes[:index], memory.notes[index+1:]...)
		}
	}
	return nil
}

func TestRangeNoteOn(t *testing.T) {
	file := rangeFile()
	note, ok := RangeNoteOn(file, 0, 2, false)
	require.True(t, ok)
	assert.Equal(t, RangeNote{ID: note.ID, Path: "f.go", Side: SideNew, First: 1, Last: 3, Text: "a\nx\nb"}, note)
	assert.Len(t, note.ID, 16)

	old, ok := RangeNoteOn(file, 2, 4, true)
	require.True(t, ok)
	assert.Equal(t, "b\nc\nd", old.Text, "the old side, the added line left out")
	assert.Equal(t, 2, old.First)

	_, ok = RangeNoteOn(file, 4, 4, false)
	assert.False(t, ok, "a removed line has no new side")

	assert.True(t, OnlyRemoved(file, 4, 4))
	assert.False(t, OnlyRemoved(file, 3, 4))
}

func TestPlaceRangeNotes(t *testing.T) {
	testCases := []struct {
		name  string
		note  RangeNote
		first int
		last  int
	}{
		{"where it was", RangeNote{Path: "f.go", Side: SideNew, First: 3, Last: 4, Text: "b\nc"}, 2, 3},
		{"moved: found by its text", RangeNote{Path: "f.go", Side: SideNew, First: 1, Last: 2, Text: "b\nc"}, 2, 3},
		{"the old side", RangeNote{Path: "f.go", Side: SideOld, First: 4, Last: 4, Text: "d"}, 4, 4},
		{"text gone: lost", RangeNote{Path: "f.go", Side: SideNew, First: 1, Last: 1, Text: "zzz"}, -1, -1},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := New([]*diff.File{rangeFile()}).Files[0]
			file.PlaceRangeNotes([]RangeNote{testCase.note, {Path: "other.go", Side: SideNew, Text: "a"}})
			require.Len(t, file.Placed, 1, "only this file's notes")
			assert.Equal(t, testCase.first, file.Placed[0].First)
			assert.Equal(t, testCase.last, file.Placed[0].Last)
			assert.Equal(t, testCase.first < 0, file.Placed[0].Lost())
		})
	}
}

func TestReviewRangeNotes(t *testing.T) {
	reviewed := New([]*diff.File{rangeFile()})
	store := &memoryRanges{}
	reviewed.UseRangeNotes(store)
	file := reviewed.Files[0]

	note, ok := RangeNoteOn(file.Diff, 2, 3, false)
	require.True(t, ok)
	note.Note = "Why both?"
	require.NoError(t, reviewed.SetRangeNote(note))
	require.Len(t, file.Placed, 1, "placed at once")
	assert.Equal(t, 1, file.NoteCount())
	assert.False(t, store.notes[0].Written.IsZero())

	note.Note = "Edited"
	require.NoError(t, reviewed.SetRangeNote(note))
	require.Len(t, store.notes, 1, "replaced, not added")

	note.Note = "  "
	require.NoError(t, reviewed.SetRangeNote(note))
	assert.Empty(t, store.notes, "empty deletes")
	assert.Empty(t, file.Placed)
}
