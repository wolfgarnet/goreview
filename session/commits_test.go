package session

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/scope"
)

// branchRepository makes a repository whose master has a root commit and
// one more, and a branch "feature" off the root with two commits:
//
//	root ─ main1            (master)
//	    └─ feature1 ─ feature2  (feature, checked out)
func branchRepository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	git(t, repository, "init", "-q", "-b", "master")
	file := filepath.Join(repository, "a.txt")
	commit := func(message string, lines ...string) {
		writeLines(t, file, lines...)
		git(t, repository, "add", ".")
		git(t, repository, "commit", "-qm", message)
	}
	commit("root", "one", "two", "three")
	commit("main1", "one", "two", "three", "main")
	git(t, repository, "checkout", "-q", "-b", "feature", "HEAD~1")
	commit("feature1", "ONE", "two", "three")
	commit("feature2", "ONE", "two", "THREE")
	return repository
}

func subjects(commitRange Range) []string {
	var result []string
	for _, commit := range commitRange.Commits {
		result = append(result, commit.Subject)
	}
	return result
}

func TestCommits(t *testing.T) {
	repository := branchRepository(t)
	testCases := []struct {
		name            string
		arguments       []string
		want            []string
		wantUncommitted bool
	}{
		{name: "no arguments: only uncommitted", arguments: nil, want: nil},
		{name: "one commit to the working tree", arguments: []string{"HEAD~2"}, want: []string{"feature1", "feature2"}},
		{name: "two dots", arguments: []string{"HEAD~1..HEAD"}, want: []string{"feature2"}},
		{name: "two dots, end left out", arguments: []string{"HEAD~2.."}, want: []string{"feature1", "feature2"}},
		{name: "three dots from the merge base", arguments: []string{"master...feature"}, want: []string{"feature1", "feature2"}},
		{name: "a path gets no picker", arguments: []string{"a.txt"}, want: nil},
		{name: "a flag gets no picker", arguments: []string{"--cached"}, want: nil},
		{name: "two arguments get no picker", arguments: []string{"HEAD~2", "HEAD"}, want: nil},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			commitRange, err := Commits(repository, testCase.arguments)
			require.NoError(t, err)
			assert.Equal(t, testCase.want, subjects(commitRange))
			assert.Equal(t, testCase.wantUncommitted, commitRange.Uncommitted)
		})
	}
}

func TestCommitsHaveTimes(t *testing.T) {
	repository := branchRepository(t)
	commitRange, err := Commits(repository, []string{"master...feature"})
	require.NoError(t, err)
	require.Len(t, commitRange.Commits, 2)
	for _, commit := range commitRange.Commits {
		assert.WithinDuration(t, time.Now(), commit.Time, time.Minute)
	}
}

func TestCommitsSeeUncommittedWork(t *testing.T) {
	repository := branchRepository(t)
	writeLines(t, filepath.Join(repository, "a.txt"), "ONE", "TWO", "THREE")

	commitRange, err := Commits(repository, []string{"HEAD~1"})
	require.NoError(t, err)
	assert.True(t, commitRange.Uncommitted)
	assert.Equal(t, 2, commitRange.Choices())

	commitRange, _ = Commits(repository, []string{"HEAD~1..HEAD"})
	assert.False(t, commitRange.Uncommitted, "a range ending at a commit leaves the working tree out")
}

func TestLoadOneCommit(t *testing.T) {
	repository := branchRepository(t)
	commitRange, err := Commits(repository, []string{"master...feature"})
	require.NoError(t, err)
	require.Len(t, commitRange.Commits, 2)

	loader := &Loader{Directory: repository, Arguments: []string{"master...feature"}, Scope: scope.DefaultSettings}
	all, _, err := loader.Load(nil)
	require.NoError(t, err)
	require.Len(t, all.Files, 1)
	assert.Len(t, all.Files[0].Changes, 2, "the whole range changes the first and the last line")

	loader.Selected = CommitArguments(repository, commitRange.Commits[1])
	second, _, err := loader.Load(nil)
	require.NoError(t, err)
	require.Len(t, second.Files, 1)
	require.Len(t, second.Files[0].Changes, 1, "feature2 changes only the last line")
	change := second.Files[0].Changes[0]
	assert.Equal(t, "THREE", second.Files[0].Diff.Lines[change.Last].Text)
}

func TestCommitArgumentsForARootCommit(t *testing.T) {
	repository := branchRepository(t)
	commitRange, err := Commits(repository, []string{"HEAD~2"})
	require.NoError(t, err)
	root := Commit{Hash: commitRange.Commits[0].Hash + "^"} // feature1's parent: the root

	loader := &Loader{Directory: repository, Selected: CommitArguments(repository, root), Scope: scope.DefaultSettings}
	reviewed, _, err := loader.Load(nil)
	require.NoError(t, err)
	require.Len(t, reviewed.Files, 1)
	assert.Equal(t, "A", reviewed.Files[0].Diff.Status.Letter(), "the root commit adds its files, against the empty tree")
}

func TestCommitsHaveBodies(t *testing.T) {
	repository := branchRepository(t)
	writeLines(t, filepath.Join(repository, "a.txt"), "ONE", "TWO", "THREE")
	git(t, repository, "commit", "-qam", "feature3\n\nWhy it was done.\n\nAnd more.")
	commitRange, err := Commits(repository, []string{"master...feature"})
	require.NoError(t, err)
	require.Len(t, commitRange.Commits, 3)
	assert.Equal(t, "feature3", commitRange.Commits[2].Subject)
	assert.Equal(t, "Why it was done.\n\nAnd more.", commitRange.Commits[2].Body)
	assert.Equal(t, "", commitRange.Commits[0].Body)
}

func TestMessages(t *testing.T) {
	commitRange := Range{Commits: []Commit{
		{Subject: "Add backoff"},
		{Subject: "Wrap calls", Body: "Every call.\nEven the slow ones."},
	}}
	assert.Equal(t, "- Add backoff\n\n- Wrap calls\n  Every call.\n  Even the slow ones.\n", commitRange.Messages(4096))
	assert.Equal(t, "- Add backoff\n\n- Wrap calls\n  Every ca…\n", commitRange.Messages(36), "bodies cut, subjects whole")
	assert.Equal(t, "- Add backoff\n\n- Wrap calls\n", commitRange.Messages(10), "no room for bodies")
	assert.Equal(t, "", Range{}.Messages(4096))
}
