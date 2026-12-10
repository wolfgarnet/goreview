package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/ebitenui/ebitenui/event"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/goreview/github"
)

func sampleChecks() github.Discussion {
	started := discussionNow.Add(-10 * time.Minute)
	return github.Discussion{
		Checks: []github.Check{
			{Name: "deploy", State: github.CheckPassed, Summary: "Deployed"},
			{Name: "lint", State: github.CheckPending, App: "GitHub Actions", Workflow: "CI", Started: discussionNow.Add(-40 * time.Second)},
			{Name: "test", State: github.CheckFailed, App: "GitHub Actions", Workflow: "CI", Started: started, Completed: started.Add(3 * time.Minute),
				Title: "2 failed", Summary: "Two tests failed.", Text: "--- FAIL: TestX", Link: "https://ci/1"},
			{Name: "fmt", State: github.CheckSkipped},
		},
		Annotations: []github.Annotation{
			{Check: "test", Path: "a.go", Line: 2, Level: "failure", Title: "TestX", Message: "want 2\ngot 1"},
			{Check: "lint", Path: "b.go", Line: 9, Level: "warning", Message: "unused x"},
		},
	}
}

func TestCheckEntries(t *testing.T) {
	discussion := sampleChecks()
	lines := func(expanded *github.Check) []string {
		var lines []string
		for _, entry := range checkEntries(discussion, expanded) {
			lines = append(lines, entry.line(discussionNow))
		}
		return lines
	}
	assert.Equal(t, []string{
		"× test · GitHub Actions / CI · failed after 3 m · 1 message",
		"● lint · GitHub Actions / CI · running for 40 s · 1 message",
		"√ deploy · passed",
		"– fmt · skipped",
	}, lines(nil), "failing first, messages counted")
	assert.Equal(t, []string{
		"× test · GitHub Actions / CI · failed after 3 m · 1 message",
		"    a.go:2 · failure · TestX",
		"● lint · GitHub Actions / CI · running for 40 s · 1 message",
		"√ deploy · passed",
		"– fmt · skipped",
	}, lines(&discussion.Checks[2]), "the expanded check's messages under it")
}

func TestSelectingACheckExpandsIt(t *testing.T) {
	application := askApp(t, echoAgent)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.newDiscussionPanel(&face)
	discussion := sampleDiscussion()
	checks := sampleChecks()
	discussion.Checks, discussion.Annotations = checks.Checks, checks.Annotations
	application.pull = &pullRequest{opened: github.Opened{Pull: github.Pull{Number: 7, HeadRefOid: "abc"}, Head: "abc"}, hasDiscussion: true, discussion: discussion}
	application.placeDiscussion()
	application.toggleDiscussion()
	require.Len(t, application.discussion.entries, 8, "four entries of the discussion, then four checks")

	lint := application.discussion.entries[5].(*discussionEntry)
	application.selectDiscussion(lint)
	// The list tells of its selection after the update, as in the window:
	// left queued, the two selections would undo each other for ever.
	event.ExecuteDeferred()
	require.Len(t, application.discussion.entries, 9)
	assert.NotNil(t, application.discussion.entries[6].(*discussionEntry).message, "lint's message under it")
	assert.Same(t, lint.check, application.discussion.list.SelectedEntry().(*discussionEntry).check, "still selected")
	assert.Contains(t, application.discussion.area.GetText(), "lint")

	application.selectDiscussion(application.discussion.entries[4].(*discussionEntry))
	event.ExecuteDeferred()
	require.Len(t, application.discussion.entries, 9)
	assert.NotNil(t, application.discussion.entries[5].(*discussionEntry).message, "test's message now; lint's folded")
	assert.NotNil(t, application.discussion.entries[7].(*discussionEntry).check)
}

func TestCheckProgress(t *testing.T) {
	testCases := []struct {
		name  string
		check github.Check
		want  string
	}{
		{"failed, no times", github.Check{State: github.CheckFailed}, "failed"},
		{"waiting", github.Check{State: github.CheckPending}, "waiting"},
		{"passed in", github.Check{State: github.CheckPassed, Started: discussionNow, Completed: discussionNow.Add(90 * time.Minute)}, "passed in 1 h 30 m"},
		{"passed, no times", github.Check{State: github.CheckPassed}, "passed"},
		{"skipped", github.Check{State: github.CheckSkipped}, "skipped"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, checkProgress(&testCase.check, discussionNow))
		})
	}
}

func TestCheckDetail(t *testing.T) {
	discussion := sampleChecks()
	entries := checkEntries(discussion, &discussion.Checks[2])
	detail := entries[0].detail(discussionNow)
	assert.Equal(t, "**test** · GitHub Actions / CI · failed after 3 m\n\n### 2 failed\n\nTwo tests failed.\n\n--- FAIL: TestX\n\nIts page: https://ci/1", detail)
	assert.Equal(t, "**fmt** · skipped\n\n*No output.*", entries[4].detail(discussionNow))
	assert.Equal(t, "**test** · `a.go:2` · failure\n\n### TestX\n\nwant 2\ngot 1", entries[1].detail(discussionNow))

	long := github.Check{Name: "log", State: github.CheckFailed, Text: strings.Repeat("x", maxCheckOutput+10)}
	cut := (&discussionEntry{check: &long}).detail(discussionNow)
	assert.Less(t, len(cut), maxCheckOutput+100)
	assert.Contains(t, cut, "the rest is on its page")
}

func TestGoToMessage(t *testing.T) {
	application := askApp(t, echoAgent)
	application.pull = &pullRequest{opened: github.Opened{Pull: github.Pull{Number: 7, HeadRefOid: "abc"}, Head: "abc"}, hasDiscussion: true, discussion: sampleChecks()}
	application.placeDiscussion()
	application.navigator = &navigator{}
	discussion := application.pull.discussion
	entries := checkEntries(discussion, &discussion.Checks[2])
	lint := checkEntries(discussion, &discussion.Checks[1])

	application.goToMessage(entries[1].message)
	require.Equal(t, 0, application.view.FileIndex())
	assert.Empty(t, application.notices.Notice(), "its line is in the diff")

	application.goToMessage(lint[2].message)
	assert.Contains(t, application.notices.Notice(), "b.go:9 is not in this review")
}

func TestDuration(t *testing.T) {
	for span, want := range map[time.Duration]string{
		5 * time.Second:  "5 s",
		3 * time.Minute:  "3 m",
		2 * time.Hour:    "2 h",
		61 * time.Minute: "1 h 1 m",
	} {
		assert.Equal(t, want, duration(span))
	}
}
