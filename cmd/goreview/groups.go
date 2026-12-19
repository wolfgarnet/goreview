package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/groups"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/scope"
	"github.com/wolfgarnet/goreview/session"
)

// groupProgress is how many columns of a group's row its count takes,
// after the box, so titles line up.
const groupProgress = 8

// grouper shows the review's changes by group: the groups an agent made,
// else by folder, in the file list, and the selected group's summary above
// the code.
type grouper struct {
	// docs are the documents the grouping names for the agent to read
	// first, said on its progress screen.
	docs []ask.Doc
	// set is the groups in use; agent says an agent made them.
	set   groups.Set
	nodes []*groups.Node
	// byGroup lists groups instead of files.
	byGroup bool
	// level is the depth of groups shown: deeper ones fold into theirs.
	level  int
	closed map[*groups.Group]bool
	// unfolded are the groups folded out in the overview.
	unfolded map[*groups.Group]bool
	rows     []any
	// selected is the group whose summary shows, nil for none.
	selected *groups.Node
	// owner is the group holding each change directly.
	owner map[groups.Change]*groups.Node
	// focus is the change in focus when last looked at, so the selection
	// follows it only when it moves.
	focus groups.Change
	// checksPath locates saved groups; "" saves none.
	checksPath string
	// key is the review the groups are for.
	key string

	// The agent grouping, while running.
	running  bool
	cancel   context.CancelFunc
	events   <-chan ask.Event
	answer   strings.Builder
	final    string
	refs     []groups.Ref
	started  time.Time
	activity string
	failed   string
	// batches describe the files first when the review is too large for
	// one prompt; batch is the one running, len(batches) once grouping.
	batches      []groups.Batch
	batch        int
	descriptions map[string]string
	// status says how the groups were made, or what went wrong.
	status string
	// fresh counts changes the agent's groups don't name: new since they
	// were made, as after a push.
	fresh int
	// block is the window waiting for the grouping, until it ends or the
	// reviewer sets it aside; nil when it doesn't wait.
	block *pixframe.Block

	face   *text.Face
	toggle *widget.Container
	byFile *widget.Button
	byRows *widget.Button
	line   *widget.Text
	zoom   *widget.Text

	header  *widget.Container
	title   *widget.Text
	summary *widget.Text
	buttons *widget.Container
	approve *widget.Button
	shown   bool

	// flagged are the changes in groups the AI calls mechanical that are
	// not: they move, respace or rename nothing.
	flagged map[groups.Change]bool
	// marks are how the changes show for the selected group.
	marks map[groups.Change]codeview.GroupMark
}

// groupRow is a group as an entry of the file list.
type groupRow struct {
	node *groups.Node
	// closed hides the groups in it.
	closed bool
	// zoomed says its groups are folded into it by the level shown.
	zoomed bool
	// flagged counts its changes that are not mechanical, though a group
	// says they are.
	flagged int
}

func (app *app) newGrouper(face *text.Face, checksPath string) {
	theme := app.theme
	scale := app.scale
	grouper := &grouper{face: face, checksPath: checksPath, closed: map[*groups.Group]bool{}}
	app.grouper = grouper
	app.view.OnGroups = app.groupsKeyPressed
	app.view.Stepper = app.stepInGroup
	app.view.OnGroupMark = app.groupMark
	app.view.OnGroupZoom = app.zoomGroups
	app.view.OnGroupOverview = app.openGroupOverview

	grouper.byFile = app.newButton(face, "By file", "List the changed files. g switches between files and groups.", func() { app.showByGroup(false) })
	grouper.byRows = app.newButton(face, "By group", "List the changes in groups by what they do. g switches; Shift+G asks the AI to group them.", func() { app.showByGroup(true) })
	buttons := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(4 * scale)),
	)))
	grouper.zoom = widget.NewText(
		widget.TextOpts.Text("", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(6 * scale), Top: int(3 * scale)}),
	)
	overview := app.newButton(face, "Overview", "Every group at a glance: its changes, the lines they touch and how many are checked. o does the same.", app.openGroupOverview)
	buttons.AddChild(grouper.byFile, grouper.byRows, overview, grouper.zoom)
	grouper.line = widget.NewText(
		widget.TextOpts.Text("", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(2 * scale), Top: int(3 * scale)}),
	)
	grouper.toggle = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, nil),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(4*scale))),
		)),
	)
	grouper.toggle.AddChild(buttons)

	grouper.title = widget.NewText(widget.TextOpts.Text("", face, theme.Text))
	grouper.summary = widget.NewText(widget.TextOpts.Text("", face, theme.Dim))
	grouper.approve = app.newButton(face, "Approve group", "Check every change in the group, or uncheck them all once they are.", app.toggleApproveGroup)
	grouper.buttons = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(4*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Top: int(2 * scale)}),
	)))
	grouper.buttons.AddChild(grouper.approve,
		app.newButton(face, "Explain", "Ask the AI to explain the group as a whole, and whether its summary matches the code.", app.explainGroup),
		app.newButton(face, "Ask about it…", "Ask the AI your own question about the group.", app.askAboutGroup),
	)
	grouper.header = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.Raised)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, nil),
			widget.GridLayoutOpts.Spacing(0, int(3*scale)),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(12 * scale), Right: int(12 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		)),
	)
	app.refreshToggle()
}

