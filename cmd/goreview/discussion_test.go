package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
)

// movedFile is old "a b c" becoming "a x b c": b and c moved down one line.
func movedFile() *diff.File {
	return &diff.File{NewPath: "f.go", OldPath: "f.go", Lines: []diff.Line{
		{Kind: diff.Context, Old: 1, New: 1, Text: "a"},
		{Kind: diff.Added, New: 2, Text: "x"},
		{Kind: diff.Context, Old: 2, New: 3, Text: "b"},
		{Kind: diff.Removed, Old: 3, Text: "c"},
	}}
}

func TestPlaceLine(t *testing.T) {
	testCases := []struct {
		name   string
		side   string
		number int
		text   string
		want   int
	}{
		{name: "new side by number", side: "RIGHT", number: 2, want: 1},
		{name: "old side by number", side: "LEFT", number: 3, want: 3},
		{name: "number and text agree", side: "RIGHT", number: 3, text: "b", want: 2},
		{name: "moved: found by its text", side: "RIGHT", number: 2, text: "b", want: 2},
		{name: "text found nowhere", side: "RIGHT", number: 2, text: "gone", want: -1},
		{name: "past the end", side: "RIGHT", number: 9, want: -1},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, placeLine(movedFile(), testCase.side, testCase.number, testCase.text))
		})
	}
	assert.Equal(t, -1, placeThread(movedFile(), github.Thread{Line: 0, Outdated: true}), "outdated, its line gone")
}

func TestThreadAnnotation(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	thread := github.Thread{Path: "f.go", Line: 2, Side: "RIGHT", Comments: []github.Comment{
		{Author: "ana", Body: "Why here?\nIt was fine.", At: now.Add(-2 * time.Hour)},
		{Author: "bo", Body: "Because.", At: now.Add(-time.Hour)},
	}}

	open := threadAnnotation(thread, 1, now)
	assert.Equal(t, "ana: Why here? … (1 reply)", open.Summary)
	assert.True(t, open.Open, "under discussion: open")
	assert.Equal(t, codeview.ToneComment, open.Tone)
	assert.Equal(t, "ana, 2 h ago:", open.OpenSummary, "open, the author heads it")
	assert.Equal(t, "Why here?\nIt was fine.\n\nbo, 1 h ago:\nBecause.", open.Body, "the first comment once, under its author")

	thread.Resolved = true
	resolved := threadAnnotation(thread, 1, now)
	assert.False(t, resolved.Open)
	assert.Equal(t, codeview.ToneDone, resolved.Tone)
	assert.True(t, strings.HasSuffix(resolved.Summary, " · resolved"))
	assert.Equal(t, open.Key, resolved.Key, "the same thread keeps its key")

	thread.Resolved = false
	lost := threadAnnotation(thread, -1, now)
	assert.False(t, lost.Open, "at the top of the file: closed")
	assert.Contains(t, lost.Summary, "was line 2")
}

func TestCheckAnnotation(t *testing.T) {
	failure := checkAnnotation(github.Annotation{Check: "vet", Path: "f.go", Line: 2, Level: "failure", Message: "unused\nresult"}, 1)
	assert.Equal(t, "fail", failure.Label)
	assert.Equal(t, "vet: unused …", failure.Summary, "no title: the message's first line")
	assert.True(t, failure.Open)

	warning := checkAnnotation(github.Annotation{Check: "lint", Line: 7, Level: "warning", Title: "style", Message: "long line"}, -1)
	assert.Equal(t, "warn", warning.Label)
	assert.Equal(t, "lint: style · line 7", warning.Summary)
	assert.False(t, warning.Open)
}

