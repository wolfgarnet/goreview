package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
)

// longFile is 30 lines, "line 1" to "line 30", with line 10 added and line
// 20 added: GitHub's hunks are new lines 7–13 and 17–23.
func longFile() *diff.File {
	file := &diff.File{NewPath: "a.go", OldPath: "a.go"}
	old := 1
	for number := 1; number <= 30; number++ {
		line := diff.Line{Kind: diff.Context, Old: old, New: number, Text: fmt.Sprintf("line %d", number)}
		if number == 10 || number == 20 {
			line = diff.Line{Kind: diff.Added, New: number, Text: line.Text}
		} else {
			old++
		}
		file.Lines = append(file.Lines, line)
	}
	return file
}

func TestInOneHunk(t *testing.T) {
	file := longFile()
	testCases := []struct {
		name  string
		first int
		last  int
		want  bool
	}{
		{"the change", 9, 9, true},
		{"its context", 6, 12, true},
		{"one past its context", 5, 9, false},
		{"across two hunks", 9, 19, false},
		{"between them", 14, 15, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, inOneHunk(file, testCase.first, testCase.last))
		})
	}

	near := longFile()
	near.Lines[15] = diff.Line{Kind: diff.Added, New: 16, Text: "line 16"}
	assert.True(t, inOneHunk(near, 9, 15), "changes 6 apart share a hunk")
}

func TestPlanRangeNotes(t *testing.T) {
	full := review.New([]*diff.File{longFile()})
	target := rangeTarget{
		full:   full,
		pull:   github.Pull{Number: 7, URL: "https://github.com/owner/repo/pull/7"},
		head:   "h3ad",
		base:   "ba5e",
		number: 7,
		read: func(commit string, path string) (string, error) {
			if commit == "h3ad" && path == "lib/b.go" {
				return "package b\n\nfunc B() {}\n", nil
			}
			return "", errors.New("no such file")
		},
	}
	notes := []review.RangeNote{
		{ID: "in", Path: "a.go", Side: review.SideNew, First: 11, Last: 12, Text: "line 11\nline 12", Note: "In the hunk"},
		{ID: "out", Path: "a.go", Side: review.SideNew, First: 15, Last: 15, Text: "line 15", Note: "Between hunks"},
		{ID: "else", Path: "lib/b.go", Side: review.SideNew, First: 3, Last: 3, Text: "func B() {}", Note: "Untouched file", Pull: 7},
		{ID: "other", Path: "lib/b.go", Side: review.SideNew, First: 3, Last: 3, Text: "func B() {}", Note: "For another pull request", Pull: 8},
		{ID: "lost", Path: "a.go", Side: review.SideNew, First: 1, Last: 1, Text: "gone", Note: "Lost"},
		{ID: "sent", Path: "a.go", Side: review.SideNew, First: 10, Last: 10, Text: "line 10", Note: "Sent"},
	}
	posted := github.Posted{rangeKey(notes[5]): github.NoteHash("Sent")}

	var plan reviewPlan
	plan.planRangeNotes(target, notes, posted)

	require.Len(t, plan.comments, 1)
	assert.Equal(t, github.ReviewComment{Path: "a.go", Side: "RIGHT", Line: 12, StartLine: 11, StartSide: "RIGHT", Body: "In the hunk"}, plan.comments[0].comment)
	require.Len(t, plan.entries, 2)
	assert.Equal(t, "a.go:15", plan.entries[0].where)
	assert.Equal(t, "**`a.go` line 15**\nhttps://github.com/owner/repo/blob/h3ad/a.go#L15\n\nBetween hunks", plan.entries[0].text)
	assert.Equal(t, "lib/b.go:3", plan.entries[1].where, "a file the pull request doesn't touch")
	assert.Equal(t, []string{"a.go:1"}, plan.unplaced)
	assert.Equal(t, 1, plan.posted)

	sent := plan.review("h3ad", github.KindComment, "Overall fine.")
	assert.Equal(t, "Overall fine.\n\n"+plan.entries[0].text+"\n\n"+plan.entries[1].text, sent.Body)
	assert.Empty(t, plan.refusal(github.KindComment, ""), "notes in the message are something to send")
	assert.Equal(t, map[string]string{"range:in": "In the hunk", "range:out": "Between hunks", "range:else": "Untouched file"}, plan.sentNotes())
}

func TestPostedRangeNotes(t *testing.T) {
	reviewed := review.New([]*diff.File{longFile()})
	notes := []review.RangeNote{
		{ID: "thread", Path: "a.go", Side: review.SideNew, First: 11, Last: 12, Text: "line 11\nline 12", Note: "In a thread"},
		{ID: "message", Path: "a.go", Side: review.SideNew, First: 15, Last: 15, Text: "line 15", Note: "In the message"},
		{ID: "edited", Path: "a.go", Side: review.SideNew, First: 16, Last: 16, Text: "line 16", Note: "Edited since"},
	}
	reviewed.UseRangeNotes(&memoryRangeNotes{notes: notes})
	file := reviewed.Files[0]
	posted := github.Posted{"range:thread": github.NoteHash("In a thread"), "range:message": github.NoteHash("In the message"), "range:edited": github.NoteHash("Before")}
	threads := map[*review.File][]placedThread{file: {{line: 11, thread: github.Thread{Comments: []github.Comment{{Body: "In a thread\n"}}}}}}

	assert.Equal(t, map[string]codeview.RangeNoteState{"thread": codeview.RangeNoteHidden, "message": codeview.RangeNotePosted},
		postedRangeNotes(reviewed, threads, posted))
}

func TestSendRangeNotes(t *testing.T) {
	application, calls := sendApp(t)
	reviewed := application.view.Review()
	reviewed.UseRangeNotes(&memoryRangeNotes{})
	file := reviewed.Files[0]

	note, ok := review.RangeNoteOn(file.Diff, 0, 0, false)
	require.True(t, ok)
	note.Note = "Name the package?"
	require.NoError(t, reviewed.SetRangeNote(note))
	require.NoError(t, reviewed.SetRangeNote(review.RangeNote{ID: "b", Path: "b.go", Side: review.SideNew, First: 1, Last: 1, Text: "x", Note: "Missing", Pull: 7}))

	application.openSend()
	require.Len(t, application.sender.plan.comments, 1)
	assert.Equal(t, "a.go:1", application.sender.plan.comments[0].where)
	assert.Equal(t, []string{"b.go:1"}, application.sender.plan.unplaced, "not at the head")
	assert.Contains(t, application.sender.area.GetText(), "Not posted")

	application.sendReview("")
	waitForWork(t, application)
	_, input := reviewCall(t, calls)
	var sent github.Review
	require.NoError(t, json.Unmarshal(input, &sent))
	require.Len(t, sent.Comments, 1)
	assert.Equal(t, github.ReviewComment{Path: "a.go", Side: "RIGHT", Line: 1, Body: "Name the package?"}, sent.Comments[0])

	application.openSend()
	assert.Empty(t, application.sender.plan.comments, "posted once")
}
