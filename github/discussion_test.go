package github

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const discussionJSON = `{"data": {"repository": {"pullRequest": {
  "reviewThreads": {"nodes": [
    {"path": "main.go", "line": 4, "diffSide": "RIGHT", "isResolved": false, "isOutdated": false,
     "comments": {"nodes": [
       {"author": {"login": "ana"}, "body": "Why here?", "createdAt": "2026-12-01T10:00:00Z",
        "diffHunk": "@@ -1,3 +1,4 @@\n package main\n \n+func main() {\n+\tprintln(1)"},
       {"author": null, "body": "Because.", "createdAt": "2026-12-01T11:00:00Z", "diffHunk": ""}
     ]}},
    {"path": "old.go", "line": 0, "diffSide": "LEFT", "isResolved": true, "isOutdated": true,
     "comments": {"nodes": [{"author": {"login": "bo"}, "body": "Gone", "createdAt": "2026-12-02T10:00:00Z", "diffHunk": "@@ -1 +0,0 @@"}]}}
  ]},
  "commits": {"nodes": [{"commit": {"statusCheckRollup": {"contexts": {"nodes": [
    {"__typename": "CheckRun", "name": "test", "status": "COMPLETED", "conclusion": "FAILURE", "detailsUrl": "https://ci/1",
     "title": "2 failed", "summary": "Summary", "text": "Log", "startedAt": "2026-12-01T10:00:00Z", "completedAt": "2026-12-01T10:03:00Z",
     "checkSuite": {"app": {"name": "GitHub Actions"}, "workflowRun": {"workflow": {"name": "CI"}}},
     "annotations": {"nodes": [{"path": "main.go", "annotationLevel": "FAILURE", "title": "vet", "message": "unused result", "location": {"start": {"line": 4}}}]}},
    {"__typename": "CheckRun", "name": "lint", "status": "IN_PROGRESS", "conclusion": null, "detailsUrl": "", "annotations": {"nodes": []}},
    {"__typename": "StatusContext", "context": "deploy", "state": "SUCCESS", "targetUrl": "https://deploy", "description": "Deployed", "createdAt": "2026-12-01T10:05:00Z"}
  ]}}}}]}
}}}}`

func TestDiscussion(t *testing.T) {
	client, log := fakeGH(t, t.TempDir(), discussionJSON)
	discussion, err := client.Discussion(samplePull("abc"))
	require.NoError(t, err)

	require.Len(t, discussion.Threads, 2)
	first := discussion.Threads[0]
	assert.Equal(t, "main.go", first.Path)
	assert.Equal(t, 4, first.Line)
	assert.Equal(t, "RIGHT", first.Side)
	assert.Equal(t, "\tprintln(1)", first.Text, "the commented line, from the hunk")
	require.Len(t, first.Comments, 2)
	assert.Equal(t, "ana", first.Comments[0].Author)
	assert.Equal(t, "ghost", first.Comments[1].Author, "a deleted account")
	assert.True(t, discussion.Threads[1].Outdated)
	assert.Empty(t, discussion.Threads[1].Text, "a hunk with no lines")

	assert.Equal(t, []Check{
		{
			Name: "test", State: CheckFailed, Link: "https://ci/1", App: "GitHub Actions", Workflow: "CI",
			Title: "2 failed", Summary: "Summary", Text: "Log",
			Started:   time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
			Completed: time.Date(2026, 12, 1, 10, 3, 0, 0, time.UTC),
		},
		{Name: "lint", State: CheckPending},
		{Name: "deploy", State: CheckPassed, Link: "https://deploy", Summary: "Deployed", Started: time.Date(2026, 12, 1, 10, 5, 0, 0, time.UTC)},
	}, discussion.Checks)
	assert.Equal(t, []Annotation{{Check: "test", Path: "main.go", Line: 4, Level: "failure", Title: "vet", Message: "unused result"}}, discussion.Annotations)
	assert.Equal(t, "checks: 1 failed, 1 running, 1 passed", discussion.Summary())

	called, err := os.ReadFile(log)
	require.NoError(t, err)
	for _, part := range []string{"api graphql", "owner=owner", "name=repo", "number=7"} {
		assert.True(t, strings.Contains(string(called), part), part)
	}
}

func TestDiscussionWithoutChecks(t *testing.T) {
	client, _ := fakeGH(t, t.TempDir(), `{"data": {"repository": {"pullRequest": {"reviewThreads": {"nodes": []}, "commits": {"nodes": [{"commit": {"statusCheckRollup": null}}]}}}}}`)
	discussion, err := client.Discussion(samplePull("abc"))
	require.NoError(t, err)
	assert.Empty(t, discussion.Threads)
	assert.Empty(t, discussion.Summary())
}

