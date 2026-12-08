package github

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runGit runs git in a test repository and fails the test when it fails.
func runGit(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	output, err := command.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(arguments, " "), output)
	return strings.TrimSpace(string(output))
}

func commitFile(t *testing.T, directory string, name string, content string, message string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644))
	runGit(t, directory, "add", name)
	runGit(t, directory, "commit", "-q", "-m", message)
	return runGit(t, directory, "rev-parse", "HEAD")
}

// fixture is a clone of an origin that serves pull request 7, the way
// GitHub does: refs/pull/7/head beside the branches.
type fixture struct {
	origin string
	clone  string
	// base is master's tip, head the pull request's.
	base string
	head string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "remote", "owner", "repo.git")
	require.NoError(t, os.MkdirAll(origin, 0o755))
	runGit(t, origin, "init", "-q", "--bare", "-b", "master")

	author := filepath.Join(root, "author")
	runGit(t, root, "init", "-q", "-b", "master", author)
	base := commitFile(t, author, "main.go", "package main\n", "first")
	runGit(t, author, "checkout", "-q", "-b", "feature")
	head := commitFile(t, author, "main.go", "package main\n\nfunc main() {}\n", "add main")
	runGit(t, author, "push", "-q", origin, "master", "feature:refs/pull/7/head")

	clone := filepath.Join(root, "clone")
	runGit(t, root, "clone", "-q", origin, clone)
	return fixture{origin: origin, clone: clone, base: base, head: head}
}

// fakeGH is a gh that answers each call with the next of responses, the
// last one repeated, and logs its arguments one call per line.
func fakeGH(t *testing.T, directory string, responses ...string) (Client, string) {
	t.Helper()
	folder := t.TempDir()
	for index, response := range responses {
		require.NoError(t, os.WriteFile(filepath.Join(folder, fmt.Sprintf("response%d", index)), []byte(response), 0o644))
	}
	log := filepath.Join(folder, "log")
	script := fmt.Sprintf(`#!/bin/sh
folder=%q
echo "$*" >> "$folder/log"
count=$(wc -l < "$folder/log")
index=$((count - 1))
if [ "$index" -ge %d ]; then index=%d; fi
cat "$folder/response$index"
`, folder, len(responses), len(responses)-1)
	program := filepath.Join(folder, "gh")
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))
	return Client{Program: program, Directory: directory}, log
}

func pullJSON(t *testing.T, pull Pull) string {
	t.Helper()
	content, err := json.Marshal(pull)
	require.NoError(t, err)
	return string(content)
}

func samplePull(head string) Pull {
	pull := Pull{
		Number: 7, Title: "Add main", URL: "https://github.com/owner/repo/pull/7",
		State: "OPEN", BaseRefName: "master", HeadRefName: "feature", HeadRefOid: head,
	}
	pull.Author.Login = "alice"
	return pull
}

func TestParseRemote(t *testing.T) {
	tests := []struct {
		address string
		host    string
		owner   string
		name    string
	}{
		{"https://github.com/owner/repo.git", "github.com", "owner", "repo"},
		{"https://github.com/owner/repo", "github.com", "owner", "repo"},
		{"https://user@github.com/owner/repo/", "github.com", "owner", "repo"},
		{"git@github.com:owner/repo.git", "github.com", "owner", "repo"},
		{"ssh://git@github.example.com:2222/owner/repo.git", "github.example.com", "owner", "repo"},
		{"work-github:owner/repo.git", "work-github", "owner", "repo"},
		{"/srv/git/owner/repo.git", "", "owner", "repo"},
		{"file:///srv/git/owner/repo", "", "owner", "repo"},
		{"repo", "", "", "repo"},
	}
	for _, test := range tests {
		t.Run(test.address, func(t *testing.T) {
			host, owner, name := parseRemote(test.address)
			assert.Equal(t, test.host, host)
			assert.Equal(t, test.owner, owner)
			assert.Equal(t, test.name, name)
		})
	}
}

func TestRepository(t *testing.T) {
	repository, err := samplePull("").Repository()
	require.NoError(t, err)
	assert.Equal(t, Repository{Host: "github.com", Owner: "owner", Name: "repo"}, repository)

	_, err = Pull{URL: "https://github.com/owner/repo"}.Repository()
	assert.Error(t, err)
}

