package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ebitenui/ebitenui/event"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/browse"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/session"
)

func TestReviewedRevision(t *testing.T) {
	commits := []session.Commit{{Hash: "aaa111", Short: "aaa"}, {Hash: "bbb222", Short: "bbb"}}
	tests := []struct {
		name      string
		arguments []string
		commits   session.Range
		choice    int
		want      string
	}{
		{name: "uncommitted changes: the working tree", commits: session.Range{}, want: ""},
		{name: "a range: its last commit", arguments: []string{"main..feature"}, commits: session.Range{Commits: commits}, want: "bbb222"},
		{name: "a range and uncommitted changes: the working tree", arguments: []string{"main"}, commits: session.Range{Commits: commits, Uncommitted: true}, want: ""},
		{name: "a commit picked", arguments: []string{"main..feature"}, commits: session.Range{Commits: commits}, choice: 1, want: "aaa111"},
		{name: "uncommitted picked", arguments: []string{"main"}, commits: session.Range{Commits: commits, Uncommitted: true}, choice: 3, want: ""},
		{name: "one commit", arguments: []string{"ccc333^!"}, commits: session.Range{}, want: "ccc333"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application := groupsApp(t, t.TempDir(), echoAgent)
			application.newCommitPicker(application.face)
			application.loader.Arguments = test.arguments
			application.setRange(test.commits)
			application.picker.choice = test.choice
			assert.Equal(t, test.want, application.reviewedRevision())
		})
	}
}

