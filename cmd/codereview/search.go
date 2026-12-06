package main

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/codereview/codeview"
)

// searchBar is the Find row under the code view. Typing searches as you go;
// Enter and Shift+Enter step through the matches. It stays open, matches
// highlighted, until Escape, and gives the keys back to the view while the
// reviewer works in the code.
type searchBar struct {
	row   *widget.Container
	input *widget.TextInput
	open  bool
	// focusPending focuses the input on the next update, as the note editor
	// does.
	focusPending bool
}

func newSearchBar(face *text.Face, scale float64, changed func(query string), step func(direction int)) *searchBar {
	theme := codeview.DarkTheme
	bar := &searchBar{}
	bar.row = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(int(10*scale), 0),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(8*scale))),
		)),
	)
	label := widget.NewText(
		widget.TextOpts.Text("Find", face, theme.Dim),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	)
	bar.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{
			Idle:     image.NewNineSliceColor(theme.Background),
			Disabled: image.NewNineSliceColor(theme.Background),
		}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder("Search this file — Enter next, Shift+Enter previous, Escape closes"),
		widget.TextInputOpts.SubmitOnEnter(true),
		widget.TextInputOpts.AllowDuplicateSubmit(true),
		widget.TextInputOpts.IgnoreEmptySubmit(true),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			changed(args.InputText)
		}),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			if ebiten.IsKeyPressed(ebiten.KeyShift) {
				step(-1)
			} else {
				step(1)
			}
		}),
	)
	bar.row.AddChild(label, bar.input)
	return bar
}

// find opens the search, or with it open puts the keys back in it, its text
// selected so typing replaces it.
func (app *app) find() {
	if !app.search.open {
		app.right.AddChild(app.search.row)
		app.search.open = true
		// Reopened with its old query, which fires no change: light it again.
		if query := app.search.input.GetText(); query != "" && !app.view.SearchActive() {
			app.view.SetSearch(query)
		}
	}
	app.search.focusPending = true
}

// closeSearch closes the Find row and clears its highlights; the view keeps
// the query for F3. It runs from handleEscape, outside the UI's update, so
// the row can go at once.
func (app *app) closeSearch() {
	app.search.input.Focus(false)
	app.right.RemoveChild(app.search.row)
	app.search.open = false
	app.view.SetSearch("")
}

// updateSearch runs before the UI each tick: it focuses a freshly opened
// search, and takes the focus away on a click outside the Find row, so the
// view gets its keys back while the matches stay highlighted.
func (app *app) updateSearch() {
	if !app.search.open {
		return
	}
	if app.search.focusPending {
		app.search.input.Focus(true)
		app.search.input.SelectAll()
		app.search.focusPending = false
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if !cursor.In(app.search.row.GetWidget().Rect) {
			app.search.input.Focus(false)
		}
	}
	// F3 steps through matches from the input too; the view has it otherwise.
	if app.searchHasKeys() && inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			app.view.StepMatch(-1)
		} else {
			app.view.StepMatch(1)
		}
	}
}

// searchHasKeys reports whether typing goes to the search input.
func (app *app) searchHasKeys() bool {
	return app.search.open && (app.search.focusPending || app.search.input.IsFocused())
}