func TestHeader(t *testing.T) {
	tests := []struct {
		name   string
		change func(pull *Pull)
		header string
	}{
		{"open", func(pull *Pull) {}, "#7 Add main · alice · master ← feature · open"},
		{"draft", func(pull *Pull) { pull.IsDraft = true }, "#7 Add main · alice · master ← feature · draft"},
		{"merged", func(pull *Pull) { pull.State = "MERGED" }, "#7 Add main · alice · master ← feature · merged"},
		{"closed", func(pull *Pull) { pull.State = "CLOSED"; pull.IsDraft = true }, "#7 Add main · alice · master ← feature · closed"},
		{"fork", func(pull *Pull) {
			pull.IsCrossRepository = true
			pull.HeadRepositoryOwner.Login = "bob"
		}, "#7 Add main · alice · master ← bob:feature · open"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pull := samplePull("")
			test.change(&pull)
			assert.Equal(t, test.header, pull.Header())
		})
	}
}

func TestView(t *testing.T) {
	client, log := fakeGH(t, t.TempDir(), pullJSON(t, samplePull("abc")), pullJSON(t, samplePull("abc")))

	pull, err := client.View("")
	require.NoError(t, err)
	assert.Equal(t, "Add main", pull.Title)
	assert.Equal(t, "alice", pull.Author.Login)

	_, err = client.View("feature")
	require.NoError(t, err)

	content, err := os.ReadFile(log)
	require.NoError(t, err)
	calls := strings.Split(strings.TrimSpace(string(content)), "\n")
	require.Len(t, calls, 2)
	assert.Equal(t, "pr view --json "+fields, calls[0], "no argument: gh finds the branch's")
	assert.Equal(t, "pr view feature --json "+fields, calls[1])
}

func TestViewFailure(t *testing.T) {
	folder := t.TempDir()
	program := filepath.Join(folder, "gh")
	script := "#!/bin/sh\necho 'no pull requests found for branch \"topic\"' >&2\nexit 1\n"
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))

	_, err := Client{Program: program, Directory: folder}.View("")
	require.Error(t, err)
	assert.Equal(t, `no pull requests found for branch "topic"`, err.Error(), "gh's words, without the exit status")
	assert.ErrorIs(t, err, ErrNoPull)

	other := filepath.Join(folder, "other")
	script = "#!/bin/sh\necho 'To get started with GitHub CLI, please run:  gh auth login' >&2\nexit 4\n"
	require.NoError(t, os.WriteFile(other, []byte(script), 0o755))
	_, err = Client{Program: other, Directory: folder}.View("7")
	require.Error(t, err)
	assert.Equal(t, "gh pr view: To get started with GitHub CLI, please run:  gh auth login", err.Error())
	assert.NotErrorIs(t, err, ErrNoPull)
	var exit *exec.ExitError
	assert.ErrorAs(t, err, &exit, "the exit status is kept for callers")

	_, err = Client{Program: filepath.Join(folder, "missing"), Directory: folder}.View("")
	assert.ErrorIs(t, err, ErrNoGH)
}

func TestOpen(t *testing.T) {
	fixture := newFixture(t)
	client, _ := fakeGH(t, fixture.clone, pullJSON(t, samplePull(fixture.head)))

	opened, err := Open(client, "7")
	require.NoError(t, err)
	assert.Equal(t, fixture.head, opened.Head)
	assert.Equal(t, fixture.base, opened.Base)
	assert.Equal(t, fixture.head, runGit(t, fixture.clone, "rev-parse", HeadRef(7)))
	assert.Equal(t, fixture.base, runGit(t, fixture.clone, "rev-parse", BaseRef(7)))
	assert.Equal(t, []string{fixture.base + "...refs/goreview/pr/7/head"}, opened.Arguments())

	diff := runGit(t, fixture.clone, append([]string{"diff", "--stat"}, opened.Arguments()...)...)
	assert.Contains(t, diff, "main.go")
	assert.Equal(t, "master", runGit(t, fixture.clone, "branch", "--show-current"), "the checkout is left alone")
}

func TestOpenReadsAgainAfterAPush(t *testing.T) {
	fixture := newFixture(t)
	stale := samplePull("0000000000000000000000000000000000000000")
	client, log := fakeGH(t, fixture.clone, pullJSON(t, stale), pullJSON(t, samplePull(fixture.head)))

	opened, err := Open(client, "")
	require.NoError(t, err)
	assert.Equal(t, fixture.head, opened.Pull.HeadRefOid)

	content, err := os.ReadFile(log)
	require.NoError(t, err)
	calls := strings.Split(strings.TrimSpace(string(content)), "\n")
	require.Len(t, calls, 2)
	assert.True(t, strings.HasPrefix(calls[1], "pr view 7 "), "read again by number: %s", calls[1])
}

