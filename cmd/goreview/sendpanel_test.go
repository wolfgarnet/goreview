package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/scope"
	"github.com/wolfgarnet/goreview/session"
)

func runGit(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory, "-c", "user.name=t", "-c", "user.email=t@t"}, arguments...)...)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
	return strings.TrimSpace(string(output))
}

// sendApp is an app on pull request 7 of a throwaway repository: its base
// has a.go, its head adds a line, and its refs are where goreview pr
// fetches them. gh is a recording script.
func sendApp(t *testing.T) (*app, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	runGit(t, repository, "init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(repository, "a.go"), []byte("package a\n"), 0o644))
	runGit(t, repository, "add", ".")
	runGit(t, repository, "commit", "-qm", "base")
	base := runGit(t, repository, "rev-parse", "HEAD")
	require.NoError(t, os.WriteFile(filepath.Join(repository, "a.go"), []byte("package a\n\nvar x = 1\n"), 0o644))
	runGit(t, repository, "commit", "-qam", "head")
	head := runGit(t, repository, "rev-parse", "HEAD")
	runGit(t, repository, "update-ref", github.HeadRef(7), head)

	folder := t.TempDir()
	calls := filepath.Join(t.TempDir(), "calls")
	require.NoError(t, os.Mkdir(calls, 0o755))
	// Each call's arguments and input go to files of their own: the app reads
	// the threads again right after sending.
	script := fmt.Sprintf("#!/bin/sh\ncalls=%q\nn=$(mktemp \"$calls/call.XXXXXX\")\nprintf '%%s\\n' \"$@\" > \"$n\"\ncat > \"$n.input\"\necho '{}'\n", calls)
	program := filepath.Join(t.TempDir(), "gh")
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))

	notes := memoryNotes{}
	opened := github.Opened{Pull: github.Pull{Number: 7, URL: "https://github.com/owner/repo/pull/7", HeadRefOid: head}, Base: base, Head: head}
	loader := &session.Loader{Directory: repository, Arguments: opened.Arguments(), Scope: scope.DefaultSettings, Notes: notes}
	reviewed, _, err := loader.Load(nil)
	require.NoError(t, err)

	application := askApp(t, echoAgent)
	application.view.SetReview(reviewed)
	application.loader = loader
	application.pull = &pullRequest{client: github.Client{Program: program, Directory: repository}, folder: folder, opened: opened}
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.newSendPanel(&face)
	// Sending, replying and resolving read the threads again in the
	// background, through the fake gh, which writes into the folders above:
	// wait for that read before they are removed. Cleanups run last first,
	// so this runs before theirs.
	t.Cleanup(func() {
		if reading := application.pull.reading; reading != nil {
			select {
			case <-reading:
			case <-time.After(10 * time.Second):
				t.Error("the threads were still being read")
			}
		}
	})
	return application, calls
}

// reviewCall is the recorded call that posted a review: its arguments and
// what it sent.
func reviewCall(t *testing.T, calls string) (string, []byte) {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(calls, "call.??????"))
	require.NoError(t, err)
	for _, path := range found {
		arguments, err := os.ReadFile(path)
		require.NoError(t, err)
		if strings.Contains(string(arguments), "/reviews") {
			input, err := os.ReadFile(path + ".input")
			require.NoError(t, err)
			return string(arguments), input
		}
	}
	require.Fail(t, "no review was posted")
	return "", nil
}

