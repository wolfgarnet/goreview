package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/store"
)

func TestGoToEntries(t *testing.T) {
	application := searchApp(t)
	line := application.commands
	typeQuery(t, application, "zz") // waits for the repository's files

	testCases := []struct {
		query string
		want  []string
	}{
		{":2", []string{"Go to line 2 in a.go"}},
		{" :12 ", []string{"Go to line 12 in a.go"}},
		{"a.go:1", []string{"Go to a.go:1"}},
		{"b.go:3", []string{"Go to other/b.go:3"}},
		{"othb:3", []string{"Go to other/b.go:3"}},
		{"go:5", []string{"Go to a.go:5", "Go to other/b.go:5"}},
		{":0", nil},
		{"a.go", nil},
		{"nowhere:4", nil},
	}
	for _, testCase := range testCases {
		t.Run(testCase.query, func(t *testing.T) {
			line.input.SetText(testCase.query)
			application.buildCommands()
			assert.Equal(t, testCase.want, sectionLabels(line, sectionGoTo))
		})
	}
}

func TestGoToRuns(t *testing.T) {
	application := searchApp(t)
	line := application.commands
	typeQuery(t, application, "b.go:3")
	require.Equal(t, "# Go to", commandLabels(line)[0], "first, so Enter goes there")
	assert.Equal(t, 1, line.selected)
	application.runCommand()
	assert.True(t, application.view.InSource(), "the file outside the review, at its line")

	saved, err := store.ReadRecent(line.recentPath)
	require.NoError(t, err)
	assert.Equal(t, []store.Recent{{Kind: "line", ID: "other/b.go:3"}}, saved)
}