// groupsPath is where the groups of the review on show are kept.
func (app *app) groupsPath() string {
	if app.grouper.checksPath == "" {
		return ""
	}
	return groups.Path(app.grouper.checksPath, app.grouper.key)
}

// groupsKey names the review on show: its diff arguments, the commit
// picked included. Groups are kept by it, so they outlast a new push;
// changes new since go to Ungrouped.
func (app *app) groupsKey() string {
	if app.loader == nil {
		return ""
	}
	arguments := app.loader.Arguments
	if len(app.loader.Selected) > 0 {
		arguments = app.loader.Selected
	}
	return strings.Join(arguments, "\x00")
}

// placeGroups puts the groups on a freshly loaded review: those saved for
// it, else by folder, made again so new files land in their folders. A
// grouping under way for another review is stopped.
func (app *app) placeGroups(reviewed *review.Review) {
	grouper := app.grouper
	if grouper == nil {
		return
	}
	if key := app.groupsKey(); key != grouper.key || grouper.set.Agent == "" {
		if grouper.running && key != grouper.key {
			app.stopGrouping()
		}
		if key != grouper.key {
			grouper.level = 0 // other groups: all their levels
		}
		grouper.key = key
		grouper.set, grouper.status = groups.ByFolder(reviewed), ""
		if path := app.groupsPath(); path != "" {
			saved, ok, err := groups.Read(path)
			switch {
			case err != nil:
				grouper.status = err.Error()
			case ok:
				grouper.set = saved
			}
		}
	}
	grouper.fresh = 0
	if grouper.set.Agent != "" {
		grouper.fresh = groups.Unplaced(grouper.set, reviewed)
	}
	app.useNodes(groups.Place(grouper.set, reviewed), reviewed)
	app.refreshToggle()
}

// useNodes puts groups placed on the review on show, none selected.
func (app *app) useNodes(nodes []*groups.Node, reviewed *review.Review) {
	grouper := app.grouper
	grouper.nodes = nodes
	grouper.owner = map[groups.Change]*groups.Node{}
	var own func(nodes []*groups.Node)
	own = func(nodes []*groups.Node) {
		for _, node := range nodes {
			for _, change := range node.Changes {
				grouper.owner[change] = node
			}
			own(node.Children)
		}
	}
	own(nodes)
	grouper.flagged = map[groups.Change]bool{}
	mechanics := groups.NewMechanics(reviewed)
	for change, owner := range grouper.owner {
		if mechanical(owner) && !mechanics.Mechanical(change) {
			grouper.flagged[change] = true
		}
	}
	grouper.closed = map[*groups.Group]bool{}
	grouper.unfolded = map[*groups.Group]bool{}
	if deepest := deepestGroup(nodes); grouper.level == 0 || grouper.level > deepest {
		grouper.level = deepest
	}
	grouper.selected, grouper.focus = nil, groups.Change{}
	app.hideGroupHeader()
	if grouper.byGroup {
		app.setGroupRows()
	}
}

// followFocus selects the group holding the change in focus once it moves
// out of the selected group, as Space or n may take it: the list and the
// summary follow, as the file list follows the file.
func (app *app) followFocus() {
	grouper := app.grouper
	if !grouper.byGroup || grouper.selected == nil {
		return
	}
	focus := groups.Change{File: app.view.File(), Index: app.view.Current()}
	if focus == grouper.focus || focus.File == nil || focus.Index < 0 {
		return
	}
	grouper.focus = focus
	owner := app.shownOwner(focus)
	if owner == nil {
		return
	}
	for at := owner; at != nil; at = at.Parent {
		if at == grouper.selected {
			return // still in it
		}
	}
	grouper.selected = owner
	for at := owner.Parent; at != nil; at = at.Parent {
		delete(grouper.closed, at.Group) // so its row shows
	}
	app.setGroupRows()
	app.showGroupHeader()
}

