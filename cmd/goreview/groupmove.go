package main

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/coreframe/palette"
	"github.com/wolfgarnet/goreview/groups"
	"github.com/wolfgarnet/goreview/review"
)

// canMoveChanges says whether changes can be moved between groups: only
// between groups the AI made. Groups by folder are the folders, made
// again on every load.
func (app *app) canMoveChanges() bool {
	return app.grouper != nil && app.grouper.set.Agent != ""
}

// startMoveToGroup asks in the command line for the group to move a
// change to: the groups that hold changes, by path, or a new one by the
// name typed.
func (app *app) startMoveToGroup(file *review.File, index int) {
	grouper := app.grouper
	if !app.canMoveChanges() {
		app.notices.Notify("Groups by folder follow the files · Shift+G groups by what changes do, and then changes can move")
		return
	}
	if file == nil || index < 0 || index >= len(file.Changes) {
		app.notices.Notify("No change in focus to move")
		return
	}
	change := groups.Change{File: file, Index: index}
	owner := grouper.owner[change]
	from := "no group"
	if owner != nil {
		from = groupPath(owner)
	}
	app.openCommandPicker(&commandPick{
		heading: fmt.Sprintf("Move %s:%d from %s to…", file.Diff.Path(), app.changeLine(file, index), from),
		entries: func(typed string) []*commandEntry { return app.moveEntries(change, owner, typed) },
	})
}

// changeLine is the line a change starts at in the new file, or the old
// for one that only removes.
func (app *app) changeLine(file *review.File, index int) int {
	oldSide, newSide := file.Diff.Sides()
	first := file.Changes[index].First
	for line := first; line <= file.Changes[index].Last; line++ {
		if at := newSide.Index[line]; at >= 0 {
			return at + 1
		}
	}
	if at := oldSide.Index[first]; at >= 0 {
		return at + 1
	}
	return 0
}

// moveEntries are the groups a change can move to that match typed, best
// first, and a new group by the name typed when no group has it.
func (app *app) moveEntries(change groups.Change, owner *groups.Node, typed string) []*commandEntry {
	type scored struct {
		entry *commandEntry
		score int
	}
	var found []scored
	taken := map[string]bool{}
	ungrouped := false
	var walk func(nodes []*groups.Node)
	walk = func(nodes []*groups.Node) {
		for _, node := range nodes {
			taken[strings.ToLower(node.Group.Title)] = true
			ungrouped = ungrouped || node.Group.Title == groups.UngroupedTitle
			walk(node.Children)
			if len(node.Children) > 0 || node == owner {
				continue // a group of groups takes no change
			}
			path := groupPath(node)
			score, positions, ok := palette.Match(typed, path)
			if !ok {
				continue
			}
			target := node.Group
			found = append(found, scored{score: score, entry: &commandEntry{
				section: sectionGroups, label: path, positions: positions, hint: plural(len(node.Changes), "change"),
				run: func() { app.moveChange(change, target) },
			}})
		}
	}
	walk(app.grouper.nodes)
	if !ungrouped && owner != nil {
		// No change is ungrouped now: Ungrouped is offered all the same.
		if score, positions, ok := palette.Match(typed, groups.UngroupedTitle); ok {
			found = append(found, scored{score: score, entry: &commandEntry{
				section: sectionGroups, label: groups.UngroupedTitle, positions: positions, hint: "no group",
				run: func() { app.moveChange(change, &groups.Group{Title: groups.UngroupedTitle}) },
			}})
		}
	}
	if typed != "" {
		sortScored(found, func(index int) int { return found[index].score })
	}
	var entries []*commandEntry
	for _, one := range found {
		entries = append(entries, one.entry)
	}
	if title := strings.TrimSpace(typed); title != "" && !taken[strings.ToLower(title)] {
		entries = append(entries, &commandEntry{
			section: sectionGroups, label: "New group: " + title, hint: "at the top",
			run: func() { app.moveChange(change, &groups.Group{Title: title}) },
		})
	}
	return entries
}

// moveChange puts a change in target, saves the groups, and shows the
// change in its new place, still in focus: in the group view its group
// is selected. What was folded stays folded.
func (app *app) moveChange(change groups.Change, target *groups.Group) {
	grouper := app.grouper
	reviewed := app.view.Review()
	ref := groups.Ref{Path: change.File.Diff.Path(), ID: change.File.Changes[change.Index].ID}
	grouper.set.Move(ref, target)
	saved := ""
	if path := app.groupsPath(); path != "" {
		if err := groups.Write(path, grouper.set); err != nil {
			saved = " · not saved: " + err.Error()
		}
	}
	closed, unfolded, level := grouper.closed, grouper.unfolded, grouper.level
	app.useNodes(groups.Place(grouper.set, reviewed), reviewed)
	grouper.closed, grouper.unfolded = closed, unfolded
	grouper.level = min(level, deepestGroup(grouper.nodes))
	owner := grouper.owner[change]
	if grouper.byGroup && owner != nil {
		shown := app.shownOwner(change)
		for at := shown.Parent; at != nil; at = at.Parent {
			delete(grouper.closed, at.Group)
		}
		grouper.selected, grouper.focus = shown, change
		app.setGroupRows()
		app.showGroupHeader()
	}
	app.refreshToggle()
	if owner != nil {
		app.notices.Notify("Moved to " + groupPath(owner) + saved)
	}
}

// movedByHand are the changes the reviewer moved, by their Ref.
func (app *app) movedByHand() map[groups.Ref]bool {
	moved := map[groups.Ref]bool{}
	for _, ref := range app.grouper.set.Moved {
		moved[ref] = true
	}
	return moved
}
