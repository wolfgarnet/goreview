package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/groups"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/session"
)

// groupsDiff has two changes in a.go and one in lib/b.go.
const groupsDiff = `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,7 +1,7 @@
 package a
-var x = 1
+var x = 2
 
 
 
-var y = 1
+var y = 2
diff --git a/lib/b.go b/lib/b.go
--- a/lib/b.go
+++ b/lib/b.go
@@ -1,2 +1,3 @@
 package lib
+func B() {}
 // end
`

// fakeAgent answers every prompt with answer, keeping the prompt in
// folder/prompt.txt.
func fakeAgent(t *testing.T, folder string, answer string) ask.Agent {
	t.Helper()
	answerPath := filepath.Join(folder, "answer.txt")
	require.NoError(t, os.WriteFile(answerPath, []byte(answer), 0o644))
	script := "cat > '" + filepath.Join(folder, "prompt.txt") + "'; cat '" + answerPath + "'"
	return ask.Agent{Name: "fake", Arguments: func(string) []string { return []string{"sh", "-c", script} }}
}

// groupsApp is the app on groupsDiff, with agent and groups kept under
// folder.
func groupsApp(t *testing.T, folder string, agent ask.Agent) *app {
	t.Helper()
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	codeFace := &text.GoTextFace{Source: source, Size: 12}
	face := text.Face(codeFace)
	files, err := diff.Parse(strings.NewReader(groupsDiff))
	require.NoError(t, err)
	reviewed := review.New(files)
	application := newApp(reviewed, codeFace, &face, 1, codeview.DefaultSettings)
	application.face = &face
	application.title = "main..feature"
	application.loader = &session.Loader{Directory: folder, Arguments: []string{"main..feature"}}
	application.navigator = &navigator{}
	application.settings = config.Default()
	application.newAskPanel(&face, agent, nil)
	application.newGrouper(&face, filepath.Join(folder, "goreview", "checks.json"))
	application.placeGroups(reviewed)
	return application
}

// rowLabels are the file list's group rows as shown.
func rowLabels(application *app) []string {
	var labels []string
	for _, row := range application.grouper.rows {
		labels = append(labels, groupLabel(row.(*groupRow)))
	}
	return labels
}

// waitForGroups waits for the agent grouping to finish.
func waitForGroups(t *testing.T, application *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for application.grouper.running {
		require.True(t, time.Now().Before(deadline), "the agent did not finish")
		application.pollGroups()
		time.Sleep(5 * time.Millisecond)
	}
}

const groupsAnswer = "```json\n" + `{"groups": [
  {"title": "Values", "summary": "Raises x and y.", "groups": [
    {"title": "x", "summary": "Raises x.", "changes": ["c1"]},
    {"title": "y", "summary": "Raises y.", "mechanical": true, "changes": ["c2"]}]}
]}` + "\n```"

func TestGroupsByFolderWithoutAnAgent(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	grouper := application.grouper
	assert.Equal(t, "", application.groupStatus(), "nothing to say by file")

	application.groupsKeyPressed(false)
	assert.True(t, grouper.byGroup)
	assert.Equal(t, []string{
		"[ ] 0/2     ▼ (top folder)",
		"[ ] 0/2         a.go",
		"[ ] 0/1     ▼ lib/",
		"[ ] 0/1         b.go",
	}, rowLabels(application))
	assert.Equal(t, "By folder · Shift+G groups by what changes do", application.groupStatus())

	application.groupsKeyPressed(false)
	assert.False(t, grouper.byGroup, "g again: the files")
}

func TestGroupingByAnAgent(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	grouper := application.grouper

	application.groupsKeyPressed(true)
	assert.True(t, grouper.running)
	assert.True(t, grouper.byGroup, "groups shown while the agent works")
	assert.Contains(t, application.groupStatus(), "Grouping… 0:00")
	waitForGroups(t, application)

	assert.Equal(t, "Grouped by fake · 1 change placed in Ungrouped", application.groupStatus())
	assert.Equal(t, []string{
		"[ ] 0/2     ▼ Values",
		"[ ] 0/1         x",
		"[ ] 0/1         y",
		"[ ] 0/1       Ungrouped",
	}, rowLabels(application))

	prompt, err := os.ReadFile(filepath.Join(folder, "prompt.txt"))
	require.NoError(t, err)
	assert.Contains(t, string(prompt), "Under review: main..feature")
	assert.Contains(t, string(prompt), "[c1] a.go:2 in var x\n-var x = 1\n+var x = 2\n", "the unit named")
	assert.Contains(t, string(prompt), "[c3] lib/b.go:2 in func B\n+func B() {}\n")

	again := groupsApp(t, folder, echoAgent)
	again.showByGroup(true)
	assert.Equal(t, "Grouped by fake · Shift+G groups again", again.groupStatus(), "kept for the review")
	assert.Equal(t, rowLabels(application), rowLabels(again))

	again.loader.Selected = []string{"abc^", "abc"}
	again.placeGroups(again.view.Review())
	assert.Equal(t, "By folder · Shift+G groups by what changes do", again.groupStatus(), "another commit picked: not grouped yet")
}

