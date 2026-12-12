package main

import (
	"fmt"
	stdimage "image"
	"image/color"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/keys"
	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/groups"
)

// doubleClick is the longest between two clicks on a row that make a
// double click.
const doubleClick = 400 * time.Millisecond

// overviewFrom is how many top-level groups a grouping must make, past
// which the overview opens by itself when it ends: fewer fit the list.
const overviewFrom = 8

// The widths of the overview's number columns, the gap before each
// included.
const (
	overviewChanges = 9
	overviewLines   = 16
	overviewChecked = 10
	overviewInfo    = 5
	// overviewMinTitle is the narrowest the title column gets.
	overviewMinTitle = 20
	// overviewKeptTitle is the least of a title kept before its notes.
	overviewKeptTitle = 8
)

// groupOverview shows every group at a glance in a modal over the window:
// its changes, the lines they touch and how many are checked. A group
// folds out to its groups. It reads the groups on show; which are folded
// out the grouper keeps, so they stay so from one opening to the next.
type groupOverview struct {
	ui      *ebitenui.UI
	page    *widget.Container
	list    *widget.List
	rows    []any
	open    bool
	face    *text.Face
	columns int
	// following is set while the selection is moved by a key.
	following bool
	selected  int
	// pressed is the row a click started on, nil for none; clicked and
	// clickedAt the row last clicked and when, for a double click.
	pressed   any
	clicked   any
	clickedAt time.Time
}

// overviewRow is a group as a row of the overview.
type overviewRow struct {
	node *groups.Node
	// flagged counts its changes that are not mechanical, though a group
	// says they are.
	flagged int
	// folded says it holds groups not shown; unfolded, shown.
	folded   bool
	unfolded bool
}

// openGroupOverview shows the overview on the groups on show, the group
// selected in the list picked and the groups around it folded out; with
// it open, it closes it.
func (app *app) openGroupOverview() {
	grouper := app.grouper
	if grouper == nil {
		return
	}
	if app.groupOverviewOpen() {
		app.closeGroupOverview()
		return
	}
	if len(grouper.nodes) == 0 {
		app.notices.Notify("No groups: nothing changed")
		return
	}
	theme := app.theme
	scale := app.scale
	face := app.face
	overview := &groupOverview{face: face}
	inner := widgets.ModalRect(app.windowBounds(), widgets.ModalMargin).Dx() - int(2*widgets.EntryPadding*scale)
	overview.columns = max(0, int(float64(inner)/text.Advance("x", *face))-2) // the scroll bar
	overview.list = app.kit.List(face, 0,
		func(entry any) string {
			return overviewLabel(entry.(*overviewRow), overview.titleWidth(app.grouper.nodes), app.listMark)
		},
		func(entry any) {
			if overview.following {
				return
			}
			for index, row := range overview.rows {
				if row == entry {
					overview.selected = index
				}
			}
		},
		widget.ListOpts.EntryProcessBBCode(true),
	)
	padding := &widget.Insets{Left: int(widgets.EntryPadding * scale), Right: int(widgets.EntryPadding * scale), Top: int(4 * scale), Bottom: int(4 * scale)}
	line := func(label string, colour color.Color) *widget.Text {
		return widget.NewText(widget.TextOpts.Text(label, face, colour), widget.TextOpts.Padding(padding))
	}
	overview.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			// Title, totals, the columns' names, the list, the keys.
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, false, true, false}),
		)),
	)
	overview.page.AddChild(
		line("Groups · "+app.groupsMadeBy(), theme.Text),
		line(overviewTotals(grouper.nodes), theme.Dim),
		line(overviewHeading(overview.titleWidth(grouper.nodes)), theme.Dim),
		overview.list,
		line("↑ ↓ move · → ← or a click fold out and in · Enter or a double click goes to the group · i or (i) its summary · Escape, o or a click outside closes", theme.Dim),
	)
	overview.ui = app.kit.WindowModal(overview.page)
	app.overview = overview
	overview.open = true
	if grouper.unfolded == nil {
		grouper.unfolded = map[*groups.Group]bool{}
	}
	if selected := grouper.selected; selected != nil {
		for at := selected.Parent; at != nil; at = at.Parent {
			grouper.unfolded[at.Group] = true
		}
	}
	app.setOverviewRows(grouper.selected)
}

// groupsMadeBy says how the groups on show were made.
func (app *app) groupsMadeBy() string {
	if app.grouper.set.Agent == "" {
		return "by folder"
	}
	return "by " + app.grouper.set.Agent
}

