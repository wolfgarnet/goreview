package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/session"
)

func gitIn(t *testing.T, directory string, arguments ...string) string {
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

func TestWithSince(t *testing.T) {
	repository := t.TempDir()
	gitIn(t, repository, "init", "-q", "-b", "master")
	commit := func(content string) string {
		require.NoError(t, os.WriteFile(filepath.Join(repository, "a.txt"), []byte(content), 0o644))
		gitIn(t, repository, "add", ".")
		gitIn(t, repository, "commit", "-qm", content)
		return gitIn(t, repository, "rev-parse", "HEAD")
	}
	first, second := commit("one"), commit("two")

	pullAt := func(number int, head string) *app {
		opened := github.Opened{Head: head}
		opened.Pull.Number = number
		return &app{pull: &pullRequest{client: github.Client{Directory: repository}, opened: opened}}
	}
	require.Empty(t, pullAt(7, second).withSince(session.Range{}).Since, "never reviewed")

	require.NoError(t, github.MarkSeen(repository, 7, first))
	tests := []struct {
		name   string
		app    *app
		wanted string
	}{
		{"a new head since", pullAt(7, second), first},
		{"the head last reviewed", pullAt(7, first), ""},
		{"another pull request", pullAt(8, second), ""},
		{"no pull request open", pullAt(0, second), ""},
		{"not goreview pr", &app{}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.wanted, test.app.withSince(session.Range{}).Since)
		})
	}
}
