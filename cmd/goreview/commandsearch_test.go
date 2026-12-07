package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/store"
)

// searchRepository is a throwaway repository holding the review's a.go and
// two files outside the review.
func searchRepository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	runGit(t, repository, "init", "-q")
	for path, content := range map[string]string{
		"a.go":       "package a\nvar x = 1\n",
		"other/b.go": "package other\n\nfunc Fetch() {}\n",
		"docs/c.md":  "We fetch the data.\n",
	} {
		full := filepath.Join(repository, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	runGit(t, repository, "add", ".")
	runGit(t, repository, "commit", "-qm", "files")
	return repository
}

// searchApp is a command line over searchRepository, open.
func searchApp(t *testing.T) *app {
	application := commandApp(t)
	application.navigator = &navigator{root: searchRepository(t), sources: map[string]*review.File{}}
	application.openCommandLine()
	return application
}

// typeQuery types a query and waits for what is read in the background.
func typeQuery(t *testing.T, application *app, query string) {
	t.Helper()
	line := application.commands
	line.input.SetText(query)
	application.buildCommands()
	line.tick += grepDelay
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		changed := application.pollCommandSearch()
		if changed {
			application.buildCommands()
		}
		search := line.search
		filesDone := search.filesLoaded
		textDone := len([]rune(query)) < minTextQuery || search.grepQuery == query
		if filesDone && textDone {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the background reads didn't finish")
}

func sectionLabels(line *commandLine, section string) []string {
	var labels []string
	for _, entry := range line.entries {
		if entry.section == section && !entry.heading {
			labels = append(labels, entry.label)
		}
	}
	return labels
}

func TestCommandLineFiles(t *testing.T) {
	application := searchApp(t)
	line := application.commands

	typeQuery(t, application, "bgo")
	assert.Equal(t, []string{"other/b.go"}, sectionLabels(line, sectionFiles))

	typeQuery(t, application, "go")
	files := sectionLabels(line, sectionFiles)
	require.NotEmpty(t, files)
	assert.Equal(t, "a.go", files[0], "the review's files first")
	assert.Contains(t, files, "other/b.go")

	for index, entry := range line.entries {
		if entry.label == "other/b.go" {
			line.selected = index
		}
	}
	application.runCommand()
	assert.True(t, application.view.InSource(), "a file outside the review opens as navigation opens one")
	saved, err := store.ReadRecent(line.recentPath)
	require.NoError(t, err)
	assert.Equal(t, []store.Recent{{Kind: "file", ID: "other/b.go"}}, saved)
}

func TestCommandLineText(t *testing.T) {
	application := searchApp(t)
	line := application.commands

	typeQuery(t, application, "fe")
	assert.Empty(t, sectionLabels(line, sectionText), "too short to search as text")

	typeQuery(t, application, "fetch")
	assert.ElementsMatch(t, []string{"docs/c.md:1  We fetch the data.", "other/b.go:3  func Fetch() {}"}, sectionLabels(line, sectionText))

	typeQuery(t, application, "var x")
	assert.Equal(t, []string{"a.go:2  var x = 1"}, sectionLabels(line, sectionText), "the review's line once, not again from the repository")
	for index, entry := range line.entries {
		if entry.section == sectionText && !entry.heading {
			line.selected = index
			assert.Equal(t, []int{8, 9, 10, 11, 12}, entry.positions, "the match bright")
		}
	}
	application.runCommand()
	assert.Equal(t, 0, application.view.FileIndex())

	application.openCommandLine()
	assert.Equal(t, []string{"a.go:2  var x = 1"}, sectionLabels(line, sectionRecent), "a line run comes back as recent")
}

func TestGrep(t *testing.T) {
	repository := searchRepository(t)
	matches, err := grep(context.Background(), repository, "PACKAGE", 10)
	require.NoError(t, err)
	assert.Len(t, matches, 2, "ignoring case")

	matches, err = grep(context.Background(), repository, "package", 1)
	require.NoError(t, err)
	assert.Len(t, matches, 1, "capped")

	matches, err = grep(context.Background(), repository, "nowhere at all", 10)
	require.NoError(t, err)
	assert.Empty(t, matches)
}
