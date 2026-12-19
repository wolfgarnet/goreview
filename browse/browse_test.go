package browse

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repository makes a throwaway repository with one commit, then changes
// the working tree after it.
func repository(t *testing.T) (string, string) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	top := t.TempDir()
	run := func(arguments ...string) string {
		command := exec.Command("git", arguments...)
		command.Dir = top
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
		return strings.TrimSpace(string(output))
	}
	write := func(path string, content string) {
		full := filepath.Join(top, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	run("init", "-q")
	write("README.md", "# hello\n")
	write("cmd/tool/main.go", "package main\n")
	write("gone.txt", "soon gone\n")
	write(".gitignore", "*.log\n")
	run("add", ".")
	run("commit", "-qm", "First")
	commit := run("rev-parse", "HEAD")
	write("new.go", "package new\n")
	write("debug.log", "ignored\n")
	write("README.md", "# hello again\n")
	require.NoError(t, os.Remove(filepath.Join(top, "gone.txt")))
	return top, commit
}

func TestFiles(t *testing.T) {
	top, commit := repository(t)
	tests := []struct {
		name     string
		revision string
		want     []string
	}{
		{name: "the working tree: untracked in, ignored and deleted out", revision: "", want: []string{".gitignore", "README.md", "cmd/tool/main.go", "new.go"}},
		{name: "a commit", revision: commit, want: []string{".gitignore", "README.md", "cmd/tool/main.go", "gone.txt"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, err := Files(top, test.revision)
			require.NoError(t, err)
			assert.Equal(t, test.want, files)
		})
	}
}

func TestRead(t *testing.T) {
	top, commit := repository(t)
	content, err := Read(top, "", "README.md")
	require.NoError(t, err)
	assert.Equal(t, "# hello again\n", content, "the working tree: as on disk")
	content, err = Read(top, commit, "README.md")
	require.NoError(t, err)
	assert.Equal(t, "# hello\n", content, "a commit: as committed")
	_, err = Read(top, commit, "new.go")
	assert.Error(t, err, "not in that commit")
}

func TestResolve(t *testing.T) {
	top, commit := repository(t)
	hash, err := Resolve(top, "HEAD")
	require.NoError(t, err)
	assert.Equal(t, commit, hash)
	_, err = Resolve(top, "nonsense")
	assert.Error(t, err)
	found, err := Top(filepath.Join(top, "cmd"))
	require.NoError(t, err)
	resolved, _ := filepath.EvalSymlinks(top)
	assert.Equal(t, resolved, found, "from a folder inside, the top")
}

// labels are rows as text: set in by depth, folders with their fold.
func labels(rows []Row) []string {
	var lines []string
	for _, row := range rows {
		line := strings.Repeat("  ", row.Depth) + row.Name
		if row.Folder {
			line += map[bool]string{true: "/ open", false: "/"}[row.Open]
		}
		lines = append(lines, line)
	}
	return lines
}

func TestTree(t *testing.T) {
	tree := NewTree([]string{"b.go", "A.md", "cmd/goreview/main.go", "cmd/goreview/help.go", "docs/x/spec.md", "docs/y.md", "zeta/z.go"})
	assert.Equal(t, []string{
		"cmd/goreview/",
		"docs/",
		"zeta/",
		"A.md",
		"b.go",
	}, labels(tree.Rows()), "every folder folded; folders first, by name, case aside; a folder holding one folder is one line")

	tree.Toggle("cmd/goreview")
	tree.Toggle("docs")
	tree.Toggle("docs/x")
	assert.Equal(t, []string{
		"cmd/goreview/ open",
		"  help.go",
		"  main.go",
		"docs/ open",
		"  x/ open",
		"    spec.md",
		"  y.md",
		"zeta/",
		"A.md",
		"b.go",
	}, labels(tree.Rows()))
	tree.Toggle("docs")
	assert.NotContains(t, labels(tree.Rows()), "  y.md", "folded again")

	assert.True(t, tree.Reveal("zeta/z.go"), "a file's folders unfold")
	assert.Contains(t, labels(tree.Rows()), "  z.go")
	assert.False(t, tree.Reveal("cmd/missing.go"))
	assert.False(t, tree.Reveal("nowhere/file.go"))
	assert.True(t, tree.Reveal("A.md"), "a file at the top")
}

func TestLog(t *testing.T) {
	top, first := repository(t)
	run := func(arguments ...string) {
		command := exec.Command("git", arguments...)
		command.Dir = top
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Bob", "GIT_AUTHOR_EMAIL=bob@example.com",
			"GIT_COMMITTER_NAME=Bob", "GIT_COMMITTER_EMAIL=bob@example.com")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	run("add", ".")
	run("commit", "-qm", "Second\n\nWith a body\nof two lines.")
	run("mv", "cmd/tool/main.go", "cmd/tool/tool.go")
	run("commit", "-qm", "Rename the tool")

	commits, err := Log(top, "", "", false, 0, 10)
	require.NoError(t, err)
	require.Len(t, commits, 3)
	assert.Equal(t, "Rename the tool", commits[0].Subject, "newest first")
	assert.Equal(t, "Bob", commits[1].Author)
	assert.Equal(t, "With a body\nof two lines.", commits[1].Body)
	assert.Equal(t, first, commits[2].Hash)
	assert.True(t, commits[2].Root)
	assert.False(t, commits[1].Root)
	assert.False(t, commits[1].When.IsZero())
	assert.True(t, strings.HasPrefix(commits[2].Hash, commits[2].Short))

	body, err := Message(top, commits[1].Hash)
	require.NoError(t, err)
	assert.Equal(t, "With a body\nof two lines.", body, "a commit's message after its subject")

	paged, err := Log(top, "", "", false, 1, 1)
	require.NoError(t, err)
	require.Len(t, paged, 1)
	assert.Equal(t, "Second", paged[0].Subject, "skip one, take one")

	followed, err := Log(top, "", "cmd/tool/tool.go", true, 0, 10)
	require.NoError(t, err)
	require.Len(t, followed, 2, "a file's history follows its rename")
	assert.Equal(t, first, followed[1].Hash)

	folder, err := Log(top, "", "cmd", false, 0, 10)
	require.NoError(t, err)
	assert.Len(t, folder, 2, "a folder's: the commits that touched it")

	at, err := Log(top, first, "", false, 0, 10)
	require.NoError(t, err)
	assert.Len(t, at, 1, "from a revision back")
}

func TestBlame(t *testing.T) {
	top, first := repository(t)
	blame, err := ReadBlame(top, first, "README.md")
	require.NoError(t, err)
	require.Contains(t, blame.Lines, 1)
	line := blame.Lines[1]
	assert.Equal(t, first, line.Hash)
	assert.Equal(t, 1, line.Line)
	assert.Equal(t, "README.md", line.Path)
	commit := blame.Commits[first]
	assert.Equal(t, "Ada", commit.Author)
	assert.Equal(t, "First", commit.Subject)
	assert.False(t, commit.When.IsZero())
	assert.True(t, commit.Root, "the first commit: nothing before it")

	working, err := ReadBlame(top, "", "README.md")
	require.NoError(t, err)
	assert.Equal(t, NotCommitted, working.Lines[1].Hash, "changed on disk, not committed")
}

func TestLineCounts(t *testing.T) {
	top, first := repository(t)
	run := func(arguments ...string) {
		command := exec.Command("git", arguments...)
		command.Dir = top
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	run("add", "README.md")
	run("commit", "-qm", "Again")
	counts, err := LineCounts(top, "", "README.md")
	require.NoError(t, err)
	assert.Equal(t, [2]int{1, 0}, counts[first], "the first commit added its line")
	assert.Len(t, counts, 2)
	for hash, count := range counts {
		if hash != first {
			assert.Equal(t, [2]int{1, 1}, count, "the second changed it")
		}
	}
}
