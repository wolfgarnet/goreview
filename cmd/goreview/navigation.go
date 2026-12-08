package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/themes"
)

// maxReferences caps the references list; more are counted, not listed.
const maxReferences = 2000

// navigator owns Go code navigation: the index, built in the background,
// the back stack, and the references panel.
type navigator struct {
	// root is the repository's top folder, that diff paths are relative to;
	// "" when navigation is off.
	root string
	// index is the last index built; results delivers a new one.
	index   *navigate.Index
	results chan indexResult
	cancel  context.CancelFunc
	// unavailable says why there is no index, once that is known.
	unavailable string
	// prepare, when set, makes root ready before indexing: the worktree of a
	// pull request that is not checked out. hold, set with it, makes it
	// ready for an agent and keeps it at the pull request's head until
	// released.
	prepare func() error
	hold    func() (release func(), err error)
	// waiting, set with them, says preparing waits for an agent reading
	// the worktree at the commit before; waited is what the status says.
	waiting func() bool
	waited  bool

	history codeview.History
	// sources keeps the files outside the diff that were opened, so going
	// back to one does not read it again.
	sources map[string]*review.File
	// rangeNotes are the notes on selected lines, to place on the files
	// opened; nil places none.
	rangeNotes func() []review.RangeNote

	panel      *fixedHeight
	panelTitle *widget.Text
	list       *widget.List
	panelOpen  bool
}

type indexResult struct {
	index *navigate.Index
	err   error
}

// fixedHeight wraps a container, reporting a fixed preferred height: a list
// otherwise asks for room for every entry and pushes the code off screen.
// A resizable one is a pane under the code whose top edge can be dragged.
type fixedHeight struct {
	*widget.Container
	height int

	resizable bool
	// grab is how far down from the top edge a drag can start; minimum is
	// the lowest it can be made.
	grab    int
	minimum int
	// keepCode is how much of the window above is never covered.
	keepCode    int
	dragging    bool
	dragStart   int
	heightStart int
	hovering    bool
	// scale sizes the grip; theme colours it, the app's own, so it follows
	// a change.
	scale float64
	theme *themes.Theme
}

// newResizable is a pane under the code with a draggable top edge. Its
// height lasts while the tool runs, so closing and opening it keeps it.
func newResizable(container *widget.Container, height int, scale float64, theme *themes.Theme) *fixedHeight {
	return &fixedHeight{
		Container: container,
		height:    height,
		resizable: true,
		scale:     scale,
		theme:     theme,
		grab:      int(6 * scale),
		minimum:   int(80 * scale),
		keepCode:  int(160 * scale),
	}
}

func (wrapper *fixedHeight) PreferredSize() (int, int) {
	width, _ := wrapper.Container.PreferredSize()
	return width, wrapper.height
}

// Update drags the top edge before the panel's own widgets see the mouse.
func (wrapper *fixedHeight) Update(updateObject *widget.UpdateObject) {
	if wrapper.resizable {
		wrapper.resize(updateObject)
	}
	wrapper.Container.Update(updateObject)
}

func (wrapper *fixedHeight) resize(updateObject *widget.UpdateObject) {
	rect := wrapper.GetWidget().Rect
	cursorX, cursorY := ebiten.CursorPosition()
	onEdge := cursorX >= rect.Min.X && cursorX < rect.Max.X && cursorY >= rect.Min.Y && cursorY < rect.Min.Y+wrapper.grab
	if onEdge && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		wrapper.dragging, wrapper.dragStart, wrapper.heightStart = true, cursorY, wrapper.height
	}
	if wrapper.dragging {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			wrapper.dragging = false
		} else {
			height := wrapper.heightStart + wrapper.dragStart - cursorY
			if parent := wrapper.GetWidget().Parent(); parent != nil {
				height = min(height, parent.Rect.Dy()-wrapper.keepCode)
			}
			height = max(height, wrapper.minimum)
			if height != wrapper.height {
				wrapper.height = height
				updateObject.RelayoutRequested = true
			}
		}
	}
	// Every tick: the UI puts the cursor back to the arrow on each update.
	wrapper.hovering = onEdge || wrapper.dragging
	if wrapper.hovering {
		input.SetCursorShape(input.CURSOR_NSRESIZE)
	}
}