// setOverviewRows lists the top-level groups, and the groups in those
// folded out, and selects the row of keep, else the first.
func (app *app) setOverviewRows(keep *groups.Node) {
	overview := app.overview
	unfolded := app.grouper.unfolded
	overview.rows = nil
	var add func(nodes []*groups.Node)
	add = func(nodes []*groups.Node) {
		for _, node := range nodes {
			holds := len(node.Children) > 0
			row := &overviewRow{node: node, flagged: app.flaggedIn(node), folded: holds && !unfolded[node.Group], unfolded: holds && unfolded[node.Group]}
			overview.rows = append(overview.rows, row)
			if row.unfolded {
				add(node.Children)
			}
		}
	}
	add(app.grouper.nodes)
	overview.list.SetEntries(overview.rows)
	selected := 0
	for index, row := range overview.rows {
		if row.(*overviewRow).node == keep {
			selected = index
		}
	}
	app.selectOverviewRow(selected)
}

// selectedOverviewNode is the group of the row selected.
func (app *app) selectedOverviewNode() *groups.Node {
	overview := app.overview
	if overview.selected < 0 || overview.selected >= len(overview.rows) {
		return nil
	}
	return overview.rows[overview.selected].(*overviewRow).node
}

// foldOverview folds the selected group out (1) or in (-1). Out on one
// folded out goes to its first group; in on one folded in, or holding
// changes, goes to the group around it.
func (app *app) foldOverview(direction int) {
	node := app.selectedOverviewNode()
	if node == nil {
		return
	}
	unfolded := app.grouper.unfolded
	switch {
	case direction > 0 && len(node.Children) > 0 && !unfolded[node.Group]:
		unfolded[node.Group] = true
		app.setOverviewRows(node)
	case direction > 0 && len(node.Children) > 0:
		app.setOverviewRows(node.Children[0])
	case direction < 0 && len(node.Children) > 0 && unfolded[node.Group]:
		delete(unfolded, node.Group)
		app.setOverviewRows(node)
	case direction < 0 && node.Parent != nil:
		app.setOverviewRows(node.Parent)
	}
}

// toggleOverviewFold folds a group out, or in when it is out: a click on
// its row.
func (app *app) toggleOverviewFold(node *groups.Node) {
	if len(node.Children) == 0 {
		return
	}
	unfolded := app.grouper.unfolded
	if unfolded[node.Group] {
		delete(unfolded, node.Group)
	} else {
		unfolded[node.Group] = true
	}
	app.setOverviewRows(node)
}

// goToOverviewGroup closes the overview and selects the group in the
// list, as a click on its row there does: the list shows groups, as deep
// as it, and the groups around it are opened.
func (app *app) goToOverviewGroup(node *groups.Node) {
	grouper := app.grouper
	app.closeGroupOverview()
	grouper.level = max(grouper.level, node.Depth)
	for at := node.Parent; at != nil; at = at.Parent {
		delete(grouper.closed, at.Group)
	}
	app.showByGroup(true)
	app.selectGroup(node)
	app.setGroupRows()
	app.refreshToggle()
}

// clickOverviewRow is a click on a row, at a column of its text: on (i)
// it shows the group's summary; elsewhere it folds the group out or in,
// and a second click on it soon after goes to it.
func (app *app) clickOverviewRow(row *overviewRow, column int) {
	overview := app.overview
	if column >= overview.titleWidth(app.grouper.nodes)+overviewChanges+overviewLines+overviewChecked {
		overview.clicked = nil
		app.showGroupDetail(row.node)
		return
	}
	now := time.Now()
	if overview.clicked == row && now.Sub(overview.clickedAt) < doubleClick {
		overview.clicked = nil
		app.goToOverviewGroup(row.node)
		return
	}
	app.toggleOverviewFold(row.node)
	// The rows are made again: the double click is on the group.
	for _, shown := range overview.rows {
		if shown.(*overviewRow).node == row.node {
			overview.clicked, overview.clickedAt = shown, now
		}
	}
}

// selectOverviewRow picks a row, kept in the list.
func (app *app) selectOverviewRow(index int) {
	overview := app.overview
	if index < 0 || index >= len(overview.rows) {
		return
	}
	overview.selected = index
	overview.following = true
	overview.list.SetSelectedEntry(overview.rows[index])
	overview.following = false
}

// closeGroupOverview brings the window back.
func (app *app) closeGroupOverview() {
	if app.overview != nil {
		app.overview.open = false
	}
}

func (app *app) groupOverviewOpen() bool {
	return app.overview != nil && app.overview.open
}