func TestDiscussionInQuestions(t *testing.T) {
	application := askApp(t, echoAgent)
	pull := github.Pull{Number: 7, Title: "Add x", Body: "It adds x.", HeadRefOid: "abc"}
	application.pull = &pullRequest{
		opened:        github.Opened{Pull: pull, Head: "abc"},
		hasDiscussion: true,
		discussion: github.Discussion{
			Threads: []github.Thread{
				{Path: "a.go", Line: 2, Side: "RIGHT", Text: "var x = 1", Comments: []github.Comment{{Author: "ana", Body: "Why 1?"}}},
				{Path: "other.go", Line: 1, Side: "RIGHT", Comments: []github.Comment{{Author: "bo", Body: "Elsewhere"}}},
			},
		},
	}
	application.placeDiscussion()
	file := application.view.Review().Files[0]
	require.Len(t, application.pull.placed[file], 1, "only the file's own threads")
	assert.Equal(t, 1, application.pull.placed[file][0].line)

	context := application.changeTarget(file, 0, "").context
	assert.Equal(t, "#7 Add x\n\nIt adds x.", context.Pull)
	assert.Equal(t, "On the line \"var x = 1\":\nana: Why 1?", context.Threads)

	unit, ok := application.unitTarget(codeview.Target{File: file, Line: 0, Change: -1})
	if ok {
		assert.Empty(t, unit.context.Threads, "no thread on the package clause")
	}
}

func TestCapText(t *testing.T) {
	assert.Equal(t, "short", capText("short", 10))
	assert.Equal(t, "æ\n(cut)", capText("ææ", 3), "never inside a rune")
}

func TestPostedNotesAreHidden(t *testing.T) {
	reviewed := review.New([]*diff.File{sendFile()})
	reviewed.UseNotes(memoryNotes{})
	file := reviewed.Files[0]
	require.NoError(t, reviewed.SetNote(file, 0, "Why two?"))
	require.NoError(t, reviewed.SetNote(file, 1, "Not posted"))
	require.NoError(t, reviewed.SetNote(file, 2, "Posted, thread not read"))
	posted := github.Posted{
		file.Changes[0].ID: github.NoteHash("Why two?"),
		file.Changes[2].ID: github.NoteHash("Posted, thread not read"),
	}
	thread := github.Thread{Comments: []github.Comment{{Author: "me", Body: "Why two?\n"}, {Author: "ana", Body: "Because."}}}
	threads := []placedThread{{line: 2, thread: thread}} // line 2 is in change 0

	assert.Equal(t, map[int]bool{0: true}, postedNotes(file, threads, posted), "only the posted note its thread shows")

	require.NoError(t, reviewed.SetNote(file, 0, "Why two? Edited"))
	assert.Empty(t, postedNotes(file, threads, posted), "edited since: shown again")
}

func TestPlaceStart(t *testing.T) {
	file := movedFile()
	line := placeThread(file, github.Thread{Line: 3, Side: "RIGHT", Text: "b"})
	require.Equal(t, 2, line)
	testCases := []struct {
		name   string
		thread github.Thread
		want   int
	}{
		{"one line: its own", github.Thread{Line: 3, Side: "RIGHT"}, 2},
		{"several: the start", github.Thread{Line: 3, Side: "RIGHT", StartLine: 1, StartSide: "RIGHT", StartText: "a"}, 0},
		{"the start's side defaults to the line's", github.Thread{Line: 3, Side: "RIGHT", StartLine: 2}, 1},
		{"a start not found: the line", github.Thread{Line: 3, Side: "RIGHT", StartLine: 1, StartText: "no such line"}, 2},
		{"a start past the file: the line", github.Thread{Line: 3, Side: "RIGHT", StartLine: 9}, 2},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, placeStart(file, testCase.thread, line))
		})
	}
}

func TestThreadScopeReachesTheView(t *testing.T) {
	application := askApp(t, echoAgent)
	application.pull = &pullRequest{
		opened:        github.Opened{Pull: github.Pull{Number: 7, HeadRefOid: "abc"}, Head: "abc"},
		hasDiscussion: true,
		discussion: github.Discussion{Threads: []github.Thread{{
			Path: "a.go", Line: 2, Side: "RIGHT", StartLine: 1, StartSide: "RIGHT", StartText: "package a", Text: "var x = 1",
			Comments: []github.Comment{{Author: "ana", Body: "Both?"}},
		}}},
	}
	application.placeDiscussion()
	file := application.view.Review().Files[0]
	require.Len(t, application.pull.placed[file], 1)
	assert.Equal(t, 0, application.pull.placed[file][0].first)
	assert.Equal(t, 1, application.pull.placed[file][0].line)
}
