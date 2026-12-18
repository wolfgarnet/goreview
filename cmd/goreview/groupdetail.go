package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/detail"

	"github.com/wolfgarnet/goreview/groups"
)

// The kinds of link a group's detail has.
const (
	linkGroup        = "group"
	linkGoToGroup    = "go to group"
	linkExplainGroup = "explain group"
	linkAskGroup     = "ask about group"
)

// newDetails makes the stack of detail modals, over every other modal.
func (app *app) newDetails(face *text.Face) {
	app.details = detail.New(app.kit)
	app.details.OnLink = app.openDetailLink
}

// showGroupDetail shows a group's summary and counts over the overview.
func (app *app) showGroupDetail(node *groups.Node) {
	app.details.Show(app.groupDetail(node))
}

// groupDetail is what a group's detail shows: the AI's summary, its
// counts, the groups in it and around it, and what can be done with it.
func (app *app) groupDetail(node *groups.Node) detail.Detail {
	added, removed := node.Lines()
	checked, total := node.Progress()
	files := map[string]bool{}
	for _, change := range node.All() {
		files[change.File.Diff.Path()] = true
	}
	about := []detail.Field{{Label: "Summary", Value: app.groupSummary(node)}}
	if mechanical(node) {
		claim := "Yes, the AI says"
		if !node.Group.Mechanical {
			claim += ", of the group around it"
		}
		if flagged := app.flaggedIn(node); flagged > 0 {
			claim += fmt.Sprintf(", but %s move, respace or rename nothing", plural(flagged, "change"))
		}
		about = append(about, detail.Field{Label: "Mechanical", Value: claim})
	}
	sections := []detail.Section{
		{Fields: about},
		{Name: "Counts", Fields: []detail.Field{
			{Label: "Changes", Value: strconv.Itoa(total)},
			{Label: "Lines", Value: fmt.Sprintf("+%d -%d", added, removed)},
			{Label: "Checked", Value: fmt.Sprintf("%d/%d", checked, total)},
			{Label: "Files", Value: strconv.Itoa(len(files))},
		}},
	}
	id := app.groupID(node)
	actions := []detail.Field{{Label: "Go to", Value: "Select the group in the list, at its first change not checked", Link: &detail.Link{Kind: linkGoToGroup, ID: id}}}
	if app.asker != nil && app.asker.agentErr == nil {
		actions = append(actions,
			detail.Field{Label: "Explain", Value: "Ask the AI to explain the group, and whether its summary matches the code", Link: &detail.Link{Kind: linkExplainGroup, ID: id}},
			detail.Field{Label: "Ask about it", Value: "Ask the AI your own question about the group", Link: &detail.Link{Kind: linkAskGroup, ID: id}},
		)
	}
	sections = append(sections, detail.Section{Name: "Actions", Fields: actions})
	if len(node.Children) > 0 {
		var inside []detail.Field
		for _, child := range node.Children {
			inside = append(inside, detail.Field{Value: groupLine(child), Link: &detail.Link{Kind: linkGroup, ID: app.groupID(child)}})
		}
		sections = append(sections, detail.Section{Name: "Groups in it", Fields: inside})
	}
	if node.Parent != nil {
		sections = append(sections, detail.Section{Name: "Part of", Fields: []detail.Field{
			{Value: groupLine(node.Parent), Link: &detail.Link{Kind: linkGroup, ID: app.groupID(node.Parent)}},
		}})
	}
	return detail.Detail{Title: groupPath(node), Sections: sections}
}

// groupSummary is the AI's summary of a group, or why there is none.
func (app *app) groupSummary(node *groups.Node) string {
	switch {
	case node.Group.Summary != "":
		return node.Group.Summary
	case app.grouper.set.Agent == "":
		return "None: groups by folder have no summary. Shift+G groups by what the changes do."
	case node.Group.Title == groups.UngroupedTitle:
		return "None: the changes no group holds."
	}
	return "None: the AI gave none."
}

// groupLine is a group in a line: its title and counts.
func groupLine(node *groups.Node) string {
	added, removed := node.Lines()
	checked, total := node.Progress()
	return fmt.Sprintf("%s · %s · +%d -%d · %d/%d checked", node.Group.Title, plural(total, "change"), added, removed, checked, total)
}

// groupID names a group placed on the review by where it is: the index of
// each group on the way to it, as "0.2.1". Titles may repeat; places
// don't.
func (app *app) groupID(node *groups.Node) string {
	var places []string
	for at := node; at != nil; at = at.Parent {
		siblings := app.grouper.nodes
		if at.Parent != nil {
			siblings = at.Parent.Children
		}
		places = append([]string{strconv.Itoa(slices.Index(siblings, at))}, places...)
	}
	return strings.Join(places, ".")
}

// groupByID is the group on show that id names, nil for none.
func (app *app) groupByID(id string) *groups.Node {
	nodes := app.grouper.nodes
	var found *groups.Node
	for _, place := range strings.Split(id, ".") {
		index, err := strconv.Atoi(place)
		if err != nil || index < 0 || index >= len(nodes) {
			return nil
		}
		found = nodes[index]
		nodes = found.Children
	}
	return found
}

// openDetailLink follows a link in a detail: a group opens its detail on
// top; going, explaining and asking close every modal and select the
// group first, so the answer is read beside its code.
func (app *app) openDetailLink(link detail.Link) {
	if strings.HasPrefix(link.Kind, linkActivity) {
		app.openActivityLink(link)
		return
	}
	node := app.groupByID(link.ID)
	if node == nil {
		app.notices.Notify("That group is gone: the groups changed")
		return
	}
	if link.Kind == linkGroup {
		app.showGroupDetail(node)
		return
	}
	app.details.CloseAll()
	app.goToOverviewGroup(node)
	switch link.Kind {
	case linkExplainGroup:
		app.explainGroup()
	case linkAskGroup:
		app.askAboutGroup()
	}
}
