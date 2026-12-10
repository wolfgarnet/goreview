package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/store"
)

// memoryRangeNotes keeps notes on selected lines in memory.
type memoryRangeNotes struct{ notes []review.RangeNote }

func (memory *memoryRangeNotes) RangeNotes() []review.RangeNote {
	return append([]review.RangeNote(nil), memory.notes...)
}

func (memory *memoryRangeNotes) SetRangeNote(note review.RangeNote) error {
	for index, kept := range memory.notes {
		if kept.ID == note.ID {
			memory.notes[index] = note
			return nil
		}
	}
	memory.notes = append(memory.notes, note)
	return nil
}

func (memory *memoryRangeNotes) DeleteRangeNote(id string) error {
	for index, kept := range memory.notes {
		if kept.ID == id {
			memory.notes = append(memory.notes[:index], memory.notes[index+1:]...)
			return nil
		}
	}
	return nil
}

func TestRangeNoteIsWrittenEditedAndDeleted(t *testing.T) {
	application := askApp(t, echoAgent)
	reviewed := application.view.Review()
	kept := &memoryRangeNotes{}
	reviewed.UseRangeNotes(kept)
	file := reviewed.Files[0]

	note, ok := review.RangeNoteOn(file.Diff, 0, 1, false)
	require.True(t, ok)
	application.openRangeNote(file, note)
	assert.True(t, application.editor.isOpen())
	assert.Equal(t, "Note on a.go:1-2", application.editor.label.Label)

	application.finishNote("  Why a var?  ", true)
	assert.False(t, application.editor.isOpen())
	require.Len(t, file.Placed, 1)
	assert.Equal(t, "Why a var?", file.Placed[0].Note)
	assert.Equal(t, 1, file.NoteCount(), "counted with change notes")

	assert.Equal(t, "On a.go:1-2:\nWhy a var?", rangeNotesBetween(file, 1, 1), "overlapping lines")
	assert.Empty(t, rangeNotesBetween(file, 5, 6))
	asked := application.changeTarget(file, 0, "")
	assert.Equal(t, "On a.go:1-2:\nWhy a var?", asked.context.Notes)

	application.editRangeNote(file, 0)
	assert.Equal(t, "Why a var?", application.editor.input.GetText())
	application.finishNote("Edited", true)
	require.Len(t, kept.notes, 1, "replaced, not added")
	assert.Equal(t, "Edited", kept.notes[0].Note)

	items := application.rangeNoteItems(file, 0)
	require.Len(t, items, 2)
	assert.Equal(t, "Delete note", items[1].Label)
	items[1].Action()
	assert.Empty(t, kept.notes)
	assert.Empty(t, file.Placed)
}

func TestRangeNotesOnNavigatedFiles(t *testing.T) {
	application := askApp(t, echoAgent)
	kept := &memoryRangeNotes{notes: []review.RangeNote{{ID: "r1", Path: "other.go", Side: review.SideNew, First: 2, Last: 2, Text: "func x() {}", Note: "Here"}}}
	application.view.Review().UseRangeNotes(kept)
	application.navigator = &navigator{sources: map[string]*review.File{}}
	application.navigator.rangeNotes = application.view.Review().AllRangeNotes
	source := review.Source("other.go", "package other\nfunc x() {}\n")
	application.navigator.sources["other.go"] = source

	application.placeSourceNotes()
	require.Len(t, source.Placed, 1)
	assert.False(t, source.Placed[0].Lost())

	application.saveRangeNote(source.Placed[0].RangeNote, "")
	assert.Empty(t, source.Placed, "placed again once deleted")
}

func TestNotesInOtherFilesAreListed(t *testing.T) {
	application := askApp(t, echoAgent)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.list = application.newFileList(&face)
	reviewed := application.view.Review()
	reviewed.UseRangeNotes(&memoryRangeNotes{})
	application.setEntries(reviewed)
	require.Len(t, application.entries, 1, "no notes elsewhere: just the file")

	note := review.RangeNote{ID: "r1", Path: "other.go", Side: review.SideNew, First: 4, Last: 5, Text: "x\ny"}
	application.saveRangeNote(note, "Look here")
	require.Len(t, application.entries, 2)
	listed, ok := application.entries[1].(*otherNotes)
	require.True(t, ok)
	assert.Equal(t, "1 note in another file", listed.label())
	assert.Equal(t, "Look here", listed.notes[0].Note)

	application.saveRangeNote(note, "Edited")
	assert.Equal(t, "Edited", application.entries[1].(*otherNotes).notes[0].Note, "listed again when edited")

	application.list.SetSelectedEntry(listed) // the list compares entries: this panicked once
	application.showOtherNotes(listed)
	assert.Contains(t, application.notices.Notice(), "other.go:4-5", "without navigation, said in the footer")

	application.saveRangeNote(note, "")
	assert.Len(t, application.entries, 1, "gone once deleted")
}

func TestOldNoteIsEditedAndDeleted(t *testing.T) {
	application := askApp(t, echoAgent)
	reviewed := application.view.Review()
	file := reviewed.Files[0]
	kept, err := store.Open(filepath.Join(t.TempDir(), "checks.json"))
	require.NoError(t, err)
	require.NoError(t, kept.SetNote("gone", "Was here"))
	require.NoError(t, kept.SetNoteRecord("gone", review.NoteRecord{Path: "a.go", Where: "a.go:9", Diff: "+x"}))
	reviewed.UseNotes(kept)
	require.Len(t, file.Old, 1)

	application.editOldNote(file, 0)
	assert.Equal(t, "Note on a.go:9 (no longer in this diff)", application.editor.label.Label)
	assert.Equal(t, "Was here", application.editor.input.GetText())
	application.finishNote("Edited", true)
	assert.Equal(t, "Edited", kept.Note("gone"))

	items := application.oldNoteItems(file, 0)
	require.Len(t, items, 2)
	items[1].Action()
	assert.Empty(t, kept.Note("gone"))
	assert.Empty(t, kept.NoteRecords())
	assert.Empty(t, file.Old)
}