func TestDiscussionConversation(t *testing.T) {
	client, _ := fakeGH(t, t.TempDir(), `{"data": {"repository": {"pullRequest": {
		"reviewThreads": {"totalCount": 1, "nodes": [{"id": "t", "path": "a.go", "line": 0, "originalLine": 9, "isOutdated": true,
			"comments": {"nodes": [{"author": {"login": "linter", "__typename": "Bot"}, "body": "x", "createdAt": "2026-12-07T10:00:00Z", "diffHunk": "", "url": "https://c/1"}]}}]},
		"comments": {"totalCount": 140, "nodes": [
			{"author": {"login": "ana", "__typename": "User"}, "body": "Looks big.", "createdAt": "2026-12-07T09:00:00Z", "url": "https://c/2"},
			{"author": null, "body": "gone", "createdAt": "2026-12-07T09:30:00Z", "url": "https://c/3"}]},
		"reviews": {"totalCount": 4, "nodes": [
			{"author": {"login": "bo", "__typename": "User"}, "state": "APPROVED", "body": "", "submittedAt": "2026-12-07T11:00:00Z", "url": "https://r/1"},
			{"author": {"login": "bo", "__typename": "User"}, "state": "COMMENTED", "body": "", "submittedAt": "2026-12-07T11:05:00Z", "url": "https://r/2"},
			{"author": {"login": "me", "__typename": "User"}, "state": "PENDING", "body": "draft", "submittedAt": null, "url": "https://r/3"},
			{"author": {"login": "cov", "__typename": "Bot"}, "state": "COMMENTED", "body": "Coverage 80%", "submittedAt": "2026-12-07T11:10:00Z", "url": "https://r/4"}]},
		"commits": {"nodes": []}}}}}`)
	discussion, err := client.Discussion(samplePull("abc"))
	require.NoError(t, err)

	require.Len(t, discussion.Threads, 1)
	assert.Equal(t, 9, discussion.Threads[0].OriginalLine)
	assert.True(t, discussion.Threads[0].Comments[0].Bot)
	assert.Equal(t, "https://c/1", discussion.Threads[0].Comments[0].URL)

	at := func(text string) time.Time {
		parsed, err := time.Parse(time.RFC3339, text)
		require.NoError(t, err)
		return parsed
	}
	assert.Equal(t, []Comment{
		{Author: "ana", Body: "Looks big.", At: at("2026-12-07T09:00:00Z"), URL: "https://c/2"},
		{Author: "ghost", Body: "gone", At: at("2026-12-07T09:30:00Z"), URL: "https://c/3"},
	}, discussion.Comments)
	assert.Equal(t, []PostedReview{
		{Author: "bo", State: "APPROVED", At: at("2026-12-07T11:00:00Z"), URL: "https://r/1"},
		{Author: "cov", Bot: true, State: "COMMENTED", Body: "Coverage 80%", At: at("2026-12-07T11:10:00Z"), URL: "https://r/4"},
	}, discussion.Reviews, "an approval stays empty; a comment-only review and a pending one go")
	assert.Equal(t, Totals{Threads: 1, Comments: 140, Reviews: 4}, discussion.Totals)
}

func TestHunkLineBack(t *testing.T) {
	hunk := "@@ -1,4 +1,5 @@\n one\n-two\n+TWO\n+extra\n three"
	testCases := []struct {
		side string
		back int
		want string
	}{
		{"RIGHT", 0, "three"},
		{"RIGHT", 1, "extra"},
		{"RIGHT", 2, "TWO"},
		{"RIGHT", 3, "one"},
		{"RIGHT", 4, ""},
		{"LEFT", 1, "two"},
		{"LEFT", 2, "one"},
	}
	for _, testCase := range testCases {
		t.Run(fmt.Sprintf("%s %d", testCase.side, testCase.back), func(t *testing.T) {
			assert.Equal(t, testCase.want, hunkLineBack(hunk, testCase.side, testCase.back))
		})
	}
}

func TestThreadStart(t *testing.T) {
	client, _ := fakeGH(t, t.TempDir(), `{"data": {"repository": {"pullRequest": {
		"reviewThreads": {"totalCount": 1, "nodes": [{"id": "t", "path": "a.go", "line": 5, "originalLine": 5, "diffSide": "RIGHT",
			"startLine": 3, "originalStartLine": 3, "startDiffSide": "RIGHT",
			"comments": {"nodes": [{"author": {"login": "ana", "__typename": "User"}, "body": "x", "createdAt": "2026-12-07T10:00:00Z",
				"diffHunk": "@@ -1,3 +1,5 @@\n a\n+b\n+c\n d\n+e"}]}}]},
		"comments": {"nodes": []}, "reviews": {"nodes": []}, "commits": {"nodes": []}}}}}`)
	discussion, err := client.Discussion(samplePull("abc"))
	require.NoError(t, err)
	thread := discussion.Threads[0]
	assert.Equal(t, 3, thread.StartLine)
	assert.Equal(t, "RIGHT", thread.StartSide)
	assert.Equal(t, "c", thread.StartText, "two lines back on the new side")
	assert.Equal(t, "e", thread.Text)
}

// The conversation is read from its end, where it is; threads from the
// start, as they sit on the code.
func TestDiscussionQueryReadsTheLatestConversation(t *testing.T) {
	for _, part := range []string{"reviewThreads(first: 100)", "comments(last: 100)", "reviews(last: 100)"} {
		assert.Contains(t, discussionQuery, part)
	}
}