// sideWidth wraps the left column, reporting a width the reviewer sets by
// dragging the gap to its right. The gap belongs to no widget, so a drag
// there takes nothing from the list's scrollbar or the code.
type sideWidth struct {
	*widget.Container
	width int
	// gap is the space to the right where a drag starts; minimum the
	// narrowest it gets; keepCode how much of the window it leaves.
	gap        int
	minimum    int
	keepCode   int
	dragging   bool
	dragStart  int
	widthStart int
	hovering   bool
	// scale sizes the grip; theme colours it, the app's own, so it follows
	// a change.
	scale float64
	theme *themes.Theme
}

func newSideWidth(container *widget.Container, width int, gap int, scale float64, theme *themes.Theme) *sideWidth {
	return &sideWidth{
		Container: container,
		width:     width,
		gap:       gap,
		scale:     scale,
		theme:     theme,
		minimum:   int(160 * scale),
		keepCode:  int(400 * scale),
	}
}

func (wrapper *sideWidth) PreferredSize() (int, int) {
	_, height := wrapper.Container.PreferredSize()
	return wrapper.width, height
}

// Update drags the right edge before the column's own widgets see the
// mouse.
func (wrapper *sideWidth) Update(updateObject *widget.UpdateObject) {
	rect := wrapper.GetWidget().Rect
	cursorX, cursorY := ebiten.CursorPosition()
	onEdge := cursorY >= rect.Min.Y && cursorY < rect.Max.Y && cursorX >= rect.Max.X && cursorX < rect.Max.X+wrapper.gap
	if onEdge && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		wrapper.dragging, wrapper.dragStart, wrapper.widthStart = true, cursorX, wrapper.width
	}
	if wrapper.dragging {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			wrapper.dragging = false
		} else {
			width := wrapper.widthStart + cursorX - wrapper.dragStart
			if parent := wrapper.GetWidget().Parent(); parent != nil {
				width = min(width, parent.Rect.Dx()-wrapper.keepCode)
			}
			width = max(width, wrapper.minimum)
			if width != wrapper.width {
				wrapper.width = width
				updateObject.RelayoutRequested = true
			}
		}
	}
	wrapper.hovering = onEdge || wrapper.dragging
	if wrapper.hovering {
		input.SetCursorShape(input.CURSOR_EWRESIZE)
	}
	if !wrapper.dragging {
		wrapper.Container.Update(updateObject)
	}
}

// gripSize is how long and thick a drag grip is drawn, for an edge where a
// drag starts within reach pixels: long along the edge, thin across it.
func gripSize(reach int, scale float64) (float32, float32) {
	pixel := max(1, int(scale))
	return float32(reach*8 + 4*pixel), float32(max(2, reach/3) + pixel)
}

// Render draws a grip in the gap, brighter while the mouse is on it.
func (wrapper *sideWidth) Render(screen *ebiten.Image) {
	wrapper.Container.Render(screen)
	rect := wrapper.GetWidget().Rect
	shade := wrapper.theme.TickChecked
	if wrapper.hovering {
		shade = wrapper.theme.Dim
	}
	height, thickness := gripSize(wrapper.gap, wrapper.scale)
	x := float32(rect.Max.X) + (float32(wrapper.gap)-thickness)/2
	y := float32(rect.Min.Y) + (float32(rect.Dy())-height)/2
	vector.DrawFilledRect(screen, x, y, thickness, height, shade, false)
}

// Render draws a grip on the top edge of a resizable panel, brighter while
// the mouse is on it.
func (wrapper *fixedHeight) Render(screen *ebiten.Image) {
	wrapper.Container.Render(screen)
	if !wrapper.resizable {
		return
	}
	rect := wrapper.GetWidget().Rect
	shade := wrapper.theme.TickChecked
	if wrapper.hovering {
		shade = wrapper.theme.Dim
	}
	width, thickness := gripSize(wrapper.grab, wrapper.scale)
	x := float32(rect.Min.X) + (float32(rect.Dx())-width)/2
	y := float32(rect.Min.Y) + (float32(wrapper.grab)-thickness)/2
	vector.DrawFilledRect(screen, x, y, width, thickness, shade, false)
}

