package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
)

// sendFile has three changes: lines 2–3 added, old line 5 removed, and old
// line 7 replaced by new line 8.
func sendFile() *diff.File {
	return &diff.File{NewPath: "a.go", OldPath: "a.go", Lines: []diff.Line{
		{Kind: diff.Context, Old: 1, New: 1, Text: "one"},
		{Kind: diff.Added, New: 2, Text: "two"},
		{Kind: diff.Added, New: 3, Text: "three"},
		{Kind: diff.Context, Old: 2, New: 4, Text: "four"},
		{Kind: diff.Context, Old: 3, New: 5, Text: "five"},
		{Kind: diff.Context, Old: 4, New: 6, Text: "six"},
		{Kind: diff.Removed, Old: 5, Text: "gone"},
		{Kind: diff.Context, Old: 6, New: 7, Text: "seven"},
		{Kind: diff.Removed, Old: 7, Text: "old eight"},
		{Kind: diff.Added, New: 8, Text: "eight"},
	}}
}

func TestCommentFor(t *testing.T) {
	file := review.New([]*diff.File{sendFile()}).Files[0]
	require.Len(t, file.Changes, 3)

	assert.Equal(t, github.ReviewComment{Path: "a.go", Line: 3, Side: "RIGHT", StartLine: 2, StartSide: "RIGHT", Body: "n"},
		commentFor(file.Diff, file.Changes[0], "n"), "added lines: the new side, over all of them")
	assert.Equal(t, github.ReviewComment{Path: "a.go", Line: 5, Side: "LEFT", Body: "n"},
		commentFor(file.Diff, file.Changes[1], "n"), "only removed: the old side")
	assert.Equal(t, github.ReviewComment{Path: "a.go", Line: 8, Side: "RIGHT", Body: "n"},
		commentFor(file.Diff, file.Changes[2], "n"), "replaced: the new lines")
}

func TestPlanReview(t *testing.T) {
	full := review.New([]*diff.File{sendFile()})
	full.UseNotes(memoryNotes{})
	file := full.Files[0]
	require.NoError(t, full.SetNote(file, 0, "Why two?"))
	require.NoError(t, full.SetNote(file, 1, "Sent before"))

	// The review on show is one commit: its change is not in the whole diff.
	commit := &diff.File{NewPath: "b.go", OldPath: "b.go", Lines: []diff.Line{{Kind: diff.Added, New: 1, Text: "undone later"}}}
	shown := review.New([]*diff.File{commit})
	shown.UseNotes(memoryNotes{})
	require.NoError(t, shown.SetNote(shown.Files[0], 0, "Lost"))

	posted := github.Posted{file.Changes[1].ID: github.NoteHash("Sent before")}
	plan := planReview(full, shown, posted)

	require.Len(t, plan.comments, 1)
	assert.Equal(t, "a.go:2–3", plan.comments[0].where)
	assert.Equal(t, 1, plan.posted, "posted already, unchanged")
	assert.Equal(t, []string{"b.go:1"}, plan.unplaced)

	sent := plan.review("head", github.KindComment, "  Overall  ")
	assert.Equal(t, "head", sent.Commit)
	assert.Equal(t, "Overall", sent.Body)
	require.Len(t, sent.Comments, 1)
	assert.Equal(t, "Why two?", sent.Comments[0].Body)
	assert.Equal(t, map[string]string{file.Changes[0].ID: "Why two?"}, plan.sentNotes())

	require.NoError(t, full.SetNote(file, 1, "Sent before, edited"))
	assert.Len(t, planReview(full, shown, posted).comments, 2, "an edited note goes again")
}

func TestRefusal(t *testing.T) {
	empty := reviewPlan{}
	assert.NotEmpty(t, empty.refusal(github.KindComment, " "))
	assert.Empty(t, empty.refusal(github.KindComment, "LGTM overall"))
	assert.Empty(t, empty.refusal(github.KindApprove, ""), "an approval needs nothing")
	assert.NotEmpty(t, empty.refusal(github.KindRequestChanges, ""))
	withNotes := reviewPlan{comments: []plannedComment{{}}}
	assert.Empty(t, withNotes.refusal(github.KindComment, ""))
}
