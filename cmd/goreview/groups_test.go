package main

import (
	"bytes"
	"fmt"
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
	return groupsAppOn(t, folder, agent, groupsDiff)
}

// groupsAppOn is the app on a diff of the test's own.
func groupsAppOn(t *testing.T, folder string, agent ask.Agent, diffText string) *app {
	t.Helper()
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	codeFace := &text.GoTextFace{Source: source, Size: 12}
	face := text.Face(codeFace)
	files, err := diff.Parse(strings.NewReader(diffText))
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
		labels = append(labels, groupLabel(row.(*groupRow), plain))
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
    {"title": "y", "summary": "Raises y.", "changes": ["c2"]}]}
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
	assert.Equal(t, "Values › y · 0/1 checked", grouper.title.Label)
	assert.Equal(t, "AI summary: Raises y.", grouper.summary.Label)
	assert.Equal(t, 0, application.view.FileIndex())

	require.NoError(t, reviewed.SetChecked(reviewed.Files[0], 1, true))
	application.refreshGroups()
	assert.Equal(t, "Values › y · 1/1 checked", grouper.title.Label)
	assert.Equal(t, "[-] 1/2     ▼ Values", rowLabels(application)[0])
	assert.Equal(t, "[x] 1/1         y", rowLabels(application)[2])

	application.pickGroupRow(grouper.rows[3].(*groupRow))
	assert.Equal(t, 1, application.view.FileIndex(), "to the group's first change, in lib/b.go")
	assert.Len(t, grouper.header.Children(), 2, "the title and buttons: no summary for Ungrouped")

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
	assert.Equal(t, "1 change new since grouping, under Ungrouped · Shift+G groups again", application.groupStatus(),
		"only c.go is new: lib/b.go was left ungrouped by the agent")

	application.startGrouping()
	waitForGroups(t, application)
	assert.NotContains(t, application.groupStatus(), "new since grouping", "grouped again: nothing new")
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
	assert.Equal(t, "Values › y · 0/1 checked", grouper.title.Label)
	assert.Equal(t, grouper.rows[2], application.list.SelectedEntry())

	grouper.closed[grouper.nodes[0].Group] = true
	application.setGroupRows()
	application.pickGroupRow(grouper.rows[0].(*groupRow)) // Values, holding y
	application.view.StepChange(-1)                       // to x, still in Values
	application.followFocus()
	assert.Equal(t, "Values · 1/2 checked", grouper.title.Label, "kept while in the group")

	application.view.ToggleCurrent()   // unchecks x
	application.view.FocusChange(1, 0) // as a click on lib/b.go's change
	application.followFocus()
	assert.Equal(t, "Ungrouped · 0/1 checked", grouper.title.Label, "out of it: the group holding it")
}

// crossAnswer groups against file order: lib/b.go's change, then a.go's
// first, then a.go's second alone.
const crossAnswer = `{"groups": [
  {"title": "Mixed", "changes": ["c3", "c1"]},
  {"title": "Other", "changes": ["c2"]}
]}`

func TestSteppingInAGroup(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, crossAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper
	view := application.view
	focus := func() string {
		return fmt.Sprintf("%s#%d", view.File().Diff.Path(), view.Current())
	}

	application.pickGroupRow(grouper.rows[0].(*groupRow))
	assert.Equal(t, "lib/b.go#0", focus(), "the group's first change, in its order")
	view.StepChange(1)
	assert.Equal(t, "a.go#0", focus(), "n: the next in the group, not in the file")
	view.StepChange(1)
	assert.Equal(t, "lib/b.go#0", focus(), "round within the group")
	view.StepChange(-1)
	assert.Equal(t, "a.go#0", focus())

	view.ToggleCurrent()
	assert.Equal(t, "lib/b.go#0", focus(), "Space: the next unchecked in the group")
	view.ToggleCurrent()
	assert.Equal(t, "a.go#1", focus(), "the group done: on to the next")
	assert.Equal(t, "Other", grouper.selected.Group.Title)
	assert.Equal(t, "Mixed done · on to Other", view.Notices.Notice())
	assert.Equal(t, grouper.rows[1], application.list.SelectedEntry())

	view.ReviewAndNext()
	assert.Equal(t, "a.go#1", focus(), "nothing left: it stays")
	assert.Equal(t, "Other done · every change is checked", view.Notices.Notice())

	application.showByGroup(false)
	view.StepChange(-1)
	assert.Equal(t, "a.go#0", focus(), "by file: in file order")
}