// updateGroupOverview runs instead of the window's update while the
// overview is open: Escape, o or a click outside closes it, ↑ ↓ move,
// → ← fold, Enter goes, and a click on a row (pressed and released on
// it) folds or, twice, goes.
func (app *app) updateGroupOverview() {
	overview := app.overview
	cursor := stdimage.Pt(ebiten.CursorPosition())
	outside := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !cursor.In(overview.page.GetWidget().Rect)
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || keys.Typed('o') || outside {
		app.closeGroupOverview()
		return
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
		app.selectOverviewRow(overview.selected + 1)
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
		app.selectOverviewRow(overview.selected - 1)
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		app.selectOverviewRow(0)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		app.selectOverviewRow(len(overview.rows) - 1)
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowRight):
		app.foldOverview(1)
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft):
		app.foldOverview(-1)
	case keys.Typed('i'):
		if node := app.selectedOverviewNode(); node != nil {
			app.showGroupDetail(node)
			return
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		if node := app.selectedOverviewNode(); node != nil {
			app.goToOverviewGroup(node)
			return
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		overview.pressed, _ = overview.list.EntryAt(cursor.X, cursor.Y)
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) && overview.pressed != nil {
		released, _ := overview.list.EntryAt(cursor.X, cursor.Y)
		if released == overview.pressed {
			left := float64(overview.list.GetWidget().Rect.Min.X) + widgets.EntryPadding*app.scale
			app.clickOverviewRow(released.(*overviewRow), int((float64(cursor.X)-left)/text.Advance("x", *overview.face)))
		}
		overview.pressed = nil
		if !overview.open {
			return
		}
	}
	overview.ui.Update()
}

func (app *app) drawGroupOverview(screen *ebiten.Image) {
	if app.groupOverviewOpen() {
		app.overview.ui.Draw(screen)
	}
}

// titleWidth is the title column's width: the longest title, indented by
// its depth, or what the page leaves after the numbers.
func (overview *groupOverview) titleWidth(nodes []*groups.Node) int {
	longest := 0
	var measure func(nodes []*groups.Node)
	measure = func(nodes []*groups.Node) {
		for _, node := range nodes {
			longest = max(longest, overviewIndent(node)+len([]rune(node.Group.Title+overviewNotes(node, 0))))
			measure(node.Children)
		}
	}
	measure(nodes)
	room := overview.columns - overviewChanges - overviewLines - overviewChecked - overviewInfo
	return max(overviewMinTitle, min(longest, room))
}

// overviewIndent is the columns before a group's title: its depth's, and
// its arrow's.
func overviewIndent(node *groups.Node) int {
	return 2 * node.Depth
}

// overviewArrow is a row's arrow: right when it folds out, down when it is
// out, none for a group of changes.
func overviewArrow(row *overviewRow) string {
	switch {
	case row.folded:
		return "► "
	case row.unfolded:
		return "▼ "
	}
	return "  "
}

// overviewNotes is what follows a group's title: whether the AI calls it
// mechanical, and how many of its changes are not.
func overviewNotes(node *groups.Node, flagged int) string {
	notes := ""
	if node.Group.Mechanical {
		notes += " · mechanical"
	}
	if flagged > 0 {
		notes += fmt.Sprintf(" · %d not mechanical!", flagged)
	}
	return notes
}

// overviewLabel is a group's row: its title, cut to width, then its
// changes, lines added and removed, and checked, each right-aligned, and
// the mark a click on which shows its summary.
func overviewLabel(row *overviewRow, width int, mark func(text string) string) string {
	node := row.node
	prefix := strings.Repeat(" ", overviewIndent(node)-2) + overviewArrow(row)
	name := []rune(node.Group.Title)
	notes := []rune(overviewNotes(node, row.flagged))
	// The title is cut before the notes, which warn: what is left of it
	// must still say which group it is.
	if room := width - len([]rune(prefix)) - len(notes); len(name) > room && room >= overviewKeptTitle {
		name = append(name[:room-1], '…')
	}
	title := prefix + string(append(name, notes...))
	if runes := []rune(title); len(runes) > width {
		title = string(runes[:width-1]) + "…"
	}
	padding := strings.Repeat(" ", width-len([]rune(title)))
	added, removed := node.Lines()
	checked, total := node.Progress()
	numbers := fmt.Sprintf("%*d%*s%*s", overviewChanges, total, overviewLines, fmt.Sprintf("+%d -%d", added, removed), overviewChecked, fmt.Sprintf("%d/%d", checked, total))
	return markdown.Text(title, "") + padding + mark(numbers) + markdown.Text(fmt.Sprintf("%*s", overviewInfo, "(i)"), "")
}

// overviewHeading names the overview's columns, over them.
func overviewHeading(width int) string {
	return fmt.Sprintf("%-*s%*s%*s%*s%*s", width, "Group", overviewChanges, "Changes", overviewLines, "Lines", overviewChecked, "Checked", overviewInfo, "")
}

// overviewTotals sums every group up: how many, their changes, lines and
// checks.
func overviewTotals(nodes []*groups.Node) string {
	changes, added, removed, checked := 0, 0, 0, 0
	for _, node := range nodes {
		nodeAdded, nodeRemoved := node.Lines()
		nodeChecked, nodeTotal := node.Progress()
		changes, added, removed, checked = changes+nodeTotal, added+nodeAdded, removed+nodeRemoved, checked+nodeChecked
	}
	return fmt.Sprintf("%s · %s · +%d -%d lines · %d/%d checked", plural(len(nodes), "group"), plural(changes, "change"), added, removed, checked, changes)
}
