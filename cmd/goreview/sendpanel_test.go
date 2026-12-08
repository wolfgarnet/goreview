package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	for application.working != nil {
		require.True(t, time.Now().Before(deadline), "the work did not finish")
		application.pollWork()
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
	application.sendReview("Looks good")
	assert.Equal(t, "Sending the review to #7", application.blocked)
	assert.True(t, application.blockedFixed, "a send can't be cancelled")
	waitForWork(t, application)

	assert.Empty(t, application.blocked)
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
}

func TestSendRefusesNothing(t *testing.T) {
	application, _ := sendApp(t)
	application.openSend()
	application.sendReview(" ")
	assert.Nil(t, application.working, "no notes and no message: nothing sent")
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
	assert.Equal(t, "Sending the reply", application.blocked)
	waitForWork(t, application)
	assert.True(t, calledWith(t, calls, "addPullRequestReviewThreadReply"))
	assert.True(t, calledWith(t, calls, "body=Fixed."))
}

func TestCancelledReplySendsNothing(t *testing.T) {
	application, calls, _ := threadApp(t, false)
	application.openReply(application.pull.discussion.Threads[0])
	application.finishReply("Never mind", false)
	assert.Nil(t, application.working)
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

func waitForViewed(t *testing.T, application *app, count int) {
	t.Helper()
	for range count {
		select {
		case err := <-application.pull.viewing:
			require.NoError(t, err)
		case <-time.After(10 * time.Second):
			require.Fail(t, "the viewed mark did not finish")
		}
	}
}

func TestMarkViewed(t *testing.T) {
	application, calls := sendApp(t)
	application.pull.opened.Pull.ID = "P1"
	application.view.OnProgress = application.syncViewed // as newApp wires it
	file := application.view.Review().Files[0]

	application.view.ToggleFile(file)
	assert.Nil(t, application.pull.viewing, "off unless github.markViewed")

	application.view.ToggleFile(file) // unchecked again
	application.markViewed = true
	application.view.ToggleFile(file)
	waitForViewed(t, application, 1)
	assert.True(t, calledWith(t, calls, "markFileAsViewed("))
	assert.True(t, calledWith(t, calls, "path=a.go"))

	application.view.ToggleFile(file)
	waitForViewed(t, application, 1)
	assert.True(t, calledWith(t, calls, "unmarkFileAsViewed("), "unmarked when a change is unchecked")
}

func TestUnmarksOnlyWhatItMarked(t *testing.T) {
	application, calls := sendApp(t)
	application.pull.opened.Pull.ID = "P1"
	application.markViewed = true
	application.view.OnProgress = application.syncViewed
	file := application.view.Review().Files[0]
	require.NoError(t, application.view.Review().SetChecked(file, 0, true))

	application.view.CheckFile(file, false) // checked before this session
	assert.Nil(t, application.pull.viewing, "never marked: not unmarked")
	assert.False(t, calledWith(t, calls, "unmarkFileAsViewed("))
}