// showByGroup lists the groups, or the files.
func (app *app) showByGroup(byGroup bool) {
	grouper := app.grouper
	if grouper.byGroup == byGroup {
		return
	}
	grouper.byGroup = byGroup
	if byGroup {
		app.setGroupRows()
	} else {
		grouper.selected = nil
		app.hideGroupHeader()
		app.showFiles()
		app.selectShownFile()
	}
	app.refreshToggle()
}

// groupsKeyPressed is g, groups or files as the list doesn't show now, or
// with regroup, Shift+G, grouping by the agent.
func (app *app) groupsKeyPressed(regroup bool) {
	if regroup {
		app.startGrouping()
		return
	}
	app.showByGroup(!app.grouper.byGroup)
}

// setGroupRows lists the groups that show: those under a closed group
// don't.
func (app *app) setGroupRows() {
	grouper := app.grouper
	grouper.rows = nil
	var add func(nodes []*groups.Node)
	add = func(nodes []*groups.Node) {
		for _, node := range nodes {
			zoomed := node.Depth >= grouper.level
			grouper.rows = append(grouper.rows, &groupRow{node: node, closed: grouper.closed[node.Group], zoomed: zoomed, flagged: app.flaggedIn(node)})
			if !grouper.closed[node.Group] && !zoomed {
				add(node.Children)
			}
		}
	}
	add(grouper.nodes)
	app.list.SetEntries(grouper.rows)
	for _, row := range grouper.rows {
		if row.(*groupRow).node == grouper.selected {
			app.following = true
			app.list.SetSelectedEntry(row)
			app.following = false
		}
	}
}

// groupLabel is a group's row: its box and count, like a file's, then the
// title, indented by depth, with an arrow when it holds groups.
func groupLabel(row *groupRow, mark func(text string) string) string {
	node := row.node
	checked, total := node.Progress()
	box := "[ ] "
	switch {
	case checked == total:
		box = "[x] "
	case checked > 0:
		box = "[-] "
	}
	arrow := "  "
	switch {
	case len(node.Children) == 0 || row.zoomed:
	case row.closed:
		arrow = "► "
	default:
		arrow = "▼ "
	}
	progress := fmt.Sprintf("%d/%d", checked, total)
	padding := strings.Repeat(" ", max(0, groupProgress-len(progress)))
	label := mark(box+progress) + padding + strings.Repeat("  ", node.Depth-1) + arrow + markdown.Text(node.Group.Title, "")
	if row.flagged > 0 {
		label += fmt.Sprintf(" · %d not mechanical!", row.flagged)
	}
	return label
}

// groupArrowColumn is the column of a group's arrow in its row.
func groupArrowColumn(node *groups.Node) int {
	return fileBox + groupProgress + 2*(node.Depth-1)
}

// pickGroupRow handles a click on a group's row: on the arrow it opens or
// closes the group, elsewhere it selects it.
func (app *app) pickGroupRow(row *groupRow) {
	grouper := app.grouper
	if len(row.node.Children) > 0 && !row.zoomed && app.onListColumns(groupArrowColumn(row.node), 2) {
		grouper.closed[row.node.Group] = !grouper.closed[row.node.Group]
		app.setGroupRows()
		return
	}
	app.selectGroup(row.node)
}

// onListColumns says whether the mouse is on count columns of the file
// list from column, after the entry's padding.
func (app *app) onListColumns(column int, count int) bool {
	x, _ := ebiten.CursorPosition()
	left := float64(app.list.GetWidget().Rect.Min.X) + widgets.EntryPadding*app.scale + float64(column)*app.listCharacter
	return float64(x) >= left-2*app.scale && float64(x) < left+float64(count)*app.listCharacter
}

// selectGroup shows a group's summary above the code and goes to its first
// change not checked, else its first.
func (app *app) selectGroup(node *groups.Node) {
	grouper := app.grouper
	grouper.selected = node
	app.showGroupHeader()
	all := node.All()
	if len(all) == 0 {
		return
	}
	target := all[0]
	for _, change := range all {
		if !change.File.Checked[change.Index] {
			target = change
			break
		}
	}
	app.pushPlace(app.view.Place())
	app.focusGroupChange(target)
}

