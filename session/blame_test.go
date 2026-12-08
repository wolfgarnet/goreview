package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlame(t *testing.T) {
	directory := t.TempDir()
	git := func(arguments ...string) string {
		command := exec.Command("git", arguments...)
		command.Dir = directory
		command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@a", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@a")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
		return strings.TrimSpace(string(output))
	}
	write := func(text string) {
		require.NoError(t, os.WriteFile(filepath.Join(directory, "a.go"), []byte(text), 0o644))
	}
	git("init", "-q")
	write("one\ntwo\n")
	git("add", ".")
	git("commit", "-qm", "first")
	first := git("rev-parse", "HEAD")
	write("one\nTWO\nthree\n")
	git("commit", "-qam", "second")
	second := git("rev-parse", "HEAD")
	write("one\nTWO\nthree\nfour\n")

	tests := []struct {
		name     string
		revision string
		want     map[int]string
	}{
		{"at a commit", second, map[int]string{1: first, 2: second, 3: second}},
		{"the working tree", "", map[int]string{1: first, 2: second, 3: second, 4: NotCommitted}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commits, err := Blame(directory, test.revision, "a.go")
			require.NoError(t, err)
			assert.Equal(t, test.want, commits)
		})
	}

	_, err := Blame(directory, second, "missing.go")
	assert.Error(t, err)
}
