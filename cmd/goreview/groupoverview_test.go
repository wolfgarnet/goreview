package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/groups"
)

// overviewLabels are the overview's rows as text.
func overviewLabels(application *app) []string {
	overview := application.overview
	var labels []string
	for _, row := range overview.rows {
		labels = append(labels, overviewLabel(row.(*overviewRow), overview.titleWidth(application.grouper.nodes), plain))
	}
	return labels
}

// overviewTitles are the overview's rows' titles, indented, with any
// arrow.
func overviewTitles(application *app) []string {
	var titles []string
	for _, label := range overviewLabels(application) {
		titles = append(titles, strings.TrimRight(label[:len(label)-overviewChanges-overviewLines-overviewChecked-overviewInfo], " "))
	}
	return titles
}

func TestGroupOverview(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	assert.Contains(t, actionNames(application), "Overview of the groups")

	application.openGroupOverview()
	require.True(t, application.groupOverviewOpen())
	assert.Equal(t, []string{
		"► (top folder)              2           +2 -2       0/2  (i)",
		"► lib/                      1           +1 -0       0/1  (i)",
	}, overviewLabels(application), "the top-level groups only")
	heading := overviewHeading(application.overview.titleWidth(application.grouper.nodes))
	assert.Equal(t, "Group                 Changes           Lines   Checked     ", heading)
	assert.Equal(t, utf8.RuneCountInString(heading), utf8.RuneCountInString(overviewLabels(application)[0]), "the heading lines up with the rows")
	assert.Equal(t, "2 groups · 3 changes · +3 -2 lines · 0/3 checked", overviewTotals(application.grouper.nodes))

	application.selectOverviewRow(5)
	assert.Equal(t, 0, application.overview.selected, "no row there")
	application.selectOverviewRow(1)
	assert.Equal(t, 1, application.overview.selected)

	application.openGroupOverview()
	assert.False(t, application.groupOverviewOpen(), "o again closes it")
}

func TestGroupOverviewOpensOnTheGroupSelected(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.showByGroup(true)
	application.selectGroup(application.grouper.rows[3].(*groupRow).node) // lib/ › b.go

	application.openGroupOverview()
	assert.Equal(t, []string{"► (top folder)", "▼ lib/", "    b.go"}, overviewTitles(application), "the groups around it folded out")
	assert.Equal(t, 2, application.overview.selected, "on b.go")
}

func TestGroupOverviewCounts(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	reviewed := application.view.Review()
	require.NoError(t, reviewed.SetChecked(reviewed.Files[0], 1, true))

	application.openGroupOverview()
	assert.Equal(t, "► (top folder)              2           +2 -2       1/2  (i)", overviewLabels(application)[0])
	assert.Equal(t, "2 groups · 3 changes · +3 -2 lines · 1/3 checked", overviewTotals(application.grouper.nodes))
}

func TestOverviewLabel(t *testing.T) {
	tests := []struct {
		name    string
		group   *groups.Group
		flagged int
		width   int
		want    string
	}{
		{"plain", &groups.Group{Title: "Saving"}, 0, 20, "  Saving                    0           +0 -0       0/0  (i)"},
		{"mechanical", &groups.Group{Title: "Renames", Mechanical: true}, 0, 24, "  Renames · mechanical          0           +0 -0       0/0  (i)"},
		{"flagged", &groups.Group{Title: "Moves"}, 2, 30, "  Moves · 2 not mechanical!           0           +0 -0       0/0  (i)"},
		{"cut", &groups.Group{Title: "A title far too long to fit"}, 0, 20, "  A title far too l…        0           +0 -0       0/0  (i)"},
		{"cut before the notes", &groups.Group{Title: "Moves of the code and more", Mechanical: true}, 0, 30, "  Moves of the c… · mechanical        0           +0 -0       0/0  (i)"},
		{"too narrow for the notes", &groups.Group{Title: "Moves of the code", Mechanical: true}, 3, 20, "  Moves of the code…        0           +0 -0       0/0  (i)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			row := &overviewRow{node: &groups.Node{Group: test.group, Depth: 1}, flagged: test.flagged}
			assert.Equal(t, test.want, overviewLabel(row, test.width, plain))
		})
	}
	missing, err := fonts.Missing(overviewLabel(&overviewRow{node: &groups.Node{Group: &groups.Group{Title: "A title far too long to fit"}, Depth: 1}}, overviewMinTitle, plain) + overviewTotals(nil))
	require.NoError(t, err)
	assert.Empty(t, missing, "Go Mono draws every character")
}