func TestOpenMerged(t *testing.T) {
	fixture := newFixture(t)
	// Merge the pull request into master on the origin, with a merge
	// commit, the way GitHub's merge button does.
	merger := filepath.Join(t.TempDir(), "merger")
	runGit(t, filepath.Dir(merger), "clone", "-q", fixture.origin, merger)
	runGit(t, merger, "fetch", "-q", "origin", "refs/pull/7/head")
	runGit(t, merger, "merge", "-q", "--no-ff", "-m", "Merge #7", "FETCH_HEAD")
	merge := runGit(t, merger, "rev-parse", "HEAD")
	runGit(t, merger, "push", "-q", "origin", "master")

	pull := samplePull(fixture.head)
	pull.State = "MERGED"
	pull.MergeCommit = &struct {
		Oid string `json:"oid"`
	}{Oid: merge}
	client, _ := fakeGH(t, fixture.clone, pullJSON(t, pull))

	opened, err := Open(client, "7")
	require.NoError(t, err)
	assert.Equal(t, fixture.base, opened.Base, "the base as it was when merged")
	diff := runGit(t, fixture.clone, append([]string{"diff", "--stat"}, opened.Arguments()...)...)
	assert.Contains(t, diff, "main.go")
}

func TestFindRemote(t *testing.T) {
	fixture := newFixture(t)
	runGit(t, fixture.clone, "remote", "add", "upstream", "git@github.com:owner/repo.git")
	runGit(t, fixture.clone, "remote", "add", "fork", "git@github.com:bob/repo.git")

	remote, err := FindRemote(fixture.clone, Repository{Host: "github.com", Owner: "owner", Name: "repo"})
	require.NoError(t, err)
	assert.Equal(t, "upstream", remote, "the same host wins")

	remote, err = FindRemote(fixture.clone, Repository{Host: "example.com", Owner: "Owner", Name: "Repo"})
	require.NoError(t, err)
	assert.Equal(t, "origin", remote, "owner and name match without the host")

	_, err = FindRemote(fixture.clone, Repository{Host: "github.com", Owner: "carol", Name: "repo"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "github.com/carol/repo")
}

func TestDefaultBranch(t *testing.T) {
	fixture := newFixture(t)
	assert.Equal(t, "origin/master", DefaultBranch(fixture.clone))
	assert.Equal(t, "master", DefaultBranch(t.TempDir()), "no repository, no origin")
}

func TestAtHead(t *testing.T) {
	fixture := newFixture(t)
	assert.True(t, AtHead(fixture.clone, fixture.base))
	assert.False(t, AtHead(fixture.clone, fixture.head))
}

func TestWorktree(t *testing.T) {
	fixture := newFixture(t)
	client, _ := fakeGH(t, fixture.clone, pullJSON(t, samplePull(fixture.head)))
	_, err := Open(client, "7")
	require.NoError(t, err)
	folder := filepath.Join(fixture.clone, ".git", "goreview")
	worktree := NewWorktree(fixture.clone, folder, 7)

	require.NoError(t, worktree.Prepare(fixture.head))
	assert.True(t, AtHead(worktree.Path, fixture.head))
	content, err := os.ReadFile(filepath.Join(worktree.Path, "main.go"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "func main")

	require.NoError(t, worktree.Prepare(fixture.base), "moved to another commit")
	assert.True(t, AtHead(worktree.Path, fixture.base))

	require.NoError(t, os.RemoveAll(worktree.Path))
	require.NoError(t, worktree.Prepare(fixture.head), "made again after the folder went")
	assert.True(t, AtHead(worktree.Path, fixture.head))

	assert.Empty(t, runGit(t, fixture.clone, "status", "--porcelain"), "the checkout stays clean")
}

func TestPrune(t *testing.T) {
	fixture := newFixture(t)
	opener, _ := fakeGH(t, fixture.clone, pullJSON(t, samplePull(fixture.head)))
	_, err := Open(opener, "7")
	require.NoError(t, err)
	folder := filepath.Join(fixture.clone, ".git", "goreview")
	require.NoError(t, NewWorktree(fixture.clone, folder, 7).Prepare(fixture.head))

	open, _ := fakeGH(t, fixture.clone, `{"state":"OPEN"}`)
	pruned, err := Prune(open, folder)
	require.NoError(t, err)
	assert.Empty(t, pruned)
	assert.DirExists(t, filepath.Join(folder, "pr", "7"))

	closed, _ := fakeGH(t, fixture.clone, `{"state":"MERGED"}`)
	pruned, err = Prune(closed, folder)
	require.NoError(t, err)
	assert.Equal(t, []int{7}, pruned)
	assert.NoDirExists(t, filepath.Join(folder, "pr", "7"))
	assert.Empty(t, runGit(t, fixture.clone, "for-each-ref", "refs/goreview/"))
}

// olderFields are the fields an older gh offers, from its own error message.
// gh pr list and gh pr view share them. One unknown field fails a call.
var olderFields = strings.Fields(`additions assignees author autoMergeRequest baseRefName
	body changedFiles closed closedAt comments commits createdAt deletions files
	headRefName headRefOid headRepository headRepositoryOwner id isCrossRepository
	isDraft labels latestReviews maintainerCanModify mergeCommit mergeStateStatus
	mergeable mergedAt mergedBy milestone number potentialMergeCommit projectCards
	projectItems reactionGroups reviewDecision reviewRequests reviews state
	statusCheckRollup title updatedAt url`)

func TestFieldsOlderGH(t *testing.T) {
	for _, field := range strings.Split(fields+","+listFields, ",") {
		assert.Contains(t, olderFields, field)
	}
}

func TestList(t *testing.T) {
	requested := `[{"number":3,"title":"Fix login","author":{"login":"bob"},"headRefName":"fix","updatedAt":"2026-12-06T10:00:00Z"}]`
	all := `[{"number":5,"title":"Add main","author":{"login":"alice"},"isDraft":true,"headRefName":"feature","updatedAt":"2026-12-07T10:00:00Z"},` +
		`{"number":3,"title":"Fix login","author":{"login":"bob"},"headRefName":"fix","updatedAt":"2026-12-06T10:00:00Z"}]`
	client, log := fakeGH(t, t.TempDir(), requested, all)

	listed, err := List(client)
	require.NoError(t, err)
	require.Len(t, listed, 2)
	assert.Equal(t, 3, listed[0].Number, "review requested comes first")
	assert.True(t, listed[0].Requested)
	assert.Equal(t, 5, listed[1].Number, "then the rest, without repeats")
	assert.False(t, listed[1].Requested)
	assert.True(t, listed[1].IsDraft)
	assert.Equal(t, 2026, listed[1].UpdatedAt.Year())

	content, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Contains(t, string(content), "--search review-requested:@me")
}

func TestMatches(t *testing.T) {
	listed := Listed{Number: 1495, Title: "Scenario playground", HeadRefName: "feature/SAL3-1495"}
	listed.Author.Login = "alice"
	tests := []struct {
		filter string
		want   bool
	}{
		{"", true},
		{"play", true},
		{"PLAY scen", true},
		{"#1495", true},
		{"alice", true},
		{"sal3", true},
		{"bob", false},
		{"play bob", false},
	}
	for _, test := range tests {
		t.Run(test.filter, func(t *testing.T) {
			assert.Equal(t, test.want, listed.Matches(test.filter))
		})
	}
}

func TestSeen(t *testing.T) {
	fixture := newFixture(t)
	assert.Empty(t, Seen(fixture.clone, 7))
	require.NoError(t, MarkSeen(fixture.clone, 7, fixture.base))
	assert.Equal(t, fixture.base, Seen(fixture.clone, 7))

	folder := filepath.Join(fixture.clone, ".git", "goreview")
	closed, _ := fakeGH(t, fixture.clone, `{"state":"CLOSED"}`)
	pruned, err := Prune(closed, folder)
	require.NoError(t, err)
	assert.Equal(t, []int{7}, pruned)
	assert.Empty(t, Seen(fixture.clone, 7), "pruned with the other refs")
}

// An agent holds the worktree at the commit it reads: a move to another
// waits for it to let go, and one at the same commit doesn't.
func TestWorktreeHold(t *testing.T) {
	fixture := newFixture(t)
	runGit(t, fixture.clone, "fetch", "-q", "origin", "+refs/pull/7/head:"+HeadRef(7))
	worktree := NewWorktree(fixture.clone, t.TempDir(), 7)

	release, err := worktree.Hold(fixture.head)
	require.NoError(t, err)
	assert.True(t, AtHead(worktree.Path, fixture.head), "ready when held")
	again, err := worktree.Hold(fixture.head)
	require.NoError(t, err, "held twice at one commit")
	require.NoError(t, worktree.Prepare(fixture.head), "no move: no wait")

	moved := make(chan error, 1)
	go func() { moved <- worktree.Prepare(fixture.base) }()
	select {
	case <-moved:
		t.Fatal("moved under an agent")
	case <-time.After(200 * time.Millisecond):
	}
	assert.True(t, worktree.Waiting(), "the move waits")
	release()
	release() // once is enough
	select {
	case <-moved:
		t.Fatal("moved under the second agent")
	case <-time.After(200 * time.Millisecond):
	}
	assert.True(t, AtHead(worktree.Path, fixture.head))
	again()
	select {
	case err := <-moved:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("never moved")
	}
	assert.True(t, AtHead(worktree.Path, fixture.base))
}