// showGroupHeader puts the selected group's title and summary above the
// code.
func (app *app) showGroupHeader() {
	grouper := app.grouper
	node := grouper.selected
	if node == nil {
		app.hideGroupHeader()
		return
	}
	checked, total := node.Progress()
	title := fmt.Sprintf("%s · %d/%d checked", groupPath(node), checked, total)
	if node.Group.Mechanical {
		title += " · mechanical, the AI says"
	}
	switch flagged := app.flaggedIn(node); {
	case flagged == 1:
		title += " · 1 change here is not mechanical"
	case flagged > 1:
		title += fmt.Sprintf(" · %d changes here are not mechanical", flagged)
	}
	grouper.title.Label = title
	grouper.approve.SetText(map[bool]string{false: "Approve group", true: "Unapprove group"}[checked == total])
	grouper.header.RemoveChildren()
	grouper.header.AddChild(grouper.title)
	if node.Group.Summary != "" {
		grouper.summary.Label = "AI summary: " + node.Group.Summary
		grouper.header.AddChild(grouper.summary)
	}
	grouper.header.AddChild(grouper.buttons)
	app.markGroup(node)
	if !grouper.shown {
		app.banner.AddChild(grouper.header)
		grouper.shown = true
	}
}

// groupPath is a group's title after its parents'.
func groupPath(node *groups.Node) string {
	var titles []string
	for at := node; at != nil; at = at.Parent {
		titles = append([]string{at.Group.Title}, titles...)
	}
	return strings.Join(titles, " › ")
}

func (app *app) hideGroupHeader() {
	grouper := app.grouper
	grouper.marks = nil
	if grouper.shown {
		app.banner.RemoveChild(grouper.header)
		grouper.shown = false
	}
}

// refreshGroups updates the counts on show after a check.
func (app *app) refreshGroups() {
	grouper := app.grouper
	if grouper == nil || !grouper.byGroup {
		return
	}
	for _, row := range grouper.rows {
		app.list.UpdateEntry(row)
	}
	if grouper.selected != nil {
		app.showGroupHeader()
	}
}

// refreshToggle marks which of By file and By group is on, and shows the
// status line while there is something to say.
func (app *app) refreshToggle() {
	grouper := app.grouper
	grouper.byRows.SetImage(app.kit.ToggleImage(grouper.byGroup))
	grouper.byFile.SetImage(app.kit.ToggleImage(!grouper.byGroup))
	zoom := ""
	if deepest := deepestGroup(grouper.nodes); grouper.byGroup && deepest > 1 {
		zoom = fmt.Sprintf("Level %d of %d · - +", grouper.level, deepest)
	}
	grouper.zoom.Label = zoom
	line := app.groupStatus()
	if grouper.line.Label != line {
		grouper.line.Label = line
		grouper.toggle.RemoveChild(grouper.line)
		if line != "" {
			grouper.toggle.AddChild(grouper.line)
		}
	}
}

// groupStatus is the line under the toggle: the grouping under way, how
// the groups were made, or "" in the file view with nothing to say.
func (app *app) groupStatus() string {
	grouper := app.grouper
	switch {
	case grouper.running:
		seconds := int(time.Since(grouper.started) / time.Second)
		stage := ""
		if grouper.batch < len(grouper.batches) {
			stage = fmt.Sprintf("describing files, %d of %d · ", grouper.batch+1, len(grouper.batches))
		}
		return fmt.Sprintf("Grouping… %d:%02d · %s%s · Esc stops", seconds/60, seconds%60, stage, grouper.activity)
	case grouper.fresh > 0:
		return plural(grouper.fresh, "change") + " new since grouping, under Ungrouped · Shift+G groups again"
	case grouper.status != "":
		return grouper.status
	case !grouper.byGroup:
		return ""
	case grouper.set.Agent == "":
		return "By folder · Shift+G groups by what changes do"
	}
	return "Grouped by " + grouper.set.Agent + " · Shift+G groups again"
}