func TestSelectingAGroup(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper
	reviewed := application.view.Review()

	application.pickGroupRow(grouper.rows[2].(*groupRow))
	require.True(t, grouper.shown)
	assert.Equal(t, "Values › y · 0/1 checked · mechanical, the AI says", grouper.title.Label)
	assert.Equal(t, "AI summary: Raises y.", grouper.summary.Label)
	assert.Equal(t, 0, application.view.FileIndex())

	require.NoError(t, reviewed.SetChecked(reviewed.Files[0], 1, true))
	application.refreshGroups()
	assert.Equal(t, "Values › y · 1/1 checked · mechanical, the AI says", grouper.title.Label)
	assert.Equal(t, "[-] 1/2     ▼ Values", rowLabels(application)[0])
	assert.Equal(t, "[x] 1/1         y", rowLabels(application)[2])

	application.pickGroupRow(grouper.rows[3].(*groupRow))
	assert.Equal(t, 1, application.view.FileIndex(), "to the group's first change, in lib/b.go")
	assert.Len(t, grouper.header.Children(), 1, "no summary for Ungrouped")

	grouper.closed[grouper.nodes[0].Group] = true
	application.setGroupRows()
	assert.Equal(t, []string{"[-] 1/2     ► Values", "[ ] 0/1       Ungrouped"}, rowLabels(application), "a closed group's groups hidden")

	application.showByGroup(false)
	assert.False(t, grouper.shown, "the files: no group selected")
}

func TestGroupingFails(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, "I would rather not."))
	application.startGrouping()
	waitForGroups(t, application)
	assert.Equal(t, "Grouping failed: the answer holds no JSON", application.groupStatus())
	assert.Equal(t, "(top folder)", application.grouper.nodes[0].Group.Title, "the groups on show kept")
	_, saved, err := groups.Read(application.groupsPath())
	require.NoError(t, err)
	assert.False(t, saved)
}

func TestGroupingStops(t *testing.T) {
	slow := ask.Agent{Name: "slow", Arguments: func(string) []string { return []string{"sh", "-c", "cat > /dev/null; sleep 10"} }}
	application := groupsApp(t, t.TempDir(), slow)
	application.startGrouping()
	require.True(t, application.grouper.running)
	application.stopGrouping()
	assert.False(t, application.grouper.running)
	assert.Equal(t, "Grouping stopped", application.groupStatus())
}

func TestReloadKeepsGroups(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.startGrouping()
	waitForGroups(t, application)

	files, err := diff.Parse(strings.NewReader(groupsDiff + `diff --git a/c.go b/c.go
--- a/c.go
+++ b/c.go
@@ -1 +1,2 @@
 package c
+var c = 3
`))
	require.NoError(t, err)
	reloaded := review.New(files)
	application.view.SetReview(reloaded)
	application.setEntries(reloaded) // what showReview does for the list
	assert.Equal(t, []string{
		"[ ] 0/2     ▼ Values",
		"[ ] 0/1         x",
		"[ ] 0/1         y",
		"[ ] 0/2       Ungrouped",
	}, rowLabels(application), "the agent's groups kept; the new change ungrouped")
}

func TestReloadRegroupsByFolder(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.showByGroup(true)
	files, err := diff.Parse(strings.NewReader(groupsDiff + `diff --git a/lib/c.go b/lib/c.go
--- a/lib/c.go
+++ b/lib/c.go
@@ -1 +1,2 @@
 package lib
+var c = 3
`))
	require.NoError(t, err)
	reloaded := review.New(files)
	application.view.SetReview(reloaded)
	application.setEntries(reloaded) // what showReview does for the list
	assert.Contains(t, rowLabels(application), "[ ] 0/1         c.go", "a new file in its folder")
}

func TestSelectionFollowsTheChangeInFocus(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper

	application.pickGroupRow(grouper.rows[1].(*groupRow)) // x
	application.followFocus()
	assert.Equal(t, "Values › x · 0/1 checked", grouper.title.Label)

	application.view.ToggleCurrent() // checks x, moves on to y
	application.followFocus()
	assert.Equal(t, "Values › y · 0/1 checked · mechanical, the AI says", grouper.title.Label)
	assert.Equal(t, grouper.rows[2], application.list.SelectedEntry())

	grouper.closed[grouper.nodes[0].Group] = true
	application.setGroupRows()
	application.pickGroupRow(grouper.rows[0].(*groupRow)) // Values, holding y
	application.view.StepChange(-1)                       // to x, still in Values
	application.followFocus()
	assert.Equal(t, "Values · 1/2 checked", grouper.title.Label, "kept while in the group")

	application.view.ToggleCurrent() // unchecks x
	application.view.ShowReviewIndex(1, application.view.Review().Files[1].Changes[0].First)
	application.view.StepChange(1)
	application.view.StepChange(-1)
	application.followFocus()
	assert.Equal(t, "Ungrouped · 0/1 checked", grouper.title.Label, "out of it: the group holding it")
}
