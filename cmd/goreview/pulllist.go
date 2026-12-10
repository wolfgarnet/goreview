package main

import (
	"fmt"
	stdimage "image"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/github"
)

// pullList is the panel under the code listing open pull requests: a
// filter above the list. Read again each time it opens.
type pullList struct {
	panel *widgets.FixedHeight
	title *widget.Text
	input *widget.TextInput
	list  *widget.List
	open  bool
	// focusPending focuses the filter on the next update.
	focusPending bool
	// following is set while the selection is moved by a key, so the
	// list's handler doesn't open the entry.
	following bool

	all      []github.Listed
	shown    []any
	selected int
	results  chan listResult
}

type listResult struct {
	listed []github.Listed
	err    error
}

func (app *app) newPullList(face *text.Face) {
	theme := app.theme
	scale := app.scale
	panel := &pullList{}
	app.pull.list = panel

	panel.title = widget.NewText(
		widget.TextOpts.Text("", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	background := image.NewNineSliceColor(theme.Background)
	panel.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{Idle: background, Disabled: background}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder("Filter by number, title, author or branch — ↑ ↓ move, Enter opens, Escape closes"),
		widget.TextInputOpts.SubmitOnEnter(true),
		widget.TextInputOpts.AllowDuplicateSubmit(true),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			app.filterPullList(args.InputText)
		}),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			app.openSelectedPull()
		}),
	)
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(4 * scale)}),
		)),
	)
	row.AddChild(panel.input)
	panel.list = app.kit.List(face, 0,
		func(entry any) string { return app.pullLabel(entry.(github.Listed), time.Now()) },
		func(entry any) {
			if panel.following {
				return
			}
			app.switchPull(entry.(github.Listed).Number)
		},
	)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, true}),
		)),
	)
	container.AddChild(panel.title, row, panel.list)
	panel.panel = widgets.NewResizable(container, int(320*scale), scale, &app.theme.Theme)
}

// pullLabel is one row: number, title, author, age, and marks for a draft,
// a review asked of you, and the one open now.
func (app *app) pullLabel(listed github.Listed, now time.Time) string {
	label := fmt.Sprintf("#%d %s · %s", listed.Number, listed.Title, listed.Author.Login)
	if !listed.UpdatedAt.IsZero() {
		label += " · " + when(listed.UpdatedAt, now)
	}
	if listed.IsDraft {
		label += " · draft"
	}
	if listed.Requested {
		label += " · review requested"
	}
	if listed.Number == app.pull.opened.Pull.Number {
		return "● " + label
	}
	return "  " + label
}

// openPullList opens the list, or with it open puts the keys back in the
// filter. It reads the pull requests again each time it opens.
func (app *app) openPullList() {
	if app.pull == nil {
		app.notices.Notify("p lists pull requests in goreview pr")
		return
	}
	panel := app.pull.list
	panel.focusPending = true
	if panel.open {
		return
	}
	app.right.AddChild(panel.panel)
	panel.open = true
	panel.title.Label = "Loading open pull requests…"
	results := make(chan listResult, 1)
	panel.results = results
	client := app.pull.client
	go func() {
		listed, err := github.List(client)
		results <- listResult{listed: listed, err: err}
	}()
}

// closePullList closes the panel. It runs from handleEscape or after a pick,
// outside the UI's update, so the panel can go at once.
func (app *app) closePullList() {
	if !app.pullListOpen() {
		return
	}
	panel := app.pull.list
	panel.input.Focus(false)
	app.right.RemoveChild(panel.panel)
	panel.open = false
	panel.results = nil // a read still under way is dropped
}

func (app *app) pullListOpen() bool {
	return app.pull != nil && app.pull.list != nil && app.pull.list.open
}

// pullListHasKeys reports whether typing goes to the filter.
func (app *app) pullListHasKeys() bool {
	return app.pullListOpen() && (app.pull.list.focusPending || app.pull.list.input.IsFocused())
}

// updatePullList runs before the UI each tick: it focuses the filter, takes
// a finished read, moves the selection on Up and Down, and gives the keys
// back to the view on a click outside the panel.
func (app *app) updatePullList() {
	if !app.pullListOpen() {
		return
	}
	panel := app.pull.list
	if panel.focusPending {
		panel.input.Focus(true)
		panel.input.SelectAll()
		panel.focusPending = false
	}
	select {
	case result := <-panel.results:
		panel.results = nil
		if result.err != nil {
			panel.title.Label = "Listing pull requests failed: " + result.err.Error()
			break
		}
		panel.all = result.listed
		app.filterPullList(panel.input.GetText())
	default:
	}
	if app.pullListHasKeys() {
		switch {
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
			app.selectPull(panel.selected + 1)
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
			app.selectPull(panel.selected - 1)
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if !cursor.In(panel.panel.GetWidget().Rect) {
			panel.input.Focus(false)
		}
	}
}

// filterPullList shows the pull requests matching the filter, the first
// selected.
func (app *app) filterPullList(filter string) {
	panel := app.pull.list
	if panel.all == nil {
		return // still loading
	}
	panel.shown = nil
	for _, listed := range panel.all {
		if listed.Matches(filter) {
			panel.shown = append(panel.shown, listed)
		}
	}
	panel.list.SetEntries(panel.shown)
	switch {
	case len(panel.all) == 0:
		panel.title.Label = "No open pull requests"
	case filter == "":
		panel.title.Label = fmt.Sprintf("%d open pull requests", len(panel.all))
	default:
		panel.title.Label = fmt.Sprintf("%d of %d open pull requests", len(panel.shown), len(panel.all))
	}
	panel.selected = 0
	app.selectPull(0)
}

// selectPull moves the selection, kept within the list.
func (app *app) selectPull(index int) {
	panel := app.pull.list
	if len(panel.shown) == 0 {
		return
	}
	panel.selected = max(0, min(index, len(panel.shown)-1))
	panel.following = true
	panel.list.SetSelectedEntry(panel.shown[panel.selected])
	panel.following = false
}

// openSelectedPull opens the pull request selected, on Enter.
func (app *app) openSelectedPull() {
	panel := app.pull.list
	if panel.selected < 0 || panel.selected >= len(panel.shown) {
		return
	}
	app.switchPull(panel.shown[panel.selected].(github.Listed).Number)
}