// startGrouping asks the agent to group the changes, in the background.
func (app *app) startGrouping() {
	grouper := app.grouper
	panel := app.asker
	switch {
	case panel.agentErr != nil:
		app.notices.Notify(panel.agentErr.Error())
		return
	case grouper.running:
		app.notices.Notify("Already grouping — Escape stops it")
		return
	}
	reviewed := app.view.Review()
	request := app.groupsRequest()
	prompt, refs := groups.Prompt(reviewed, request)
	if len(refs) == 0 {
		app.notices.Notify("No changes to group")
		return
	}
	grouper.batches, grouper.batch, grouper.descriptions = nil, 0, map[string]string{}
	if len(prompt) > request.MaxPrompt {
		grouper.batches = groups.Batches(reviewed, request)
		prompt, refs = grouper.batches[0].Prompt, nil
	}
	grouper.running, grouper.refs = true, refs
	grouper.status, grouper.fresh = "", 0
	grouper.started = time.Now()
	app.runGroupsAgent(prompt)
	app.showByGroup(true)
	app.refreshToggle()
	grouper.block = app.window.Block("Grouping the changes with "+app.asker.agent.Name, pixframe.BlockOptions{
		Cancel: app.stopGrouping,
		Aside: func() {
			grouper.block = nil
			app.notices.Notify("Grouping goes on: the line above the list says how far it is · Escape stops it")
		},
		Detail: func() string {
			detail := app.groupingActivity() + "\nEnter keeps reviewing while it works · Escape stops it"
			if docs := grouper.docs; len(docs) > 0 {
				detail += "\n\n" + docsNotice(docs)
			}
			return detail
		},
	})
}

// groupingActivity says what the grouping is doing: describing files, in
// which batch, and what the agent is at.
func (app *app) groupingActivity() string {
	grouper := app.grouper
	if grouper.batch < len(grouper.batches) {
		return fmt.Sprintf("Describing files, %d of %d · %s", grouper.batch+1, len(grouper.batches), grouper.activity)
	}
	if grouper.activity == "" {
		return "Starting"
	}
	return strings.ToUpper(grouper.activity[:1]) + grouper.activity[1:]
}

// groupsRequest is what the agent is told besides the changes.
func (app *app) groupsRequest() groups.Request {
	settings := app.settings.AI.Groups
	app.grouper.docs = app.relevantDocs("")
	request := groups.Request{
		Instructions: settings.Prompt,
		Reviewing:    app.title,
		Pull:         app.pullBackground(),
		Commits:      app.commitMessages(),
		Docs:         ask.DocsText(app.grouper.docs),
		MaxDiffLines: settings.MaxDiffLines,
		MaxPrompt:    settings.MaxPrompt,
		Unit:         app.unitName,
	}
	if settings.ByCommit {
		request.Commit = app.changeCommit()
	}
	return request
}

// runGroupsAgent sends one prompt of the grouping to the agent.
func (app *app) runGroupsAgent(prompt string) {
	grouper := app.grouper
	ctx, cancel := context.WithCancel(context.Background())
	grouper.cancel = cancel
	grouper.answer.Reset()
	grouper.final, grouper.failed, grouper.activity = "", "", "thinking"
	grouper.events = app.runAgent(ctx, "", prompt)
}

// changeCommit names the commit each change's added lines mostly came
// from, by its subject, reading each file's blame once. It names none
// when one commit is shown, or the range has none.
func (app *app) changeCommit() func(file *review.File, change int) string {
	if app.picker == nil || app.loader == nil || len(app.loader.Selected) > 0 || len(app.picker.commitRange.Commits) < 2 {
		return nil
	}
	commitRange := app.picker.commitRange
	subjects := map[string]string{session.NotCommitted: "uncommitted changes"}
	for _, commit := range commitRange.Commits {
		subjects[commit.Hash] = commit.Subject
	}
	revision := commitRange.Commits[len(commitRange.Commits)-1].Hash
	if commitRange.Uncommitted {
		revision = "" // the working tree
	}
	blames := map[*review.File]map[int]string{}
	return func(file *review.File, change int) string {
		blame, read := blames[file]
		if !read && file.Diff.Status != diff.DeletedFile && !file.Diff.Binary {
			blame, _ = session.Blame(app.loader.Directory, revision, file.Diff.Path()) // no hint without it
			blames[file] = blame
		}
		counts := map[string]int{}
		best := ""
		for _, line := range file.Diff.Lines[file.Changes[change].First : file.Changes[change].Last+1] {
			subject, known := subjects[blame[line.New]]
			if line.Kind != diff.Added || !known {
				continue
			}
			counts[subject]++
			if counts[subject] > counts[best] {
				best = subject
			}
		}
		return best
	}
}