func waitForWork(t *testing.T, application *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for application.window.Working() {
		require.True(t, time.Now().Before(deadline), "the work did not finish")
		require.NoError(t, application.window.Update()) // a tick: the polls run
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSendAReview(t *testing.T) {
	application, calls := sendApp(t)
	reviewed := application.view.Review()
	file := reviewed.Files[0]
	require.NoError(t, reviewed.SetNote(file, 0, "Why x?"))

	application.openSend()
	require.True(t, application.sendOpen())
	assert.Contains(t, application.sender.title.Label, "Send review to #7 as [comment]")
	require.Len(t, application.sender.plan.comments, 1)
	assert.Equal(t, "a.go:2–3", application.sender.plan.comments[0].where)

	application.sender.kind = 1 // approve
	application.sender.input.SetText("Looks good")
	application.sendReview("Looks good")
	assert.False(t, application.window.Working(), "a verdict waits for Enter again")
	assert.Contains(t, application.sender.title.Label, "Enter again to approve #7")
	application.updateSend() // Enter let go
	application.sendReview("Looks good")
	assert.Equal(t, "Sending the review to #7", application.window.BlockedMessage())
	application.window.CancelBlock() // Escape
	assert.Equal(t, "Sending the review to #7", application.window.BlockedMessage(), "a send can't be cancelled")
	waitForWork(t, application)

	assert.Empty(t, application.window.BlockedMessage())
	assert.False(t, application.sendOpen(), "closed once sent")
	called, input := reviewCall(t, calls)
	assert.Contains(t, called, "repos/owner/repo/pulls/7/reviews")
	var sent github.Review
	require.NoError(t, json.Unmarshal(input, &sent))
	assert.Equal(t, github.KindApprove, sent.Kind)
	assert.Equal(t, "Looks good", sent.Body)
	require.Len(t, sent.Comments, 1)
	assert.Equal(t, "Why x?", sent.Comments[0].Body)

	application.openSend()
	assert.Empty(t, application.sender.plan.comments, "posted once")
	assert.Equal(t, 1, application.sender.plan.posted)
	assert.Contains(t, application.sender.title.Label, "as [comment]", "the verdict isn't carried over")
}

// A verdict is public and final: it goes on a second Enter, with the
// message the first was pressed on.
func TestSendConfirmsAVerdict(t *testing.T) {
	tests := []struct {
		name string
		kind int
		// between happens between the two presses.
		between func(application *app)
		sent    bool
	}{
		{name: "a comment goes at once", kind: 0, sent: true},
		{name: "approve on Enter again", kind: 1, between: letGo, sent: true},
		{name: "request changes on Enter again", kind: 2, between: letGo, sent: true},
		{name: "a held Enter repeating doesn't confirm", kind: 1, between: func(*app) {}},
		{name: "an edit asks again", kind: 1, between: func(application *app) {
			application.sender.input.SetText("Looks good!")
			application.updateSend()
		}},
		{name: "reopening asks again", kind: 1, between: func(application *app) {
			application.closeSend()
			application.openSend()
			application.sender.kind = 1
			application.sender.input.SetText("Looks good")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application, _ := sendApp(t)
			application.openSend()
			application.sender.kind = test.kind
			application.sender.input.SetText("Looks good")
			application.sendReview("Looks good")
			if test.between != nil {
				require.False(t, application.window.Working(), "not on the first Enter")
				test.between(application)
				application.sendReview(application.sender.input.Text().String())
			}
			assert.Equal(t, test.sent, application.window.Working())
			if application.window.Working() {
				waitForWork(t, application)
			}
		})
	}
}

// letGo is a tick with no key down, as between two presses of Enter.
func letGo(application *app) {
	application.updateSend()
}

func TestSendRefusesNothing(t *testing.T) {
	application, _ := sendApp(t)
	application.openSend()
	application.sendReview(" ")
	assert.False(t, application.window.Working(), "no notes and no message: nothing sent")
	assert.True(t, application.sendOpen())
}

func TestSendNeedsGoreviewPR(t *testing.T) {
	application, _ := sendApp(t)
	application.pull.detected = true
	application.openSend()
	assert.False(t, application.sendOpen(), "a detected pull request's diff is local")
}

// calledWith is whether some recorded call has part in its arguments.
func calledWith(t *testing.T, calls string, part string) bool {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(calls, "call.??????"))
	require.NoError(t, err)
	for _, path := range found {
		arguments, err := os.ReadFile(path)
		require.NoError(t, err)
		if strings.Contains(string(arguments), part) {
			return true
		}
	}
	return false
}

func threadApp(t *testing.T, resolved bool) (*app, string, string) {
	t.Helper()
	application, calls := sendApp(t)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.newReplyEditor(&face)
	application.pull.hasDiscussion = true
	application.pull.discussion = github.Discussion{Threads: []github.Thread{{
		ID: "T1", Path: "a.go", Line: 3, Side: "RIGHT", Resolved: resolved,
		Comments: []github.Comment{{Author: "ana", Body: "Why x?"}},
	}}}
	application.placeDiscussion()
	require.Len(t, application.pull.threads, 1)
	var key string
	for found := range application.pull.threads {
		key = found
	}
	return application, calls, key
}

func TestReplyToAThread(t *testing.T) {
	application, calls, key := threadApp(t, false)
	items := application.contextMenu(codeview.Target{File: application.view.Review().Files[0], Line: -1, Change: -1, Annotation: key})
	require.Equal(t, []string{"Reply…", "Resolve thread", "—", "Explain this thread", "Ask about this thread…"}, labels(items))

	items[0].Action()
	require.True(t, application.replyOpen())
	assert.Equal(t, "Reply to ana", application.replier.label.Label)
	assert.Nil(t, application.contextMenu(codeview.Target{Annotation: key}), "no menu while replying")

	application.finishReply("Fixed.", true)
	assert.False(t, application.replyOpen())
	assert.Equal(t, "Sending the reply", application.window.BlockedMessage())
	waitForWork(t, application)
	assert.True(t, calledWith(t, calls, "addPullRequestReviewThreadReply"))
	assert.True(t, calledWith(t, calls, "body=Fixed."))
}

func TestCancelledReplySendsNothing(t *testing.T) {
	application, calls, _ := threadApp(t, false)
	application.openReply(application.pull.discussion.Threads[0])
	application.finishReply("Never mind", false)
	assert.False(t, application.window.Working())
	assert.False(t, calledWith(t, calls, "addPullRequestReviewThreadReply"))
}

func TestResolveAThread(t *testing.T) {
	application, calls, key := threadApp(t, true)
	items := application.contextMenu(codeview.Target{Annotation: key})
	require.Equal(t, []string{"Reply…", "Unresolve thread", "—", "Explain this thread", "Ask about this thread…"}, labels(items), "a resolved thread can be unresolved")
	items[1].Action()
	waitForWork(t, application)
	assert.True(t, calledWith(t, calls, "unresolveReviewThread("))
}

// waitForViewed waits until no viewed mark is queued or on its way.
func waitForViewed(t *testing.T, application *app) {
	t.Helper()
	marks := &application.pull.viewed
	deadline := time.Now().Add(10 * time.Second)
	for marks.sending != "" || len(marks.queue) > 0 {
		require.True(t, time.Now().Before(deadline), "the viewed mark did not finish")
		application.pollViewed()
		time.Sleep(5 * time.Millisecond)
	}
}

// viewedCalls are the viewed marks sent, in order: "mark" or "unmark".
func viewedCalls(t *testing.T, calls string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(calls, "call.??????"))
	require.NoError(t, err)
	type call struct {
		at   time.Time
		mark string
	}
	var made []call
	for _, path := range found {
		arguments, err := os.ReadFile(path)
		require.NoError(t, err)
		info, err := os.Stat(path)
		require.NoError(t, err)
		switch {
		case strings.Contains(string(arguments), "unmarkFileAsViewed("):
			made = append(made, call{info.ModTime(), "unmark"})
		case strings.Contains(string(arguments), "markFileAsViewed("):
			made = append(made, call{info.ModTime(), "mark"})
		}
	}
	sort.Slice(made, func(first int, second int) bool { return made[first].at.Before(made[second].at) })
	var marks []string
	for _, call := range made {
		marks = append(marks, call.mark)
	}
	return marks
}