// manyGroupsDiff has a one-line change in each of count files.
func manyGroupsDiff(count int) string {
	var builder strings.Builder
	for index := 1; index <= count; index++ {
		fmt.Fprintf(&builder, "diff --git a/f%[1]d.go b/f%[1]d.go\n--- a/f%[1]d.go\n+++ b/f%[1]d.go\n@@ -1,2 +1,2 @@\n package f\n-var v = 1\n+var v = 2\n", index)
	}
	return builder.String()
}

// manyGroupsAnswer puts each of count changes in a group of its own.
func manyGroupsAnswer(count int) string {
	var written []string
	for index := 1; index <= count; index++ {
		written = append(written, fmt.Sprintf(`{"title": "G%d", "changes": ["c%d"]}`, index, index))
	}
	return `{"groups": [` + strings.Join(written, ", ") + `]}`
}

func TestGroupOverviewOpensAfterGrouping(t *testing.T) {
	tests := []struct {
		name  string
		count int
		opens bool
	}{
		{"few groups fit the list", overviewFrom, false},
		{"many groups", overviewFrom + 1, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			folder := t.TempDir()
			agent := fakeAgent(t, folder, manyGroupsAnswer(test.count))
			application := groupsAppOn(t, folder, agent, manyGroupsDiff(test.count))
			application.groupsKeyPressed(true)
			waitForGroups(t, application)
			require.Len(t, application.grouper.nodes, test.count)
			assert.Equal(t, test.opens, application.groupOverviewOpen())
		})
	}
}

func TestGroupOverviewFolds(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.openGroupOverview()
	overview := application.overview

	application.foldOverview(1)
	assert.Equal(t, []string{"▼ (top folder)", "    a.go", "► lib/"}, overviewTitles(application), "→ folds out")
	assert.Equal(t, "    a.go                    2           +2 -2       0/2  (i)", overviewLabels(application)[1], "the same columns")
	assert.Equal(t, 0, overview.selected)
	application.foldOverview(1)
	assert.Equal(t, 1, overview.selected, "→ again goes into it")
	application.foldOverview(1)
	assert.Equal(t, 1, overview.selected, "a group of changes folds out no further")
	application.foldOverview(-1)
	assert.Equal(t, 0, overview.selected, "← goes to the group around it")
	application.foldOverview(-1)
	assert.Equal(t, []string{"► (top folder)", "► lib/"}, overviewTitles(application), "← again folds in")

	application.selectOverviewRow(1)
	application.clickOverviewRow(overview.rows[1].(*overviewRow), 0)
	assert.Equal(t, []string{"► (top folder)", "▼ lib/", "    b.go"}, overviewTitles(application), "a click folds out")
	assert.Equal(t, 1, overview.selected, "on the group clicked")

	application.closeGroupOverview()
	application.openGroupOverview()
	assert.Equal(t, []string{"► (top folder)", "▼ lib/", "    b.go"}, overviewTitles(application), "kept from one opening to the next")
}

func TestGroupOverviewGoesToAGroup(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	grouper := application.grouper
	application.showByGroup(true)
	application.zoomGroups(-1)
	require.Equal(t, 1, grouper.level)
	application.showByGroup(false)

	application.openGroupOverview()
	application.foldOverview(1)
	application.foldOverview(1) // on a.go
	application.view.Review().Files[0].Checked[0] = true
	node := application.selectedOverviewNode()
	application.goToOverviewGroup(node)

	assert.False(t, application.groupOverviewOpen(), "the overview closes")
	assert.True(t, grouper.byGroup, "the list shows groups")
	assert.Equal(t, 2, grouper.level, "as deep as the group")
	assert.Equal(t, node, grouper.selected)
	assert.Contains(t, rowTitles(application), "    a.go", "its row shows")
	assert.Equal(t, "a.go", application.view.File().Diff.Path())
	assert.Equal(t, 1, application.view.Current(), "its first change not checked")
}

func TestGroupOverviewDoubleClick(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.openGroupOverview()
	overview := application.overview
	lib := overview.rows[1].(*overviewRow)

	application.clickOverviewRow(lib, 0)
	assert.True(t, application.groupOverviewOpen(), "one click folds")
	application.clickOverviewRow(overview.rows[1].(*overviewRow), 0)
	assert.False(t, application.groupOverviewOpen(), "a second click soon after goes")
	assert.Equal(t, lib.node, application.grouper.selected)

	application.openGroupOverview()
	application.clickOverviewRow(application.overview.rows[0].(*overviewRow), 0)
	application.overview.clickedAt = application.overview.clickedAt.Add(-doubleClick)
	application.clickOverviewRow(application.overview.rows[0].(*overviewRow), 0)
	assert.True(t, application.groupOverviewOpen(), "clicks far apart only fold")
}