func TestSteppingInAGroupOfGroups(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper
	view := application.view

	application.pickGroupRow(grouper.rows[0].(*groupRow)) // Values: x, y
	view.ToggleCurrent()
	assert.Equal(t, "Values", grouper.selected.Group.Title, "y is in Values too")
	assert.Equal(t, 1, view.Current())
	view.ToggleCurrent()
	assert.Equal(t, "Ungrouped", grouper.selected.Group.Title, "on to the next group at the top")
	assert.Equal(t, "lib/b.go", view.File().Diff.Path())
}

func TestGroupMarksAndFlags(t *testing.T) {
	folder := t.TempDir()
	answer := `{"groups": [
  {"title": "Values", "changes": ["c1"]},
  {"title": "Tidy-ups", "mechanical": true, "changes": ["c2", "c3"]}
]}`
	application := groupsApp(t, folder, fakeAgent(t, folder, answer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper
	reviewed := application.view.Review()

	assert.Equal(t, "[ ] 0/2       Tidy-ups · 2 not mechanical!", rowLabels(application)[1], "a value change and a new function are not mechanical")
	assert.Equal(t, codeview.GroupMark{}, application.groupMark(reviewed.Files[0], 0), "no group selected: no marks")

	application.pickGroupRow(grouper.rows[0].(*groupRow))
	assert.Equal(t, codeview.GroupMark{Colour: application.theme.Groups[0]}, application.groupMark(reviewed.Files[0], 0))
	assert.Equal(t, codeview.GroupMark{Outside: true}, application.groupMark(reviewed.Files[1], 0))

	application.pickGroupRow(grouper.rows[1].(*groupRow))
	assert.Equal(t, "Tidy-ups · 0/2 checked · mechanical, the AI says · 2 changes here are not mechanical", grouper.title.Label)
	assert.Equal(t, codeview.GroupMark{Colour: application.theme.Flagged}, application.groupMark(reviewed.Files[0], 1))

	application.showByGroup(false)
	assert.Equal(t, codeview.GroupMark{}, application.groupMark(reviewed.Files[0], 0), "by file: no marks")
}

func TestApprovingAGroup(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, crossAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper
	reviewed := application.view.Review()

	application.pickGroupRow(grouper.rows[0].(*groupRow)) // Mixed: b.go's change, a.go's first
	assert.Contains(t, actionNames(application), "Approve this group")
	application.toggleApproveGroup()
	assert.Equal(t, []bool{true, false}, reviewed.Files[0].Checked)
	assert.Equal(t, []bool{true}, reviewed.Files[1].Checked)
	assert.Equal(t, "Approved Mixed: 2 changes checked", application.notices.Notice())
	assert.Equal(t, "[x] 2/2       Mixed", rowLabels(application)[0])
	assert.Contains(t, actionNames(application), "Unapprove this group")

	application.toggleApproveGroup()
	assert.Equal(t, []bool{false, false}, reviewed.Files[0].Checked, "unapproved: all unchecked")
	assert.Equal(t, "[ ] 0/2       Mixed", rowLabels(application)[0])
}

func TestAskingAboutAGroup(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	application.pickGroupRow(application.grouper.rows[0].(*groupRow))

	target, ok := application.groupTarget()
	require.True(t, ok)
	assert.Equal(t, "the group Values", target.about)
	prompt := ask.FirstPrompt(target.context, application.settings.AI.Explain.Group)
	assert.Contains(t, prompt, `The question is about the group of changes "Values" (2 changes, grouped by what they do).`)
	assert.Contains(t, prompt, "a claim to check against the code: Raises x and y.")
	assert.Contains(t, prompt, "+var x = 2")
	assert.Contains(t, prompt, "+var y = 2")
	assert.Contains(t, prompt, "Say whether the summary matches the code")
	assert.Contains(t, actionNames(application), "Explain this group")
	assert.Contains(t, actionNames(application), "Ask about this group…")
}

func actionNames(application *app) []string {
	var names []string
	for _, action := range application.actions() {
		names = append(names, action.Name)
	}
	return names
}

// deepAnswer nests three levels: All › Values › x and y, and All › B.
const deepAnswer = `{"groups": [{"title": "All", "groups": [
  {"title": "Values", "groups": [
    {"title": "x", "changes": ["c1"]},
    {"title": "y", "changes": ["c2"]}]},
  {"title": "B", "changes": ["c3"]}]}]}`

// rowTitles are the group rows' titles, indented, with any arrow.
func rowTitles(application *app) []string {
	var titles []string
	for _, label := range rowLabels(application) {
		titles = append(titles, strings.TrimRight(label[12:], " "))
	}
	return titles
}

func TestZoomingGroups(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, deepAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper
	view := application.view

	assert.Equal(t, []string{"▼ All", "  ▼ Values", "      x", "      y", "    B"}, rowTitles(application), "every level at first")
	assert.Equal(t, "Level 3 of 3 · - +", grouper.zoom.Label)

	application.pickGroupRow(grouper.rows[2].(*groupRow)) // x
	application.zoomGroups(-1)
	assert.Equal(t, []string{"▼ All", "    Values", "    B"}, rowTitles(application), "x and y folded into Values")
	assert.Equal(t, "Level 2 of 3 · - +", grouper.zoom.Label)
	assert.Equal(t, "All › Values · 0/2 checked", grouper.title.Label, "the selection: the group x folds into")
	assert.Equal(t, grouper.rows[1], application.list.SelectedEntry())

	view.ToggleCurrent()
	assert.Equal(t, "a.go#1", fmt.Sprintf("%s#%d", view.File().Diff.Path(), view.Current()), "stepping keeps to Values: on to y")
	view.ToggleCurrent()
	assert.Equal(t, "B", grouper.selected.Group.Title, "Values done: on to B, at the level shown")

	application.zoomGroups(-1)
	assert.Equal(t, []string{"  All"}, rowTitles(application))
	assert.Equal(t, "All", grouper.selected.Group.Title)
	application.zoomGroups(-1)
	assert.Equal(t, "The broadest groups already", view.Notices.Notice())

	application.zoomGroups(1)
	assert.Equal(t, "B", grouper.selected.Group.Title, "finer: the group holding the change in focus")
	application.zoomGroups(1)
	application.zoomGroups(1)
	assert.Equal(t, "The finest groups already", view.Notices.Notice())
}

func TestZoomingFollowsTheFocus(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, deepAnswer))
	application.startGrouping()
	waitForGroups(t, application)
	grouper := application.grouper

	application.pickGroupRow(grouper.rows[2].(*groupRow)) // x
	application.zoomGroups(-1)
	application.zoomGroups(-1)
	application.zoomGroups(1)
	application.view.FocusChange(1, 0) // B's change, as a click
	application.followFocus()
	assert.Equal(t, "B", grouper.selected.Group.Title)

	application.groupsKeyPressed(false) // to the files
	application.zoomGroups(-1)
	assert.True(t, grouper.byGroup, "zooming lists the groups")
	assert.Equal(t, 1, grouper.level)
}