func TestMarkViewed(t *testing.T) {
	application, calls := sendApp(t)
	application.pull.opened.Pull.ID = "P1"
	application.view.OnProgress = application.syncViewed // as newApp wires it
	file := application.view.Review().Files[0]

	application.view.ToggleFile(file)
	waitForViewed(t, application)
	assert.Empty(t, viewedCalls(t, calls), "off unless github.markViewed")

	application.view.ToggleFile(file) // unchecked again
	application.markViewed = true
	application.view.ToggleFile(file)
	waitForViewed(t, application)
	assert.Equal(t, []string{"mark"}, viewedCalls(t, calls))
	assert.True(t, calledWith(t, calls, "path=a.go"))

	application.view.ToggleFile(file)
	waitForViewed(t, application)
	assert.Equal(t, []string{"mark", "unmark"}, viewedCalls(t, calls), "unmarked when a change is unchecked")
}

// Marks made faster than GitHub takes them go one at a time, the last
// wish winning.
func TestMarkViewedInOrder(t *testing.T) {
	application, calls := sendApp(t)
	application.pull.opened.Pull.ID = "P1"
	application.markViewed = true
	application.view.OnProgress = application.syncViewed
	file := application.view.Review().Files[0]

	application.view.ToggleFile(file) // mark, on its way
	application.view.ToggleFile(file) // unmark, queued
	application.view.ToggleFile(file) // mark again: the queued one says mark
	application.view.ToggleFile(file) // and unmark: the last wish
	waitForViewed(t, application)
	assert.Equal(t, []string{"mark", "unmark"}, viewedCalls(t, calls))
}

// A mark says the whole file was reviewed: only the whole pull request
// says that.
func TestMarkViewedOnlyTheWholePullRequest(t *testing.T) {
	tests := []struct {
		name  string
		setup func(application *app)
	}{
		{name: "one commit picked", setup: func(application *app) { application.loader.Selected = []string{"HEAD^", "HEAD"} }},
		{name: "a detected pull request", setup: func(application *app) { application.pull.detected = true }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application, calls := sendApp(t)
			application.pull.opened.Pull.ID = "P1"
			application.markViewed = true
			application.view.OnProgress = application.syncViewed
			test.setup(application)

			application.view.ToggleFile(application.view.Review().Files[0])
			waitForViewed(t, application)
			assert.Empty(t, viewedCalls(t, calls))
		})
	}
}

func TestUnmarksOnlyWhatItMarked(t *testing.T) {
	application, calls := sendApp(t)
	application.pull.opened.Pull.ID = "P1"
	application.markViewed = true
	application.view.OnProgress = application.syncViewed
	file := application.view.Review().Files[0]
	require.NoError(t, application.view.Review().SetChecked(file, 0, true))

	application.view.CheckFile(file, false) // checked before this session
	waitForViewed(t, application)
	assert.Empty(t, viewedCalls(t, calls), "never marked: not unmarked")
	assert.False(t, calledWith(t, calls, "unmarkFileAsViewed("))
}