// unitName names the code unit around a change, for the agent: "func
// fetch", or "" when it is in none.
func (app *app) unitName(file *review.File, change int) string {
	if file.Diff.Binary || app.loader == nil {
		return ""
	}
	oldSide, newSide := file.Diff.Sides()
	first := file.Changes[change].First
	side := newSide
	if file.Diff.Lines[first].Kind == diff.Removed && file.Changes[change].Added == 0 {
		side = oldSide
	}
	line := -1
	for index := first; index <= file.Changes[change].Last && line < 0; index++ {
		line = side.Index[index]
	}
	if line < 0 {
		return ""
	}
	settings := app.loader.Scope
	unit, ok := scope.Enclosing(side.Source, scope.Detect(file.Diff, newSide, oldSide, settings.FileTypes), line, settings.TabWidth)
	if !ok {
		return ""
	}
	return unit.Name
}

// pollGroups takes the agent's events while grouping, every tick, and
// wraps the summary to the width on show.
func (app *app) pollGroups() {
	grouper := app.grouper
	if grouper == nil {
		return
	}
	if grouper.shown {
		width := float64(app.banner.GetWidget().Rect.Dx()) - 24*app.scale
		if width > 0 && grouper.summary.MaxWidth != width {
			grouper.summary.MaxWidth = width
		}
	}
	app.followFocus()
	if grouper.block != nil && !grouper.running {
		app.window.EndBlock(grouper.block) // done, failed or stopped
		grouper.block = nil
	}
	if !grouper.running {
		return
	}
	defer app.refreshToggle()
	for {
		select {
		case event, more := <-grouper.events:
			if !more {
				app.finishGrouping()
				return
			}
			if event.Activity != "" {
				grouper.activity = event.Activity
			}
			if event.Text != "" {
				grouper.answer.WriteString(event.Text)
				grouper.activity = "writing"
			}
			if event.Answer != "" {
				grouper.final = event.Answer
			}
			if event.Error != "" {
				grouper.failed = event.Error
			}
		default:
			return
		}
	}
}

// finishGrouping reads the agent's answer: the groups it made replace
// those on show and are saved. A failure keeps them.
func (app *app) finishGrouping() {
	grouper := app.grouper
	agent := app.asker.agent.Name
	grouper.cancel, grouper.events = nil, nil
	answer := grouper.answer.String()
	if strings.TrimSpace(answer) == "" {
		answer = grouper.final
	}
	stage := ""
	if grouper.batch < len(grouper.batches) {
		stage = fmt.Sprintf(" describing files, %d of %d", grouper.batch+1, len(grouper.batches))
	}
	if grouper.failed != "" {
		grouper.running = false
		grouper.status = "Grouping failed" + stage + ": " + agent + ": " + grouper.failed
		return
	}
	if stage != "" {
		described, err := groups.ParseDescriptions(answer, grouper.batches[grouper.batch])
		if err != nil {
			grouper.running = false
			grouper.status = "Grouping failed" + stage + ": " + err.Error()
			return
		}
		for path, description := range described {
			grouper.descriptions[path] = description
		}
		grouper.batch++
		if grouper.batch < len(grouper.batches) {
			app.runGroupsAgent(grouper.batches[grouper.batch].Prompt)
			return
		}
		prompt, refs := groups.DescribedPrompt(app.view.Review(), app.groupsRequest(), grouper.descriptions)
		grouper.refs = refs
		app.runGroupsAgent(prompt)
		return
	}
	grouper.running = false
	set, err := groups.Parse(answer, grouper.refs)
	if err != nil {
		grouper.status = "Grouping failed: " + err.Error()
		return
	}
	set.Agent, set.Made = agent, time.Now()
	replaced := len(grouper.set.Moved)
	grouper.set, grouper.level = set, 0
	grouper.status = "Grouped by " + agent
	if repairs := set.Repairs.String(); repairs != "" {
		grouper.status += " · " + repairs
	}
	if replaced > 0 {
		grouper.status += " · " + plural(replaced, "change") + " moved by hand now placed by the AI"
	}
	if path := app.groupsPath(); path != "" {
		if err := groups.Write(path, set); err != nil {
			grouper.status += " · not saved: " + err.Error()
		}
	}
	app.useNodes(groups.Place(set, app.view.Review()), app.view.Review())
	if len(grouper.nodes) > overviewFrom && app.window.TopOverlay() == nil {
		app.openGroupOverview() // too many to take in from the list
	}
}

// stopGrouping stops the agent grouping, keeping the groups on show.
func (app *app) stopGrouping() {
	grouper := app.grouper
	if !grouper.running {
		return
	}
	grouper.cancel()
	grouper.running, grouper.cancel, grouper.events = false, nil, nil
	grouper.status = "Grouping stopped"
	app.refreshToggle()
}