// sequenceAgent answers its nth prompt with answers[n-1], keeping the
// prompt in folder/prompt<n>.txt.
func sequenceAgent(t *testing.T, folder string, answers ...string) ask.Agent {
	t.Helper()
	for index, answer := range answers {
		require.NoError(t, os.WriteFile(filepath.Join(folder, fmt.Sprintf("answer%d.txt", index+1)), []byte(answer), 0o644))
	}
	script := `cd '` + folder + `' && n=$(( $(cat count 2>/dev/null || echo 0) + 1 )) && echo $n > count && cat > prompt$n.txt && cat answer$n.txt`
	return ask.Agent{Name: "fake", Arguments: func(string) []string { return []string{"sh", "-c", script} }}
}

func TestGroupingInBatches(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, sequenceAgent(t, folder,
		`{"files": {"a.go": "Raises x and y."}}`,
		`{"files": {"lib/b.go": "Adds B."}}`,
		`{"groups": [{"title": "Values", "changes": ["c1", "c2"]}, {"title": "B", "changes": ["c3"]}]}`,
	))
	application.settings.AI.Groups.MaxPrompt = 1 // a file a batch
	application.startGrouping()
	assert.Contains(t, application.groupStatus(), "describing files, 1 of 2")
	waitForGroups(t, application)

	assert.Equal(t, "Grouped by fake", application.groupStatus())
	assert.Equal(t, []string{"[ ] 0/2       Values", "[ ] 0/1       B"}, rowLabels(application))
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(folder, name))
		require.NoError(t, err)
		return string(data)
	}
	assert.Contains(t, read("prompt1.txt"), "## a.go (changed)")
	assert.NotContains(t, read("prompt1.txt"), "lib/b.go")
	assert.Contains(t, read("prompt2.txt"), "## lib/b.go (changed)")
	last := read("prompt3.txt")
	assert.Contains(t, last, "- a.go (changed)\n  Raises x and y.\n- lib/b.go (changed)\n  Adds B.\n")
	assert.NotContains(t, last, "+var x = 2", "grouped from the descriptions, without diffs")
}

