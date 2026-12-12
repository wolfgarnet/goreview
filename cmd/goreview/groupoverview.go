package main

import (
	"fmt"
	stdimage "image"
	"image/color"
	"strings"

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

// overviewFrom is how many top-level groups a grouping must make, past
// which the overview opens by itself when it ends: fewer fit the list.
const overviewFrom = 8

// The widths of the overview's number columns, the gap before each
// included.
const (
	overviewChanges = 9
	overviewLines   = 16
	overviewChecked = 10
	// overviewMinTitle is the narrowest the title column gets.
	overviewMinTitle = 20
	// overviewKeptTitle is the least of a title kept before its notes.
	overviewKeptTitle = 8
)

// groupOverview shows every group at a glance in a modal over the window:
// its changes, the lines they touch and how many are checked. It reads the
// groups on show and keeps nothing of them.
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
}

// overviewRow is a group as a row of the overview.
type overviewRow struct {
	node *groups.Node
	// flagged counts its changes that are not mechanical, though a group
	// says they are.
	flagged int
}

// openGroupOverview shows the overview on the groups on show, the group
// selected in the list picked; with it open, it closes it.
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
		line("↑ ↓ move · Escape, o or a click outside closes", theme.Dim),
	)
	overview.ui = app.kit.WindowModal(overview.page)
	app.overview = overview
	overview.open = true
	app.setOverviewRows()
	selected := grouper.selected
	for selected != nil && selected.Parent != nil {
		selected = selected.Parent
	}
	for index, row := range overview.rows {
		if row.(*overviewRow).node == selected {
			app.selectOverviewRow(index)
		}
	}
}

// groupsMadeBy says how the groups on show were made.
func (app *app) groupsMadeBy() string {
	if app.grouper.set.Agent == "" {
		return "by folder"
	}
	return "by " + app.grouper.set.Agent
}

// setOverviewRows lists the top-level groups.
func (app *app) setOverviewRows() {
	overview := app.overview
	overview.rows = nil
	for _, node := range app.grouper.nodes {
		overview.rows = append(overview.rows, &overviewRow{node: node, flagged: app.flaggedIn(node)})
	}
	overview.list.SetEntries(overview.rows)
	app.selectOverviewRow(min(overview.selected, len(overview.rows)-1))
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
// overview is open: Escape, o or a click outside closes it, ↑ ↓ move.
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
	room := overview.columns - overviewChanges - overviewLines - overviewChecked
	return max(overviewMinTitle, min(longest, room))
}

// overviewIndent is the columns a group's title is indented by.
func overviewIndent(node *groups.Node) int {
	return 2 * (node.Depth - 1)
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
// changes, lines added and removed, and checked, each right-aligned.
func overviewLabel(row *overviewRow, width int, mark func(text string) string) string {
	node := row.node
	name := []rune(strings.Repeat(" ", overviewIndent(node)) + node.Group.Title)
	notes := []rune(overviewNotes(node, row.flagged))
	// The title is cut before the notes, which warn: what is left of it
	// must still say which group it is.
	if room := width - len(notes); len(name) > room && room >= overviewKeptTitle {
		name = append(name[:room-1], '…')
	}
	title := string(append(name, notes...))
	if runes := []rune(title); len(runes) > width {
		title = string(runes[:width-1]) + "…"
	}
	padding := strings.Repeat(" ", width-len([]rune(title)))
	added, removed := node.Lines()
	checked, total := node.Progress()
	numbers := fmt.Sprintf("%*d%*s%*s", overviewChanges, total, overviewLines, fmt.Sprintf("+%d -%d", added, removed), overviewChecked, fmt.Sprintf("%d/%d", checked, total))
	return markdown.Text(title, "") + padding + mark(numbers)
}

// overviewHeading names the overview's columns, over them.
func overviewHeading(width int) string {
	return fmt.Sprintf("%-*s%*s%*s%*s", width, "Group", overviewChanges, "Changes", overviewLines, "Lines", overviewChecked, "Checked")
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
