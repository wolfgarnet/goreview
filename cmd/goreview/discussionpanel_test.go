package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/github"
)

var discussionNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

func sampleDiscussion() github.Discussion {
	hours := func(count int) time.Time { return discussionNow.Add(-time.Duration(count) * time.Hour) }
	return github.Discussion{
		Threads: []github.Thread{
			{ID: "t1", Path: "a.go", Line: 2, Side: "RIGHT", Text: "var x = 1", Resolved: true, Comments: []github.Comment{
				{Author: "ana", Body: "Why 1?\nIt was 0.", At: hours(3)},
				{Author: "bo", Body: "Because.", At: hours(2)},
			}},
			{ID: "t2", Path: "gone.go", OriginalLine: 9, Outdated: true, Comments: []github.Comment{{Author: "lint", Bot: true, Body: "Unused", At: hours(5)}}},
		},
		Comments: []github.Comment{{Author: "cy", Body: "Big change.", At: hours(4)}},
		Reviews:  []github.PostedReview{{Author: "bo", State: "APPROVED", At: hours(1)}},
		Totals:   github.Totals{Threads: 2, Comments: 140, Reviews: 1},
	}
}

func TestDiscussionEntries(t *testing.T) {
	var lines []string
	for _, entry := range discussionEntries(sampleDiscussion()) {
		lines = append(lines, entry.line(discussionNow))
	}
	assert.Equal(t, []string{
		"lint (bot) · 5 h ago · gone.go:9 · Unused · outdated",
		"cy · 4 h ago · Big change.",
		"ana · 3 h ago · a.go:2 · Why 1? … (1 reply) · resolved",
		"bo · 1 h ago · approved",
	}, lines, "oldest first, a thread at its first comment")
}

func TestDiscussionDetail(t *testing.T) {
	entries := discussionEntries(sampleDiscussion())
	assert.Equal(t, "`a.go:2` · resolved\n\n**ana**, 3 h ago:\n\nWhy 1?\nIt was 0.\n\n**bo**, 2 h ago:\n\nBecause.", entries[2].detail(discussionNow))
	assert.Equal(t, "**bo**, 1 h ago: approved", entries[3].detail(discussionNow))
	assert.Equal(t, "**cy**, 4 h ago:\n\nBig change.", entries[1].detail(discussionNow))
}

func TestDiscussionCountsAndTitle(t *testing.T) {
	discussion := sampleDiscussion()
	assert.Equal(t, "2 threads, 1 unresolved · 140 comments", discussionCounts(discussion))
	assert.Empty(t, discussionCounts(github.Discussion{}))
	assert.Equal(t, "Discussion · 4 entries · showing the latest 1 of 140 comments; the rest are on GitHub — click one to read it, Escape closes",
		discussionTitle(discussion, 4))
}

func TestDiscussionPanel(t *testing.T) {
	application := askApp(t, echoAgent)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.newDiscussionPanel(&face)
	application.navigator = &navigator{}

	application.toggleDiscussion()
	assert.False(t, application.discussionOpen(), "no pull request: nothing to show")

	pull := github.Pull{Number: 7, HeadRefOid: "abc"}
	application.pull = &pullRequest{opened: github.Opened{Pull: pull, Head: "abc"}, hasDiscussion: true, discussion: sampleDiscussion()}
	application.placeDiscussion()
	application.toggleDiscussion()
	require.True(t, application.discussionOpen())
	require.Len(t, application.discussion.entries, 4)

	thread := application.discussion.entries[2].(*discussionEntry)
	application.selectDiscussion(thread)
	assert.Contains(t, application.discussion.area.GetText(), "Because.")
	assert.Equal(t, 0, application.view.FileIndex(), "a.go is in the review")

	application.selectDiscussion(application.discussion.entries[0].(*discussionEntry))
	assert.Contains(t, application.notices.Notice(), "gone.go:9 is not in this review", "without navigation, said so")

	application.closeDiscussion()
	assert.False(t, application.discussionOpen())
}

func TestThreadActions(t *testing.T) {
	application := askApp(t, echoAgent)
	application.explain = config.Default().AI.Explain
	pull := github.Pull{Number: 7, Title: "Add x", HeadRefOid: "abc"}
	application.pull = &pullRequest{opened: github.Opened{Pull: pull, Head: "abc"}, hasDiscussion: true, discussion: sampleDiscussion()}
	application.placeDiscussion()
	thread := application.pull.discussion.Threads[0]

	items := application.threadActions(thread)
	assert.Equal(t, []string{"Reply…", "Unresolve thread", "—", "Explain this thread", "Ask about this thread…"}, labels(items))

	asked := application.threadTarget(thread)
	assert.Equal(t, "thread:t1", asked.key)
	assert.Equal(t, "the thread on a.go:2", asked.about)
	assert.Contains(t, asked.context.Change, "+var x = 1", "the change its line is in")
	assert.Equal(t, "On a.go:2 (resolved):\nana: Why 1?\nIt was 0.\nbo: Because.\n", asked.context.Threads, "the thread alone")
	assert.Equal(t, 0, asked.change, "an answer can be saved as the change's note")

	items[3].Action()
	waitForAnswer(t, application)
	prompt := application.asker.turns[0].Answer
	assert.Contains(t, prompt, application.explain.Thread)
	assert.Contains(t, prompt, "bo: Because.")

	away := application.threadTarget(application.pull.discussion.Threads[1])
	assert.Equal(t, "the review thread on gone.go:9", away.context.Subject, "outside the review: the thread alone")
	assert.Contains(t, away.context.Threads, "lint (bot): Unused")
}
