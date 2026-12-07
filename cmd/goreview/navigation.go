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
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/review"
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
	// pull request that is not checked out.
	prepare func() error

	history codeview.History
	// sources keeps the files outside the diff that were opened, so going
	// back to one does not read it again.
	sources map[string]*review.File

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
type fixedHeight struct {
	*widget.Container
	height int
}

func (wrapper *fixedHeight) PreferredSize() (int, int) {
	width, _ := wrapper.Container.PreferredSize()
	return width, wrapper.height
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

	theme := codeview.DarkTheme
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
	navigator.panel = &fixedHeight{Container: container, height: int(240 * scale)}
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

// pollIndex takes a finished index, once, on the UI's goroutine.
func (app *app) pollIndex() {
	navigator := app.navigator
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
		if message == "" {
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
