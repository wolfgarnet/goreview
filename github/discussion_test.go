package github

import (
	"os"
	"strings"
	"testing"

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
     "annotations": {"nodes": [{"path": "main.go", "annotationLevel": "FAILURE", "title": "vet", "message": "unused result", "location": {"start": {"line": 4}}}]}},
    {"__typename": "CheckRun", "name": "lint", "status": "IN_PROGRESS", "conclusion": null, "detailsUrl": "", "annotations": {"nodes": []}},
    {"__typename": "StatusContext", "context": "deploy", "state": "SUCCESS", "targetUrl": "https://deploy"}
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
		{Name: "test", State: CheckFailed, Link: "https://ci/1"},
		{Name: "lint", State: CheckPending},
		{Name: "deploy", State: CheckPassed, Link: "https://deploy"},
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