func (app *app) newNavigator(directory string, face *text.Face) {
	navigator := &navigator{results: make(chan indexResult, 1), sources: map[string]*review.File{}}
	app.navigator = navigator
	command := exec.Command("git", "rev-parse", "--show-toplevel")
	command.Dir = directory
	output, err := command.Output()
	if err != nil {
		navigator.unavailable = "Go navigation is off: the repository's top folder is unknown"
		return
	}
	navigator.root = strings.TrimSpace(string(output))

	theme := app.theme
	scale := app.scale
	navigator.panelTitle = widget.NewText(
		widget.TextOpts.Text("", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	navigator.list = app.newReferenceList(face)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
		)),
	)
	container.AddChild(navigator.panelTitle, navigator.list)
	navigator.panel = newResizable(container, int(240*scale), scale, &app.theme)
}

// startIndexing type-checks the module in the background, the changed Go
// files read as the review shows them. A build already under way is
// dropped; the previous index serves until the new one is ready.
func (app *app) startIndexing(reviewed *review.Review) {
	navigator := app.navigator
	if navigator.root == "" {
		return
	}
	if navigator.cancel != nil {
		navigator.cancel()
	}
	overlay := map[string][]byte{}
	for _, file := range reviewed.Files {
		if file.Diff.Status == diff.DeletedFile || !strings.HasSuffix(file.Diff.NewPath, ".go") {
			continue
		}
		_, newSide := file.Diff.Sides()
		overlay[filepath.Join(navigator.root, filepath.FromSlash(file.Diff.NewPath))] = []byte(newSide.Source)
	}
	ctx, cancel := context.WithCancel(context.Background())
	navigator.cancel = cancel
	results := make(chan indexResult, 1)
	navigator.results = results
	root, prepare := navigator.root, navigator.prepare
	if navigator.index == nil {
		app.view.SetStatus("indexing Go code…")
	}
	go func() {
		if prepare != nil {
			if err := prepare(); err != nil {
				if ctx.Err() == nil {
					results <- indexResult{err: err}
				}
				return
			}
		}
		directory, err := navigate.ModuleDirectory(root)
		if err != nil {
			results <- indexResult{err: err}
			return
		}
		index, err := navigate.Load(ctx, directory, root, overlay)
		if ctx.Err() != nil {
			return // superseded
		}
		results <- indexResult{index: index, err: err}
	}()
}

// navigationWaits says the index waits for an agent to finish.
const navigationWaits = "Go navigation waits for the AI agent to finish reading the pull request"

// pollIndex takes a finished index, once, on the UI's goroutine.
func (app *app) pollIndex() {
	navigator := app.navigator
	// After a push the worktree moves only once an agent reading it is
	// done, and the index waits with it: say why navigation is slow. With
	// no worktree in use any more, nothing waits, and the status says so.
	if waiting := navigator.waiting != nil && navigator.waiting(); waiting != navigator.waited {
		navigator.waited = waiting
		switch {
		case waiting:
			app.view.SetStatus(navigationWaits)
		case navigator.index == nil:
			app.view.SetStatus("indexing Go code…")
		default:
			app.view.SetStatus("")
		}
	}
	select {
	case result := <-navigator.results:
		switch {
		case errors.Is(result.err, navigate.ErrNoModule):
			navigator.unavailable = "Go navigation is off: this is not a Go module"
			app.view.SetStatus("")
		case result.err != nil:
			navigator.unavailable = "Go navigation failed: " + result.err.Error()
			app.view.SetStatus("Go navigation failed")
		default:
			navigator.index, navigator.unavailable = result.index, ""
			app.view.SetStatus("")
		}
	default:
	}
}

// navigate answers a Ctrl+click: the definition, or the references.
func (app *app) navigate(request codeview.Request) {
	navigator := app.navigator
	if navigator.index == nil {
		message := navigator.unavailable
		switch {
		case message != "":
		case navigator.waited:
			message = navigationWaits
		default:
			message = "Still indexing Go code — try again in a moment"
		}
		app.view.Notify(message)
		return
	}
	if request.References {
		references, name, ok := navigator.index.References(request.Path, request.Line, request.Column)
		if !ok {
			app.view.Notify("No Go identifier there")
			return
		}
		app.showReferences(name, references)
		return
	}
	location, name, ok := navigator.index.Definition(request.Path, request.Line, request.Column)
	if !ok {
		app.view.Notify("No definition in source there")
		return
	}
	if app.jump(location) {
		app.view.Notify("Definition of " + name)
	}
}

