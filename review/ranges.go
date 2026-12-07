package review

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/wolfgarnet/goreview/diff"
)

// Sides a range note can be on.
const (
	SideOld = "old"
	SideNew = "new"
)

// maxMove is how far a range note's lines may have moved, in lines, and
// still be found by their text.
const maxMove = 40

// RangeNote is a note on lines of one side of a file, not on a change: what
// the reviewer selected. It keeps where the lines were and what they read,
// to find them again after a reload or a push.
type RangeNote struct {
	ID string `json:"id"`
	// Path is the file's path on Side: the old path for the old side.
	Path string `json:"path"`
	Side string `json:"side"`
	// First and Last are the lines' numbers on Side when written.
	First int `json:"first"`
	Last  int `json:"last"`
	// Text is the lines as they read when written, joined by newlines.
	Text    string    `json:"text"`
	Note    string    `json:"note"`
	Written time.Time `json:"written"`
	// Pull is the pull request under review when it was written, or 0. A
	// note on a file the pull request doesn't touch is sent only with it.
	Pull int `json:"pull,omitempty"`
}

// RangeNotes keeps range notes.
type RangeNotes interface {
	RangeNotes() []RangeNote
	// SetRangeNote adds a note, or replaces the one with its id.
	SetRangeNote(note RangeNote) error
	DeleteRangeNote(id string) error
}

// PlacedNote is a range note on a file of the review: First and Last index
// Diff.Lines, both -1 when its lines aren't found.
type PlacedNote struct {
	RangeNote
	First int
	Last  int
}

// Lost says the note's lines aren't found in the file.
func (placed PlacedNote) Lost() bool { return placed.First < 0 }

// NewRangeNoteID makes an id for a new range note. Random, so two notes on
// the same lines are two notes.
func NewRangeNoteID() string {
	bytes := make([]byte, 8)
	_, _ = rand.Read(bytes) // never fails on the platforms goreview runs on
	return hex.EncodeToString(bytes)
}

// RangeNoteOn makes a note, its note text still empty, on the lines of one
// side of a file between diff line indexes first and last: the new side,
// where removed lines are left out, or with old the old side, where added
// lines are. ok is false when no line of the range is on that side.
func RangeNoteOn(file *diff.File, first int, last int, old bool) (RangeNote, bool) {
	oldSide, newSide := file.Sides()
	side, name, path := newSide, SideNew, file.NewPath
	if old {
		side, name, path = oldSide, SideOld, file.OldPath
	}
	start, end := -1, -1
	for index := first; index <= last && index < len(file.Lines); index++ {
		if index < 0 || side.Index[index] < 0 {
			continue
		}
		if start < 0 {
			start = side.Index[index]
		}
		end = side.Index[index]
	}
	if start < 0 {
		return RangeNote{}, false
	}
	var lines []string
	for number := start; number <= end; number++ {
		lines = append(lines, file.Lines[side.Lines[number]].Text)
	}
	return RangeNote{
		ID:    NewRangeNoteID(),
		Path:  path,
		Side:  name,
		First: start + 1,
		Last:  end + 1,
		Text:  strings.Join(lines, "\n"),
	}, true
}

// OnlyRemoved says every line between diff line indexes first and last is
// a removed one: a note on them is on the old side.
func OnlyRemoved(file *diff.File, first int, last int) bool {
	for index := max(0, first); index <= last && index < len(file.Lines); index++ {
		if file.Lines[index].Kind != diff.Removed {
			return false
		}
	}
	return first <= last
}

// PlaceRangeNotes finds the lines of the notes on this file, those whose
// path is the file's on their side.
func (file *File) PlaceRangeNotes(notes []RangeNote) {
	file.Placed = nil
	for _, note := range notes {
		if note.Side == SideNew && (note.Path != file.Diff.NewPath || file.Diff.Status == diff.DeletedFile) ||
			note.Side == SideOld && (note.Path != file.Diff.OldPath || file.Diff.Status == diff.AddedFile) {
			continue
		}
		first, last := file.Locate(note)
		file.Placed = append(file.Placed, PlacedNote{RangeNote: note, First: first, Last: last})
	}
}

// Locate finds a note's lines on its side: where they were if they read
// the same, else the nearest place they appear in a row, up to maxMove
// lines away. It gives diff line indexes, or -1 and -1. The note's path
// isn't checked.
func (file *File) Locate(note RangeNote) (int, int) {
	lines := file.Diff
	oldSide, newSide := lines.Sides()
	side := newSide
	if note.Side == SideOld {
		side = oldSide
	}
	want := strings.Split(note.Text, "\n")
	reads := func(start int) bool {
		if start < 0 || start+len(want) > len(side.Lines) {
			return false
		}
		for offset, text := range want {
			if lines.Lines[side.Lines[start+offset]].Text != text {
				return false
			}
		}
		return true
	}
	at := note.First - 1
	for distance := 0; distance <= maxMove; distance++ {
		for _, start := range []int{at - distance, at + distance} {
			if reads(start) {
				return side.Lines[start], side.Lines[start+len(want)-1]
			}
		}
	}
	return -1, -1
}

// UseRangeNotes places the notes kept in notes on every file, and records
// later changes there.
func (review *Review) UseRangeNotes(notes RangeNotes) {
	review.rangeNotes = notes
	review.placeAll()
}

func (review *Review) placeAll() {
	if review.rangeNotes == nil {
		return
	}
	all := review.rangeNotes.RangeNotes()
	for _, file := range review.Files {
		file.PlaceRangeNotes(all)
	}
}

// AllRangeNotes is every range note kept, in any file.
func (review *Review) AllRangeNotes() []RangeNote {
	if review.rangeNotes == nil {
		return nil
	}
	return review.rangeNotes.RangeNotes()
}

// SetRangeNote adds or replaces a range note, "" as its note deletes it,
// and places the notes again.
func (review *Review) SetRangeNote(note RangeNote) error {
	if review.rangeNotes == nil {
		return nil
	}
	var err error
	if strings.TrimSpace(note.Note) == "" {
		err = review.rangeNotes.DeleteRangeNote(note.ID)
	} else {
		if note.Written.IsZero() {
			note.Written = time.Now()
		}
		err = review.rangeNotes.SetRangeNote(note)
	}
	review.placeAll()
	return err
}
