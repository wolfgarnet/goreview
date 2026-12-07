package github

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingGH is a gh that writes its arguments, one per line, and its
// standard input to files, and answers "{}".
func recordingGH(t *testing.T) (Client, string, string) {
	t.Helper()
	folder := t.TempDir()
	arguments, input := filepath.Join(folder, "arguments"), filepath.Join(folder, "input")
	script := fmt.Sprintf("#!/bin/sh\nfor argument in \"$@\"; do printf '%%s\\n' \"$argument\"; done > %q\ncat > %q\necho '{}'\n", arguments, input)
	program := filepath.Join(folder, "gh")
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))
	return Client{Program: program, Directory: t.TempDir()}, arguments, input
}

func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func TestSendReview(t *testing.T) {
	client, arguments, input := recordingGH(t)
	review := Review{Commit: "abc", Kind: KindRequestChanges, Body: "Overall", Comments: []ReviewComment{
		{Path: "a.go", Line: 12, Side: "RIGHT", StartLine: 10, StartSide: "RIGHT", Body: "Why?"},
		{Path: "b.go", Line: 3, Side: "LEFT", Body: "Gone?"},
	}}
	require.NoError(t, client.SendReview(samplePull("abc"), review))

	assert.Equal(t, "api\n--method\nPOST\nrepos/owner/repo/pulls/7/reviews\n--input\n-\n", read(t, arguments))
	var sent map[string]any
	require.NoError(t, json.Unmarshal([]byte(read(t, input)), &sent))
	assert.Equal(t, "abc", sent["commit_id"])
	assert.Equal(t, "REQUEST_CHANGES", sent["event"])
	assert.Equal(t, "Overall", sent["body"])
	comments := sent["comments"].([]any)
	require.Len(t, comments, 2)
	assert.Equal(t, map[string]any{"path": "a.go", "line": 12.0, "side": "RIGHT", "start_line": 10.0, "start_side": "RIGHT", "body": "Why?"}, comments[0])
	assert.Equal(t, map[string]any{"path": "b.go", "line": 3.0, "side": "LEFT", "body": "Gone?"}, comments[1], "one line: no start")
}

func TestSendReviewWithoutComments(t *testing.T) {
	client, _, input := recordingGH(t)
	require.NoError(t, client.SendReview(samplePull("abc"), Review{Commit: "abc", Kind: KindApprove}))
	assert.Contains(t, read(t, input), `"comments":[]`, "a list, never null")
	assert.NotContains(t, read(t, input), `"body"`, "no message: left out")
}

func TestThreadsAndViewed(t *testing.T) {
	testCases := []struct {
		name  string
		call  func(client Client) error
		parts []string
	}{
		{"reply", func(client Client) error { return client.Reply("T1", "Done.") }, []string{"addPullRequestReviewThreadReply", "id=T1", "body=Done."}},
		{"resolve", func(client Client) error { return client.Resolve("T1", true) }, []string{"resolveReviewThread(", "id=T1"}},
		{"unresolve", func(client Client) error { return client.Resolve("T1", false) }, []string{"unresolveReviewThread(", "id=T1"}},
		{"viewed", func(client Client) error { return client.MarkViewed("P1", "a.go", true) }, []string{"markFileAsViewed(", "id=P1", "path=a.go"}},
		{"not viewed", func(client Client) error { return client.MarkViewed("P1", "a.go", false) }, []string{"unmarkFileAsViewed(", "path=a.go"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			client, arguments, _ := recordingGH(t)
			require.NoError(t, testCase.call(client))
			called := read(t, arguments)
			assert.Contains(t, called, "api\ngraphql\n")
			for _, part := range testCase.parts {
				assert.Contains(t, called, part)
			}
		})
	}
}

func TestCommandName(t *testing.T) {
	assert.Equal(t, "gh pr view", commandName([]string{"pr", "view", "7", "--json", "x"}))
	assert.Equal(t, "gh api repos/o/r/pulls/7/reviews", commandName([]string{"api", "--method", "POST", "repos/o/r/pulls/7/reviews"}))
}

func TestPosted(t *testing.T) {
	folder := t.TempDir()
	posted, err := ReadPosted(folder, 7)
	require.NoError(t, err)
	assert.Empty(t, posted, "none yet")

	require.NoError(t, AddPosted(folder, 7, map[string]string{"c1": "Why?"}))
	require.NoError(t, AddPosted(folder, 7, map[string]string{"c2": "Gone?"}))
	posted, err = ReadPosted(folder, 7)
	require.NoError(t, err)
	assert.True(t, posted.Has("c1", "Why?"))
	assert.True(t, posted.Has("c2", "Gone?"), "added to, not replaced")
	assert.False(t, posted.Has("c1", "Why not?"), "an edited note is new")

	other, err := ReadPosted(folder, 8)
	require.NoError(t, err)
	assert.Empty(t, other, "per pull request")

	require.NoError(t, os.WriteFile(filepath.Join(folder, "posted", "9.json"), []byte("{"), 0o644))
	_, err = ReadPosted(folder, 9)
	assert.Error(t, err, "unreadable is an error, not empty")
}

func TestBlobURL(t *testing.T) {
	pull := Pull{URL: "https://github.com/owner/repo/pull/7"}
	assert.Equal(t, "https://github.com/owner/repo/blob/abc/dir/a%20b.go#L4-L9", pull.BlobURL("abc", "dir/a b.go", 4, 9))
	assert.Equal(t, "https://github.com/owner/repo/blob/abc/a.go#L4", pull.BlobURL("abc", "a.go", 4, 4))
}