// stepInGroup is n, N, u, Space and x while a group is selected: they
// step through the group's changes in its order, across files, wrapping
// round in it. Once every change in it is checked, unchecked steps go on
// to the next group with changes left, at the same depth. It reports
// false when no group is selected, for stepping through the files.
func (app *app) stepInGroup(direction int, unchecked bool) bool {
	grouper := app.grouper
	if grouper == nil || !grouper.byGroup || grouper.selected == nil {
		return false
	}
	group := grouper.selected
	all := group.All()
	if len(all) == 0 {
		return false
	}
	focus := groups.Change{File: app.view.File(), Index: app.view.Current()}
	at := -1
	for index, change := range all {
		if change == focus {
			at = index
		}
	}
	if at < 0 && direction < 0 {
		at = len(all)
	}
	for count := 1; count <= len(all); count++ {
		change := all[((at+direction*count)%len(all)+len(all))%len(all)]
		if !unchecked || !change.File.Checked[change.Index] {
			app.focusGroupChange(change)
			return true
		}
	}
	// Every change in the group is checked: on to the next group.
	next, ok := app.nextUnchecked(group)
	if !ok {
		app.notices.Notify(group.Group.Title + " done · every change is checked")
		return true
	}
	owner := app.shownOwner(next)
	for owner.Depth > group.Depth {
		owner = owner.Parent
	}
	grouper.selected = owner
	app.setGroupRows()
	app.showGroupHeader()
	app.focusGroupChange(next)
	app.notices.Notify(group.Group.Title + " done · on to " + owner.Group.Title)
	return true
}

// nextUnchecked is the first change not checked after group's, in the
// order the groups are listed, wrapping round.
func (app *app) nextUnchecked(group *groups.Node) (groups.Change, bool) {
	var order []groups.Change
	for _, node := range app.grouper.nodes {
		order = append(order, node.All()...)
	}
	inGroup := map[groups.Change]bool{}
	last := -1
	for _, change := range group.All() {
		inGroup[change] = true
	}
	for index, change := range order {
		if inGroup[change] {
			last = index
		}
	}
	for count := 1; count <= len(order); count++ {
		change := order[(last+count)%len(order)]
		if !inGroup[change] && !change.File.Checked[change.Index] {
			return change, true
		}
	}
	return groups.Change{}, false
}

// focusGroupChange puts a change in focus, in its file. The selection
// stays: the change is in the group, or the group was just chosen.
func (app *app) focusGroupChange(change groups.Change) {
	for index, file := range app.view.Review().Files {
		if file == change.File {
			app.view.FocusChange(index, change.Index)
		}
	}
	app.grouper.focus = change
}

// mechanical says the AI calls a group, or one around it, mechanical.
func mechanical(node *groups.Node) bool {
	for at := node; at != nil; at = at.Parent {
		if at.Group.Mechanical {
			return true
		}
	}
	return false
}

// flaggedIn counts a group's changes that are not mechanical though a
// group says they are.
func (app *app) flaggedIn(node *groups.Node) int {
	count := 0
	for _, change := range node.All() {
		if app.grouper.flagged[change] {
			count++
		}
	}
	return count
}

// markGroup works out how each change shows for the selected group: a bar
// in its colour beside its own, red beside one flagged, the rest faded.
func (app *app) markGroup(node *groups.Node) {
	grouper := app.grouper
	place := 0
	var number func(nodes []*groups.Node) bool
	number = func(nodes []*groups.Node) bool {
		for _, at := range nodes {
			if at == node {
				return true
			}
			place++
			if number(at.Children) {
				return true
			}
		}
		return false
	}
	number(grouper.nodes)
	colours := app.theme.Groups
	colour := colours[place%len(colours)]
	grouper.marks = map[groups.Change]codeview.GroupMark{}
	moved := app.movedByHand()
	for _, change := range node.All() {
		ref := groups.Ref{Path: change.File.Diff.Path(), ID: change.File.Changes[change.Index].ID}
		mark := codeview.GroupMark{Colour: colour, Moved: moved[ref]}
		if grouper.flagged[change] {
			mark.Colour = app.theme.Flagged
		}
		grouper.marks[change] = mark
	}
}

// groupMark is how a change shows for the selected group: none without
// one.
func (app *app) groupMark(file *review.File, change int) codeview.GroupMark {
	grouper := app.grouper
	if grouper.marks == nil {
		return codeview.GroupMark{}
	}
	if mark, ok := grouper.marks[groups.Change{File: file, Index: change}]; ok {
		return mark
	}
	return codeview.GroupMark{Outside: true}
}

