package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/store"
)

func TestCommandLineSymbols(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.22\n",
		"fetch/fetch.go":  "package fetch\n\ntype Client struct{}\n\nfunc (client *Client) FetchAll() {}\n",
		"fetch/helper.go": "package fetch\n\nconst retries = 3\n",
	} {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	index, err := navigate.Load(context.Background(), root, root, nil)
	require.NoError(t, err)

	application := commandApp(t)
	application.navigator = &navigator{root: root, index: index, sources: map[string]*review.File{}}
	application.openCommandLine()
	line := application.commands
	line.input.SetText("fetchall")
	application.buildCommands()
	assert.Equal(t, []string{"Client.FetchAll"}, sectionLabels(line, sectionSymbols))
	for index, entry := range line.entries {
		if entry.label == "Client.FetchAll" {
			assert.Equal(t, "method in fetch", entry.hint)
			line.selected = index
		}
	}
	application.runCommand()
	assert.True(t, application.view.InSource(), "the file at its declaration")
	saved, err := store.ReadRecent(line.recentPath)
	require.NoError(t, err)
	assert.Equal(t, []store.Recent{{Kind: "line", ID: "fetch/fetch.go:5"}}, saved)

	application.openCommandLine()
	line.input.SetText("retri")
	application.buildCommands()
	assert.Equal(t, []string{"retries"}, sectionLabels(line, sectionSymbols))
}

func TestCommandLineNotesAndThreads(t *testing.T) {
	application := commandApp(t)
	reviewed := application.view.Review()
	file := reviewed.Files[0]
	kept, err := store.Open(filepath.Join(t.TempDir(), "checks.json"))
	require.NoError(t, err)
	reviewed.UseNotes(kept)
	reviewed.UseRangeNotes(kept)
	require.NoError(t, reviewed.SetNote(file, 0, "Why not\nuse a constant here?"))
	require.NoError(t, reviewed.SetRangeNote(review.RangeNote{ID: "r", Path: "elsewhere.go", Side: review.SideNew, First: 4, Last: 4, Note: "The constant lives here"}))
	application.pull = &pullRequest{
		opened:        github.Opened{Pull: github.Pull{Number: 7, HeadRefOid: "abc"}, Head: "abc"},
		hasDiscussion: true, discussion: sampleDiscussion(),
	}
	application.placeDiscussion()
	application.navigator = &navigator{}

	application.openCommandLine()
	line := application.commands
	line.input.SetText("constant")
	application.buildCommands()
	assert.Equal(t, []string{"a.go:2  use a constant here?", "elsewhere.go:4  The constant lives here"}, sectionLabels(line, sectionNotes),
		"the line of the note holding it")

	line.input.SetText("it was")
	application.buildCommands()
	threads := sectionLabels(line, sectionThreads)
	require.Equal(t, []string{"a.go:2  It was 0."}, threads)
	for index, entry := range line.entries {
		if entry.section == sectionThreads && !entry.heading {
			assert.Equal(t, "ana", entry.hint)
			line.selected = index
		}
	}
	application.runCommand()
	saved, err := store.ReadRecent(line.recentPath)
	require.NoError(t, err)
	assert.Empty(t, saved, "threads and notes aren't kept as recent")
}