// browseRepository is a repository of three commits and a change not
// committed, reviewed from its first commit to HEAD.
func browseRepository(t *testing.T) (*app, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	folder := t.TempDir()
	application := groupsApp(t, folder, echoAgent)
	repository := filepath.Join(folder, "repository")
	require.NoError(t, os.MkdirAll(filepath.Join(repository, "pkg"), 0o755))
	run := func(arguments ...string) {
		command := exec.Command("git", arguments...)
		command.Dir = repository
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	run("init", "-q")
	for _, name := range []string{"README.md", "pkg/a.go", "pkg/b.go"} {
		require.NoError(t, os.WriteFile(filepath.Join(repository, filepath.FromSlash(name)), []byte(strings.Repeat(name+" line\n", 50)+name+"\n"), 0o644))
		run("add", ".")
		run("commit", "-qm", "Add "+name)
	}
	require.NoError(t, os.WriteFile(filepath.Join(repository, "pkg", "a.go"), []byte("not committed\n"), 0o644))
	application.loader.Directory = repository
	application.loader.Arguments = []string{"HEAD~2..HEAD"}
	application.newCommitPicker(application.face)
	application.reloadReview("")
	require.Len(t, application.view.Review().Files, 2, "the range: pkg/a.go and pkg/b.go")
	event.ExecuteDeferred() // as the window does each tick
	return application, repository
}

func TestBrowseThereAndBack(t *testing.T) {
	application, repository := browseRepository(t)
	head := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	application.view.ShowFile(1)
	application.view.ToggleCurrent() // checking the file's change moves on
	index := application.view.FileIndex()
	shown := application.view.File().Diff.Path()
	other := map[string]string{"pkg/a.go": "pkg/b.go", "pkg/b.go": "pkg/a.go"}[shown]
	reviewed := application.view.Review().Files[1].Reviewed()
	require.Positive(t, reviewed)
	application.pushPlace(application.view.Place()) // a place in the review's history

	application.toggleBrowse()
	require.True(t, application.browsing())
	browser := application.browser
	assert.Equal(t, head, browser.revision, "the range's last commit")
	assert.True(t, application.view.Browsing, "the review's keys are off")
	assert.True(t, application.view.InSource())
	assert.Equal(t, shown, application.view.File().Diff.Path(), "the file on show stays")
	assert.Equal(t, browser.list, application.left.Children()[2], "the tree in place of the files")
	back, _ := application.navigator.history.Ways()
	assert.False(t, back, "browsing has its own history")

	require.True(t, application.browseFile("pkg/a.go", 0, true))
	assert.Equal(t, "pkg/a.go\n", lastLine(application), "as committed, not as on disk")
	require.True(t, application.browseFile(other, 0, true))
	application.goBack()
	assert.Equal(t, "pkg/a.go", application.view.File().Diff.Path(), "back to the file before")

	application.toggleBrowse()
	assert.False(t, application.browsing())
	assert.False(t, application.view.Browsing)
	assert.Equal(t, index, application.view.FileIndex(), "the review as it was left")
	assert.Equal(t, reviewed, application.view.Review().Files[1].Reviewed(), "its checks kept")
	back, _ = application.navigator.history.Ways()
	assert.True(t, back, "its history back")
	assert.Equal(t, application.list, application.left.Children()[2])

	application.toggleBrowse()
	assert.Equal(t, "pkg/a.go", application.view.File().Diff.Path(), "browsing again: where it was left")
	assert.Same(t, browser, application.browser, "the same commit is not read again")
}

// lastLine is the last line of the file on show, with its newline.
func lastLine(application *app) string {
	lines := application.view.File().Diff.Lines
	return lines[len(lines)-1].Text + "\n"
}

func TestBrowseSelectionSettles(t *testing.T) {
	application, _ := browseRepository(t)
	require.True(t, application.startBrowse("", "README.md", 0))
	require.True(t, application.browseFile("pkg/a.go", 0, true))
	// The list tells of its selection after the update, as in the window.
	for range 3 {
		event.ExecuteDeferred()
	}
	assert.Equal(t, "pkg/a.go", application.view.File().Diff.Path())
	back, _ := application.navigator.history.Ways()
	assert.True(t, back)
	application.goBack()
	assert.Equal(t, "README.md", application.view.File().Diff.Path(), "one place per file shown, none for the list's echo")
}

func TestBrowseFolderStaysPicked(t *testing.T) {
	application, _ := browseRepository(t)
	require.True(t, application.startBrowse("", "README.md", 0))
	browser := application.browser
	assert.Len(t, browser.list.Entries(), 2, "pkg/ folded, README.md")
	folder := browser.list.Entries()[0].(*browseRow)
	require.True(t, folder.Folder)
	browser.list.SetSelectedEntry(folder) // as a click does
	event.ExecuteDeferred()
	assert.Len(t, browser.list.Entries(), 4, "pkg/ open")
	picked := browser.list.SelectedEntry().(*browseRow)
	assert.Equal(t, "pkg", picked.Path, "the folder stays picked, so the list doesn't scroll to the file on show")
	event.ExecuteDeferred()
	assert.Len(t, browser.list.Entries(), 4, "its echo doesn't fold it again")
	assert.Equal(t, "README.md", application.view.File().Diff.Path())
}

func TestBrowseWorkingTree(t *testing.T) {
	application, _ := browseRepository(t)
	application.loader.Arguments = nil
	application.reloadReview("")
	require.True(t, application.startBrowse("", "", 0))
	assert.Equal(t, "README.md", application.view.File().Diff.Path(), "nothing on show: the readme first")
	assert.Equal(t, "working tree", application.view.SourceTag)

	application.openFile("pkg/a.go")
	assert.Equal(t, "not committed\n", lastLine(application), "the file search opens the file as on disk")
	assert.True(t, application.browser.tree.Reveal("pkg/a.go"))

	application.jump(navigate.Location{Path: "pkg/b.go", Line: 51, Column: 1})
	assert.Equal(t, "pkg/b.go", application.view.File().Diff.Path(), "a jump lands in the tree's files, not the review's")
	assert.True(t, application.view.InSource())
}

func TestBrowseKeepsThroughReload(t *testing.T) {
	application, _ := browseRepository(t)
	require.True(t, application.startBrowse("", "README.md", 0))
	application.reloadReview("")
	assert.True(t, application.view.InSource(), "a reload under browsing leaves the file browsed on show")
	assert.Equal(t, "README.md", application.view.File().Diff.Path())
}

func TestBrowseNavigationAtACommit(t *testing.T) {
	application, _ := browseRepository(t)
	application.toggleBrowse()
	application.navigate(codeview.Request{Path: "pkg/a.go", Line: 1, Column: 1})
	assert.Contains(t, application.notices.Notice(), "working tree")
}

func TestBrowseMissingRevision(t *testing.T) {
	application, _ := browseRepository(t)
	assert.False(t, application.startBrowse("0123456789012345678901234567890123456789", "", 0))
	assert.False(t, application.browsing())
	assert.NotEmpty(t, application.notices.Problem())
}

func TestBrowseMenuOffersMechanics(t *testing.T) {
	application, _ := browseRepository(t)
	application.explain = config.Default().AI.Explain
	require.True(t, application.startBrowse("", "README.md", 0))
	target := codeview.Target{File: application.view.File(), Line: 0, Change: -1, Selection: "line"}
	var found []string
	for _, item := range application.contextMenu(target) {
		found = append(found, item.Label)
	}
	assert.Contains(t, found, "Explain the selection's mechanics", "it asks nothing of the review")
	assert.NotContains(t, found, "Explain the selection", "the rest of the AI asks about a review")
	assert.NotContains(t, found, "Write note on selection…")
}

func TestBrowseHistory(t *testing.T) {
	application, repository := browseRepository(t)
	require.True(t, application.startBrowse("", "README.md", 0))
	browser := application.browser
	reviewed := browser.review

	application.openHistory(false)
	require.NotNil(t, browser.history)
	history := browser.history
	assert.Equal(t, history.list, application.left.Children()[2], "the history in place of the tree")
	require.Len(t, history.commits, 3)
	assert.Contains(t, application.historyLabel(history, history.list.Entries()[0].(*historyRow)), "Add pkg/b.go", "newest first")

	require.True(t, application.showHistoryCommit(1, true))
	assert.False(t, application.view.InSource(), "a commit's change, as a review shows it")
	assert.Equal(t, "pkg/a.go", application.view.File().Diff.Path())
	assert.True(t, application.view.Browsing, "read only")
	application.view.ToggleCurrent()
	assert.Zero(t, application.view.File().Reviewed(), "no checks on a commit browsed")
	application.syncCommitBanner()
	assert.True(t, browser.commitBannerOn, "its message above the code")
	assert.Contains(t, browser.commitText.Label, "Add pkg/a.go")

	application.stepCommit(-1) // <: the older commit
	assert.Equal(t, 2, history.shown)
	assert.Equal(t, "README.md", application.view.File().Diff.Path(), "the first commit, against nothing")
	application.stepCommit(-1)
	assert.Contains(t, application.notices.Notice(), "oldest")

	application.goBack()
	assert.Equal(t, "pkg/a.go", application.view.File().Diff.Path(), "back to the commit before, its own change")
	application.goBack()
	assert.True(t, application.view.InSource(), "back to the file browsed")
	application.syncCommitBanner()
	assert.False(t, browser.commitBannerOn, "no message over a file")

	application.closeHistory()
	assert.Equal(t, browser.list, application.left.Children()[2], "the tree back")

	application.showHistoryFor(t, "pkg/b.go")
	assert.Len(t, browser.history.commits, 1, "the file's history only")

	application.toggleBrowse()
	assert.Same(t, reviewed, application.view.Review(), "the review back, not a commit's")
	_ = repository
}

// showHistoryFor picks a path in the tree and opens its history, as F.
func (app *app) showHistoryFor(t *testing.T, path string) {
	t.Helper()
	app.browser.tree.Reveal(path) // a file's folders unfold; a folder at the top shows
	app.showTreeAt(path)
	app.openHistory(true)
	require.NotNil(t, app.browser.history)
	require.Equal(t, path, app.browser.history.path)
}

func TestBrowseHistoryPages(t *testing.T) {
	application, _ := browseRepository(t)
	require.True(t, application.startBrowse("", "README.md", 0))
	application.showHistoryFor(t, "pkg")
	history := application.browser.history
	assert.Len(t, history.commits, 2, "a folder's history: the commits that touched it")
	application.closeHistory()

	application.openHistory(false)
	history = application.browser.history
	history.commits, history.more = history.commits[:1], true // as if a page ended there
	application.listHistory()
	last := history.list.Entries()[len(history.list.Entries())-1].(*historyRow)
	assert.True(t, last.more)
	assert.Contains(t, application.historyLabel(history, last), "Older commits")
	require.True(t, application.readMoreHistory())
	assert.Len(t, history.commits, 3, "the rest read after")
	assert.False(t, history.more)
}

// waitForBlame waits for the file on show's blame to be read and shown.
func waitForBlame(t *testing.T, application *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for application.view.MarginFile() != application.view.File() {
		require.True(t, time.Now().Before(deadline), "the blame was not read")
		application.pollBlame()
		application.syncBlame()
		time.Sleep(5 * time.Millisecond)
	}
}

func TestBrowseBlame(t *testing.T) {
	application, repository := browseRepository(t)
	require.True(t, application.startBrowse("", "pkg/a.go", 0))
	application.toggleBlame()
	waitForBlame(t, application)
	blame, ok := application.shownBlame()
	require.True(t, ok)
	assert.Equal(t, browse.NotCommitted, blame.Lines[1].Hash, "pkg/a.go is changed on disk")

	require.True(t, application.browseFile("pkg/b.go", 0, true))
	waitForBlame(t, application)
	blame, _ = application.shownBlame()
	hash := blame.Lines[51].Hash
	assert.Equal(t, strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD")), hash)
	margin := blameMargin(blame)
	assert.Contains(t, margin.Lines[51].Text, "Ada", "hash, day and author")

	application.hoverBlame(hash)
	application.syncCommitBanner()
	assert.True(t, application.browser.commitBannerOn, "the commit's message above the code while hovered")
	assert.Contains(t, application.browser.commitText.Label, "Add pkg/b.go")
	application.hoverBlame("")
	application.syncCommitBanner()
	assert.False(t, application.browser.commitBannerOn, "gone when the mouse leaves")
	application.openBlameCommit(hash, 51)
	assert.False(t, application.view.InSource(), "the commit's change")
	assert.Equal(t, "pkg/b.go", application.view.File().Diff.Path())
	application.syncCommitBanner()
	assert.True(t, application.browser.commitBannerOn, "its message above")
	application.goBack()
	assert.True(t, application.view.InSource(), "back to the file blamed")
	application.syncBlame()
	assert.NotNil(t, application.view.MarginFile(), "its blame read once, shown again")

	application.toggleBlame()
	assert.Nil(t, application.view.MarginFile(), "hidden")
	application.toggleBrowse()
	application.syncBlame()
	assert.Nil(t, application.view.MarginFile(), "none in the review")
}

func TestFileHistoryCounts(t *testing.T) {
	application, _ := browseRepository(t)
	require.True(t, application.startBrowse("", "README.md", 0))
	application.showHistoryFor(t, "README.md")
	history := application.browser.history
	label := application.historyLabel(history, history.list.Entries()[0].(*historyRow))
	assert.Contains(t, label, "+51 -0", "the lines the commit added to the file")
}