// toggleApproveGroup checks every change of the selected group, or
// unchecks them all when all are checked.
func (app *app) toggleApproveGroup() {
	node := app.grouper.selected
	if node == nil {
		return
	}
	checked, total := node.Progress()
	approve := checked < total
	byFile := map[*review.File][]int{}
	var files []*review.File
	for _, change := range node.All() {
		if _, ok := byFile[change.File]; !ok {
			files = append(files, change.File)
		}
		byFile[change.File] = append(byFile[change.File], change.Index)
	}
	for _, file := range files {
		app.view.CheckChanges(file, byFile[file], approve)
	}
	if approve {
		app.notices.Notify(fmt.Sprintf("Approved %s: %d changes checked", node.Group.Title, total))
	} else {
		app.notices.Notify(fmt.Sprintf("Unapproved %s: %d changes unchecked", node.Group.Title, total))
	}
}

// maxGroupChanges caps the changes sent when asking about a group.
const maxGroupChanges = 40

// groupTarget is the selected group as a conversation's target: its
// summary, as a claim, and its changes.
func (app *app) groupTarget() (askTarget, bool) {
	node := app.grouper.selected
	if node == nil {
		return askTarget{}, false
	}
	all := node.All()
	var changes []string
	if node.Group.Summary != "" {
		changes = append(changes, "The AI's summary of the group, a claim to check against the code: "+node.Group.Summary+"\n")
	}
	for index, change := range all {
		if index == maxGroupChanges {
			changes = append(changes, fmt.Sprintf("(and %d more)\n", len(all)-index))
			break
		}
		changes = append(changes, export.Change(change.File, change.Index))
	}
	path := groupPath(node)
	context := ask.Context{
		Reviewing: app.title,
		Subject:   fmt.Sprintf("the group of changes %q (%d changes, grouped by what they do)", path, len(all)),
		Change:    strings.Join(changes, "\n"),
	}
	context.Pull, context.Commits = app.pullBackground(), app.commitMessages()
	return askTarget{
		key:     "group:" + app.grouper.key + ":" + path,
		about:   "the group " + node.Group.Title,
		context: context,
		change:  -1,
	}, true
}

// explainGroup asks the agent to explain the selected group.
func (app *app) explainGroup() {
	if target, ok := app.groupTarget(); ok {
		app.askNowAbout(target, app.explain.Group)
	}
}

// askAboutGroup opens a conversation about the selected group.
func (app *app) askAboutGroup() {
	if target, ok := app.groupTarget(); ok {
		app.startAskAbout(target)
	}
}

// deepestGroup is how deep the groups nest: 1 for none nested.
func deepestGroup(nodes []*groups.Node) int {
	deepest := 1
	for _, node := range nodes {
		deepest = max(deepest, node.Depth, deepestGroup(node.Children))
	}
	return deepest
}

// shownOwner is the group on show holding a change: the group holding it,
// or the one it folds into at the level shown.
func (app *app) shownOwner(change groups.Change) *groups.Node {
	owner := app.grouper.owner[change]
	for owner != nil && owner.Depth > app.grouper.level {
		owner = owner.Parent
	}
	return owner
}

// zoomGroups is - and +: one level of groups less or more. The selection
// moves to the group at the new level holding the change in focus, or
// around the group selected.
func (app *app) zoomGroups(direction int) {
	grouper := app.grouper
	if !grouper.byGroup {
		app.showByGroup(true)
	}
	deepest := deepestGroup(grouper.nodes)
	level := min(max(grouper.level+direction, 1), deepest)
	if level == grouper.level {
		app.notices.Notify(map[bool]string{true: "The broadest groups already", false: "The finest groups already"}[direction < 0])
		return
	}
	grouper.level = level
	if selected := grouper.selected; selected != nil {
		for selected.Depth > level {
			selected = selected.Parent
		}
		focus := groups.Change{File: app.view.File(), Index: app.view.Current()}
		if owner := app.shownOwner(focus); owner != nil && within(owner, selected) {
			selected = owner // finer: the group in it holding the focus
		}
		grouper.selected = selected
		grouper.focus = focus
	}
	app.setGroupRows()
	if grouper.selected != nil {
		app.showGroupHeader()
	}
	app.refreshToggle()
	app.notices.Notify(fmt.Sprintf("Groups at level %d of %d", level, deepest))
}

// within says node is group or a group in it.
func within(node *groups.Node, group *groups.Node) bool {
	for at := node; at != nil; at = at.Parent {
		if at == group {
			return true
		}
	}
	return false
}
