package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/review"
)

func TestAddRangeNotes(t *testing.T) {
	placed := func(side string, first int, last int, note string) review.PlacedNote {
		return review.PlacedNote{RangeNote: review.RangeNote{Side: side, First: first + 1, Last: last + 1, Note: note}, First: first, Last: last}
	}
	testCases := []struct {
		name    string
		pattern string
		notes   []review.PlacedNote
		split   bool
		states  map[string]RangeNoteState
		want    []string
	}{
		{
			name:    "under its last line",
			pattern: "...+",
			notes:   []review.PlacedNote{placed(review.SideNew, 0, 1, "why")},
			want:    []string{"0", "1", "note:why", "2", "3"},
		},
		{
			name:    "hidden once its thread shows it; posted is labelled",
			pattern: "..+",
			notes:   []review.PlacedNote{withID(placed(review.SideNew, 0, 0, "gone"), "a"), withID(placed(review.SideNew, 1, 1, "sent"), "b")},
			states:  map[string]RangeNoteState{"a": RangeNoteHidden, "b": RangeNotePosted},
			want:    []string{"0", "1", "posted:sent", "2"},
		},
		{
			name:    "lost: on top",
			pattern: ".+",
			notes:   []review.PlacedNote{{RangeNote: review.RangeNote{First: 40, Last: 52, Note: "why"}, First: -1, Last: -1}},
			want:    []string{"note:(on lines 40–52, no longer found) why", "0", "1"},
		},
		{
			name:    "split: under the pane of its side",
			pattern: "-+.",
			notes:   []review.PlacedNote{placed(review.SideOld, 0, 0, "old"), placed(review.SideNew, 1, 1, "new")},
			split:   true,
			want:    []string{"0/1", "note:old", "note:new", "2/2"},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := fileFrom(testCase.pattern)
			rows := BuildRows(file, FoldSettings{Context: 3, Minimum: 3})
			if testCase.split {
				rows = SplitRows(rows, file.Diff.Lines)
			}
			rows = AddRangeNotes(rows, testCase.notes, 60, 4, testCase.split, testCase.states)
			var got []string
			for _, row := range rows {
				switch {
				case row.Kind == RowRangeNote && row.Posted:
					got = append(got, "posted:"+row.Note)
				case row.Kind == RowRangeNote:
					got = append(got, "note:"+row.Note)
				case testCase.split:
					got = append(got, cell(row.Line)+"/"+cell(row.Right))
				default:
					got = append(got, cell(row.Line))
				}
			}
			assert.Equal(t, testCase.want, got)
		})
	}
}

func withID(placed review.PlacedNote, id string) review.PlacedNote {
	placed.ID = id
	return placed
}

func TestSelectedLines(t *testing.T) {
	view := newTestView(t, ".-+..")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	row := func(line int) int { return view.rowOfLine(line) }

	view.selection = Selection{Anchor: Position{Row: row(0), Column: 2}, Head: Position{Row: row(2), Column: 1}}
	first, last, old, ok := view.SelectedLines()
	require.True(t, ok)
	assert.Equal(t, []int{0, 2}, []int{first, last})
	assert.False(t, old, "unified: the new side")

	view.selection = Selection{Anchor: Position{Row: row(1), Column: 0}, Head: Position{Row: row(2), Column: 0}}
	first, last, old, ok = view.SelectedLines()
	require.True(t, ok)
	assert.Equal(t, []int{1, 1}, []int{first, last}, "ending at a line's start leaves it out")
	assert.True(t, old, "only removed lines: the old side")

	view.selection = Selection{}
	_, _, _, ok = view.SelectedLines()
	assert.False(t, ok)
}

func TestClickEditsARangeNote(t *testing.T) {
	view := newTestView(t, "..+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	view.scroll, view.scrollTarget = 0, 0
	file := view.file
	file.Placed = []review.PlacedNote{{RangeNote: review.RangeNote{Side: review.SideNew, Note: "why"}, First: 0, Last: 0}}
	view.rebuildRows()
	require.Equal(t, RowRangeNote, view.rows[1].Kind)

	edited := -1
	view.OnEditRangeNote = func(_ *review.File, index int) { edited = index }
	geometry := view.layout()
	y := geometry.body.Min.Y + int((1-view.scroll+0.5)*view.lineHeight)
	view.click(image.Pt(int(geometry.codeX)+5, y), geometry)
	assert.Equal(t, 0, edited)

	target, ok := view.targetAt(image.Pt(int(geometry.codeX)+5, y))
	require.True(t, ok)
	assert.True(t, target.HasRangeNote)
	assert.Equal(t, 0, target.RangeNote)
	assert.True(t, view.covered(0, ""), "the bar's line")
	assert.False(t, view.covered(1, ""))
}

func TestOldNotesShowOnTop(t *testing.T) {
	view := newTestView(t, "..+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	view.scroll, view.scrollTarget = 0, 0
	view.file.Old = []review.OldNote{{ID: "a", Note: "why", NoteRecord: review.NoteRecord{Where: "a.go:7"}}}
	view.rebuildRows()
	require.Equal(t, RowOldNote, view.rows[0].Kind)
	assert.Equal(t, "(on a.go:7, no longer in this diff) why", view.rows[0].Note)

	edited := -1
	view.OnEditOldNote = func(_ *review.File, index int) { edited = index }
	geometry := view.layout()
	point := image.Pt(int(geometry.codeX)+5, geometry.body.Min.Y+int(0.5*view.lineHeight))
	view.click(point, geometry)
	assert.Equal(t, 0, edited)
	target, ok := view.targetAt(point)
	require.True(t, ok)
	assert.True(t, target.HasOldNote)
}
