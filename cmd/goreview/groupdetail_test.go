package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/detail"
)

// detailFields are a detail's fields by section, each as "label: value",
// a link's kind and ID after it.
func detailFields(shown detail.Detail) map[string][]string {
	fields := map[string][]string{}
	for _, section := range shown.Sections {
		for _, field := range section.Fields {
			text := field.Label + ": " + field.Value
			if field.Link != nil {
				text += " → " + field.Link.Kind + " " + field.Link.ID
			}
			fields[section.Name] = append(fields[section.Name], text)
		}
	}
	return fields
}

func TestGroupDetailByFolder(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	shown := application.groupDetail(application.grouper.nodes[0])

	assert.Equal(t, "(top folder)", shown.Title)
	fields := detailFields(shown)
	assert.Equal(t, []string{"Summary: None: groups by folder have no summary. Shift+G groups by what the changes do."}, fields[""])
	assert.Equal(t, []string{"Changes: 2", "Lines: +2 -2", "Checked: 0/2", "Files: 1"}, fields["Counts"])
	assert.Equal(t, []string{
		"Go to: Select the group in the list, at its first change not checked → go to group 0",
		"Explain: Ask the AI to explain the group, and whether its summary matches the code → explain group 0",
		"Ask about it: Ask the AI your own question about the group → ask about group 0",
	}, fields["Actions"])
	assert.Equal(t, []string{": a.go · 2 changes · +2 -2 · 0/2 checked → group 0.0"}, fields["Groups in it"])
	assert.Empty(t, fields["Part of"], "a top-level group is part of none")
}

func TestGroupDetailByTheAgent(t *testing.T) {
	folder := t.TempDir()
	application := groupsApp(t, folder, fakeAgent(t, folder, groupsAnswer))
	application.startGrouping()
	waitForGroups(t, application)

	values := application.grouper.nodes[0]
	assert.Equal(t, []string{"Summary: Raises x and y."}, detailFields(application.groupDetail(values))[""])
	shown := application.groupDetail(values.Children[1])
	assert.Equal(t, "Values › y", shown.Title)
	assert.Equal(t, []string{": Values · 2 changes · +2 -2 · 0/2 checked → group 0"}, detailFields(shown)["Part of"])
	assert.Equal(t, "Summary: None: the changes no group holds.", detailFields(application.groupDetail(application.grouper.nodes[1]))[""][0])
}

func TestGroupDetailWithoutAnAgent(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.asker.agentErr = assert.AnError
	fields := detailFields(application.groupDetail(application.grouper.nodes[0]))
	assert.Len(t, fields["Actions"], 1, "only going: no AI to ask")
}

func TestGroupIDs(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	tests := []struct {
		id   string
		want string
	}{
		{"0", "(top folder)"},
		{"1", "lib/"},
		{"1.0", "lib/ › b.go"},
	}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			node := application.groupByID(test.id)
			require.NotNil(t, node)
			assert.Equal(t, test.want, groupPath(node))
			assert.Equal(t, test.id, application.groupID(node))
		})
	}
	for _, gone := range []string{"2", "1.1", "x", "", "0.0.0"} {
		assert.Nil(t, application.groupByID(gone), gone)
	}
}

func TestGroupDetailFromTheOverview(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.openGroupOverview()
	overview := application.overview
	info := overview.titleWidth(application.grouper.nodes) + overviewChanges + overviewLines + overviewChecked + 2

	application.clickOverviewRow(overview.rows[1].(*overviewRow), info)
	require.True(t, application.details.IsOpen(), "a click on (i) shows the summary")
	assert.Equal(t, "lib/", application.details.Title())
	assert.Equal(t, []string{"► (top folder)", "► lib/"}, overviewTitles(application), "and folds nothing")

	application.openDetailLink(detail.Link{Kind: linkGroup, ID: "1.0"})
	assert.Equal(t, 2, application.details.Depth(), "a group in it opens on top")
	assert.Equal(t, "lib/ › b.go", application.details.Title())
	application.details.Close()
	assert.Equal(t, "lib/", application.details.Title(), "closing goes back one")

	application.openDetailLink(detail.Link{Kind: linkGoToGroup, ID: "1.0"})
	assert.False(t, application.details.IsOpen(), "going closes the details")
	assert.False(t, application.groupOverviewOpen(), "and the overview")
	assert.Equal(t, "lib/ › b.go", groupPath(application.grouper.selected))
}

func TestGroupDetailAsks(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.openGroupOverview()
	application.showGroupDetail(application.grouper.nodes[1])

	application.openDetailLink(detail.Link{Kind: linkAskGroup, ID: "1"})
	assert.False(t, application.details.IsOpen())
	assert.True(t, application.asker.open, "the question opens beside the code")
	assert.Equal(t, "the group lib/", application.asker.target.about)
}

func TestGroupDetailLinkToAGroupGone(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.showGroupDetail(application.grouper.nodes[0])
	application.openDetailLink(detail.Link{Kind: linkGoToGroup, ID: "7"})
	assert.True(t, application.details.IsOpen(), "nothing to go to: it stays")
	assert.Contains(t, application.notices.Notice(), "That group is gone")
}
