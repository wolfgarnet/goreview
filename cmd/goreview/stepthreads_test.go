package main

import (
	"bytes"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/goreview/github"
)

func steppingDiscussion() github.Discussion {
	thread := func(id string, path string, line int, text string, author string, bot bool, resolved bool) github.Thread {
		return github.Thread{ID: id, Path: path, Line: line, Side: "RIGHT", Text: text, Resolved: resolved,
			Comments: []github.Comment{{Author: author, Bot: bot, Body: id, At: discussionNow}}}
	}
	return github.Discussion{
		Threads: []github.Thread{
			thread("gone", "gone.go", 9, "", "dee", false, false),
			thread("x", "a.go", 2, "var x = 1", "ana", false, false),
			thread("done", "a.go", 2, "var x = 1", "bo", false, true),
			thread("package", "a.go", 1, "package a", "lint", true, false),
			thread("b", "b.go", 3, "", "eve", false, false),
		},
		Comments: []github.Comment{{Author: "cy", Body: "Big change.", At: discussionNow}, {Author: "ci", Bot: true, Body: "Coverage", At: discussionNow}},
	}
}

func steppingApp(t *testing.T) *app {
	application := askApp(t, echoAgent)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.newDiscussionPanel(&face)
	application.navigator = &navigator{}
	application.pull = &pullRequest{opened: github.Opened{Pull: github.Pull{Number: 7, HeadRefOid: "abc"}, Head: "abc"}, hasDiscussion: true, discussion: steppingDiscussion()}
	application.placeDiscussion()
	return application
}

func threadIDs(threads []github.Thread) []string {
	var ids []string
	for _, thread := range threads {
		ids = append(ids, thread.ID)
	}
	return ids
}

func TestUnresolvedThreads(t *testing.T) {
	application := steppingApp(t)
	assert.Equal(t, []string{"package", "x", "b", "gone"}, threadIDs(application.unresolvedThreads()),
		"the review's files by line, then the rest by path; resolved left out")
	application.discussion.hideBots = true
	assert.Equal(t, []string{"x", "b", "gone"}, threadIDs(application.unresolvedThreads()), "bots hidden")
}

func TestStepThread(t *testing.T) {
	application := steppingApp(t)
	var visited []string
	for range 5 {
		application.stepThread(1)
		visited = append(visited, application.pull.stepped)
	}
	assert.Equal(t, []string{"package", "x", "b", "gone", "package"}, visited, "wraps round")
	application.stepThread(-1)
	assert.Equal(t, "gone", application.pull.stepped)
	assert.Contains(t, application.notices.Notice(), "gone.go:9", "outside the review, without navigation, said so")

	application.pull.stepped = ""
	application.stepThread(-1)
	assert.Equal(t, "gone", application.pull.stepped, "backwards from the start: the last")

	application.pull.stepped = ""
	application.stepThread(1)
	assert.Equal(t, "Unresolved thread 1 of 4 · a.go:1", application.notices.Notice())
	assert.Equal(t, 0, application.view.FileIndex())
}

func TestStepThreadSelectsInThePanel(t *testing.T) {
	application := steppingApp(t)
	application.toggleDiscussion()
	require.True(t, application.discussionOpen())
	application.stepThread(1)
	selected, ok := application.discussion.list.SelectedEntry().(*discussionEntry)
	require.True(t, ok)
	require.NotNil(t, selected.thread)
	assert.Equal(t, "package", selected.thread.ID)
	assert.Contains(t, application.discussion.area.GetText(), "package")

	application.selectDiscussion(selected)
	assert.Nil(t, application.discussion.stepped, "the selection's event is skipped once")
}

func TestStepThreadWithNone(t *testing.T) {
	application := steppingApp(t)
	for index := range application.pull.discussion.Threads {
		application.pull.discussion.Threads[index].Resolved = true
	}
	application.placeDiscussion()
	application.stepThread(1)
	assert.Equal(t, "No unresolved threads", application.notices.Notice())

	application.pull = nil
	application.stepThread(1)
	assert.Contains(t, application.notices.Notice(), "No pull request")
}

func TestDiscussionFilters(t *testing.T) {
	application := steppingApp(t)
	application.toggleDiscussion()
	ids := func() []string {
		var shown []string
		for _, found := range application.discussion.entries {
			entry := found.(*discussionEntry)
			switch {
			case entry.thread != nil:
				shown = append(shown, entry.thread.ID)
			case entry.comment != nil:
				shown = append(shown, entry.comment.Author)
			}
		}
		return shown
	}
	assert.Len(t, ids(), 7, "five threads, two comments")

	application.discussion.unresolvedOnly = true
	application.fillDiscussion()
	assert.ElementsMatch(t, []string{"gone", "x", "package", "b"}, ids(), "unresolved threads only")

	application.discussion.hideBots = true
	application.fillDiscussion()
	assert.ElementsMatch(t, []string{"gone", "x", "b"}, ids(), "and no bots")

	application.discussion.unresolvedOnly = false
	application.fillDiscussion()
	assert.ElementsMatch(t, []string{"gone", "x", "done", "b", "cy"}, ids(), "no bots: their comments and threads")
}