func TestGroupingInBatchesFails(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, sequenceAgent(t, folder, `{"files": {"a.go": "Raises x and y."}}`, "Sorry, I can't."))
	application.settings.AI.Groups.MaxPrompt = 1
	application.startGrouping()
	waitForGroups(t, application)
	assert.Equal(t, "Grouping failed describing files, 2 of 2: the answer holds no JSON", application.groupStatus())
	assert.Equal(t, "", application.grouper.set.Agent, "the groups on show are kept")
}

func TestGroupingBlocksTheWindow(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.startGrouping()
	assert.Equal(t, "Grouping the changes with fake", application.window.BlockedMessage(), "the window waits")
	detail := application.window.ShownBlock().Options.Detail
	require.NotNil(t, detail)
	assert.Equal(t, "Thinking\nEnter keeps reviewing while it works · Escape stops it", detail())
	waitForGroups(t, application)
	application.pollGroups()
	assert.Equal(t, "", application.window.BlockedMessage(), "done: the window back")
	assert.Equal(t, "Grouped by fake · 1 change placed in Ungrouped", application.groupStatus())
}

func TestGroupingSetAside(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, sequenceAgent(t, folder, `{"files": {"a.go": "Raises."}}`, `{"files": {"lib/b.go": "Adds B."}}`, groupsAnswer))
	application.settings.AI.Groups.MaxPrompt = 1
	application.startGrouping()
	assert.Equal(t, "Describing files, 1 of 2 · thinking", strings.Split(application.window.ShownBlock().Options.Detail(), "\n")[0])

	application.window.AsideBlock() // Enter
	assert.Equal(t, "", application.window.BlockedMessage())
	assert.True(t, application.grouper.running, "it goes on behind")
	assert.Contains(t, application.groupStatus(), "Grouping…", "the line above the list says how far")
	waitForGroups(t, application)
	assert.Equal(t, "", application.window.BlockedMessage(), "and the window isn't blocked when it ends")
}

func TestGroupingStoppedFromTheModal(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, ask.Agent{Name: "slow", Arguments: func(string) []string { return []string{"sh", "-c", "sleep 5"} }})
	application.startGrouping()
	require.NotNil(t, application.window.ShownBlock().Options.Cancel)
	application.window.CancelBlock() // Escape
	assert.Empty(t, application.window.BlockedMessage())
	assert.False(t, application.grouper.running)
	assert.Equal(t, "Grouping stopped", application.groupStatus())
}
