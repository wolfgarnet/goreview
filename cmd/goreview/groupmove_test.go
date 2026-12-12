package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/groups"
)

// movingApp is the app grouped by the agent's groupsAnswer: Values › x
// (a.go's first change), Values › y (its second), and Ungrouped (b.go's),
// with a command line to pick in.
func movingApp(t *testing.T) *app {
	t.Helper()
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.newCommandLine(application.face, filepath.Join(folder, "recent.json"))
	application.startGrouping()
	waitForGroups(t, application)
	return application
}

// pick runs the picker's entry labelled label.
func pick(t *testing.T, application *app, label string) {
	t.Helper()
	line := application.commands
	for index, entry := range line.entries {
		if entry.label == label && !entry.heading {
			line.selected = index
			application.runCommand()
			return
		}
	}
	require.Failf(t, "no entry", "%q not in %v", label, commandLabels(line))
}

func TestMovingAChange(t *testing.T) {
	application := movingApp(t)
	reviewed := application.view.Review()
	line := application.commands

	application.startMoveToGroup(reviewed.Files[0], 0)
	require.True(t, line.open)
	assert.Equal(t, []string{"# Move a.go:2 from Values › x to…", "Values › y", "Ungrouped"}, commandLabels(line), "groups of changes, not its own")

	line.input.SetText("val")
	application.buildCommands()
	assert.Equal(t, []string{"# Move a.go:2 from Values › x to…", "Values › y", "New group: val"}, commandLabels(line), "fuzzy matched, and a name no group has")
	line.input.SetText("Y")
	application.buildCommands()
	assert.NotContains(t, commandLabels(line), "New group: Y", "a group is called y")

	line.input.SetText("")
	application.buildCommands()
	pick(t, application, "Values › y")
	assert.False(t, line.open)
	assert.Equal(t, []string{
		"[ ] 0/2     ▼ Values",
		"[ ] 0/2         y",
		"[ ] 0/1       Ungrouped",
	}, rowLabels(application), "x left empty is dropped")
	grouper := application.grouper
	assert.Equal(t, "Values › y", groupPath(grouper.selected), "its new group selected")
	assert.Equal(t, 0, application.view.Current(), "still in focus")
	assert.Equal(t, "Moved to Values › y", application.notices.Notice())
	assert.True(t, application.groupMark(reviewed.Files[0], 0).Moved, "marked as moved by hand")
	assert.False(t, application.groupMark(reviewed.Files[0], 1).Moved)
	assert.Empty(t, line.lastQuery, "a pick is no search to come back to")

	saved, ok, err := groups.Read(application.groupsPath())
	require.NoError(t, err)
	require.True(t, ok)
	assert.Len(t, saved.Moved, 1, "saved")
	again := groupsApp(t, filepath.Dir(filepath.Dir(application.grouper.checksPath)), echoAgent)
	again.showByGroup(true)
	assert.Equal(t, rowLabels(application), rowLabels(again), "kept for the review")
}

func TestMovingToANewGroup(t *testing.T) {
	application := movingApp(t)
	reviewed := application.view.Review()

	application.startMoveToGroup(reviewed.Files[1], 0)
	application.commands.input.SetText("Functions")
	application.buildCommands()
	pick(t, application, "New group: Functions")
	assert.Equal(t, []string{
		"[ ] 0/2     ▼ Values",
		"[ ] 0/1         x",
		"[ ] 0/1         y",
		"[ ] 0/1       Functions",
	}, rowLabels(application), "Ungrouped left empty goes")

	application.startMoveToGroup(reviewed.Files[1], 0)
	assert.Contains(t, commandLabels(application.commands), "Ungrouped", "offered with none ungrouped")
	pick(t, application, "Ungrouped")
	assert.Contains(t, rowLabels(application), "[ ] 0/1       Ungrouped")
}

func TestMovingNeedsTheAgentsGroups(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.newCommandLine(application.face, filepath.Join(t.TempDir(), "recent.json"))
	reviewed := application.view.Review()

	assert.NotContains(t, menuLabels(application.changeActions(reviewed.Files[0], 0)), "Move to group…")
	application.startMoveToGroup(reviewed.Files[0], 0)
	assert.False(t, application.commands.open, "groups by folder follow the files")
	assert.Contains(t, application.notices.Notice(), "Groups by folder follow the files")

	moving := movingApp(t)
	assert.Contains(t, menuLabels(moving.changeActions(reviewed.Files[0], 0)), "Move to group…")
	moving.view.FocusChange(0, 0)
	assert.Contains(t, actionNames(moving), "Move this change to a group…")
}

func TestRegroupingSaysWhatItReplaces(t *testing.T) {
	application := movingApp(t)
	application.startMoveToGroup(application.view.Review().Files[0], 0)
	pick(t, application, "Values › y")

	application.startGrouping()
	waitForGroups(t, application)
	assert.Contains(t, application.groupStatus(), "1 change moved by hand now placed by the AI")
	assert.Empty(t, application.grouper.set.Moved)
}

// menuLabels are menu items' labels.
func menuLabels(items []codeview.MenuItem) []string {
	var labels []string
	for _, item := range items {
		labels = append(labels, item.Label)
	}
	return labels
}