// hover says whether a Ctrl+click at a place would navigate: on anything
// with a definition in source, or with Shift for references, on anything
// that names something.
func (app *app) hover(request codeview.Request) (int, int, bool) {
	index := app.navigator.index
	if index == nil {
		return 0, 0, false
	}
	start, length, defined, ok := index.Identifier(request.Path, request.Line, request.Column)
	return start, length, ok && (defined || request.References)
}

// jump shows a location, remembering where the view was for going back: in
// the review when the file is in the diff, else the file read-only.
func (app *app) jump(location navigate.Location) bool {
	navigator := app.navigator
	place := app.view.Place()
	for index, file := range app.view.Review().Files {
		if file.Diff.Status != diff.DeletedFile && file.Diff.NewPath == location.Path {
			app.pushPlace(place)
			app.view.ShowReviewLine(index, location.Line, location.Column, location.Length)
			return true
		}
	}
	source, err := navigator.source(location.Path)
	if err != nil {
		app.view.Notify("Cannot open " + location.Path + ": " + err.Error())
		return false
	}
	app.pushPlace(place)
	app.view.ShowSourceLine(source, location.Line, location.Column, location.Length)
	return true
}

// source reads a file outside the diff, once.
func (navigator *navigator) source(path string) (*review.File, error) {
	if file, ok := navigator.sources[path]; ok {
		return file, nil
	}
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(navigator.root, filepath.FromSlash(path))
	}
	content, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	file := review.Source(path, string(content))
	if navigator.rangeNotes != nil {
		file.PlaceRangeNotes(navigator.rangeNotes())
	}
	navigator.sources[path] = file
	return file, nil
}

// goBack returns to where the view was before the last jump.
func (app *app) goBack() {
	place, ok := app.navigator.history.Back(app.view.Place())
	if !ok {
		app.view.Notify("Nothing to go back to")
		return
	}
	app.view.Restore(place)
	app.showBack()
}

// goForward returns to where the last go back came from.
func (app *app) goForward() {
	place, ok := app.navigator.history.Forward(app.view.Place())
	if !ok {
		app.view.Notify("Nothing to go forward to")
		return
	}
	app.view.Restore(place)
	app.showBack()
}

// pushPlace remembers a place a jump leaves.
func (app *app) pushPlace(place codeview.Place) {
	app.navigator.history.Push(place)
	app.showBack()
}

// showBack shows in the header which ways there are to go.
func (app *app) showBack() {
	app.view.SetHistory(app.navigator.history.Ways())
}

// forgetPlaces drops the back stack and the files read, as after a reload,
// when places in the old review no longer mean the same code.
func (app *app) forgetPlaces() {
	app.navigator.history.Clear()
	app.navigator.sources = map[string]*review.File{}
	app.showBack()
}

func (app *app) showReferences(name string, references []navigate.Reference) {
	navigator := app.navigator
	title := fmt.Sprintf("%d references to %s — click one to go there, Escape closes", len(references), name)
	if len(references) > maxReferences {
		title = fmt.Sprintf("%d references to %s, the first %d listed — Escape closes", len(references), name, maxReferences)
		references = references[:maxReferences]
	}
	if len(references) == 1 {
		title = fmt.Sprintf("1 reference to %s — Escape closes", name)
	}
	navigator.panelTitle.Label = title
	entries := make([]any, len(references))
	for index, reference := range references {
		entries[index] = reference
	}
	navigator.list.SetEntries(entries)
	if !navigator.panelOpen {
		app.right.AddChild(navigator.panel)
		navigator.panelOpen = true
	}
}

// closeReferences closes the references panel.
func (app *app) closeReferences() {
	navigator := app.navigator
	app.right.RemoveChild(navigator.panel)
	navigator.panelOpen = false
}

func (app *app) newReferenceList(face *text.Face) *widget.List {
	return app.newList(face, 0,
		func(entry any) string {
			reference := entry.(navigate.Reference)
			return fmt.Sprintf("%s:%d   %s", reference.Path, reference.Line, strings.TrimSpace(reference.Text))
		},
		func(entry any) {
			app.jump(entry.(navigate.Reference).Location)
		},
		widget.ListOpts.AllowReselect(),
	)
}
