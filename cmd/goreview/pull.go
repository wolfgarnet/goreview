package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
)

// pullRequest is the pull request under review, when goreview pr opened one.
type pullRequest struct {
	client github.Client
	opened github.Opened
	// checkout is the repository's top folder; worktree is used instead
	// when the checkout is not at the pull request's head.
	checkout string
	worktree *github.Worktree

	banner      *widget.Text
	description *fixedHeight
	area        *widget.TextArea
	open        bool
}

// openPull runs goreview pr: it prunes when asked, and otherwise reads and
// fetches the pull request. folder is goreview's folder in git's common
// directory.
func openPull(directory string, folder string, arguments []string) (github.Opened, bool, error) {
	flags := flag.NewFlagSet("pr", flag.ExitOnError)
	prune := flags.Bool("prune", false, "remove the worktrees and refs of pull requests no longer open")
	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: goreview [-C dir] [flags] pr [-prune] [number | url | branch]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(arguments); err != nil {
		return github.Opened{}, false, err
	}
	if flags.NArg() > 1 {
		flags.Usage()
		os.Exit(2)
	}
	client := github.Client{Directory: directory}
	if *prune {
		pruned, err := github.Prune(client, folder)
		for _, number := range pruned {
			fmt.Printf("Removed pull request #%d\n", number)
		}
		if err == nil && len(pruned) == 0 {
			fmt.Println("Nothing to remove: every pull request fetched is still open")
		}
		return github.Opened{}, true, err
	}
	opened, err := github.Open(client, flags.Arg(0))
	return opened, false, err
}

// failPull ends goreview pr with what went wrong and, where there is one,
// what to do instead.
func failPull(directory string, err error) {
	fmt.Fprintln(os.Stderr, "goreview: "+err.Error())
	if errors.Is(err, github.ErrNoPull) {
		fmt.Fprintln(os.Stderr, "\nGive the pull request's number (goreview pr 123), or review the branch without one:")
		fmt.Fprintln(os.Stderr, "  goreview "+github.DefaultBranch(directory)+"...HEAD")
	}
	os.Exit(1)
}

// usePull puts a pull request on show: the header line above the code,
// the description panel, and navigation at the pull request's head.
func (app *app) usePull(directory string, folder string, opened github.Opened, face *text.Face) {
	theme := codeview.DarkTheme
	scale := app.scale
	pull := &pullRequest{
		client:   github.Client{Directory: directory},
		opened:   opened,
		checkout: app.navigator.root,
		worktree: github.NewWorktree(directory, folder, opened.Pull.Number),
	}
	app.pull = pull

	pull.banner = widget.NewText(
		widget.TextOpts.Text("", face, theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(12 * scale), Right: int(12 * scale), Top: int(5 * scale), Bottom: int(5 * scale)}),
	)
	bar := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Bottom: int(2 * scale)}),
		)),
	)
	bar.AddChild(pull.banner)
	app.banner.AddChild(bar)

	title := widget.NewText(
		widget.TextOpts.Text("Description — i or Escape closes", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	background := image.NewNineSliceColor(theme.Background)
	pull.area = widget.NewTextArea(
		widget.TextAreaOpts.ContainerOpts(widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(0, int(60*scale)))),
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(app.sliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		widget.TextAreaOpts.FontFace(face),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(false),
	)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
		)),
	)
	container.AddChild(title, pull.area)
	pull.description = &fixedHeight{Container: container, height: int(320 * scale)}

	app.view.OnDescription = app.toggleDescription
	app.showPull()
}

// showPull shows what was last read of the pull request.
func (app *app) showPull() {
	pull := app.pull
	app.rangeTitle = pull.opened.Pull.Name()
	app.loader.Arguments = pull.opened.Arguments()
	pull.banner.Label = pull.opened.Pull.Header() + "   ·   i: description"
	body := pull.opened.Pull.Body
	if body == "" {
		body = "No description."
	}
	pull.area.SetText(body)
	app.placeNavigation()
}

// placeNavigation points navigation and the AI agent at the pull request's
// head: the checkout when it is there, else the worktree, made when the
// index is built.
func (app *app) placeNavigation() {
	pull, navigator := app.pull, app.navigator
	if pull.checkout == "" {
		return // navigation is off
	}
	root := pull.checkout
	var prepare func() error
	if !github.AtHead(pull.checkout, pull.opened.Head) {
		worktree, head := pull.worktree, pull.opened.Head
		root = worktree.Path
		prepare = func() error { return worktree.Prepare(head) }
	}
	if root != navigator.root {
		// Locations are under the root: an index of the other one would
		// send the reviewer to the wrong files.
		navigator.index = nil
		navigator.sources = map[string]*review.File{}
	}
	navigator.root, navigator.prepare = root, prepare
}

// refreshPull reads the pull request again and fetches it, before a reload.
// It says what a new push moved the head from and to, or "".
func (app *app) refreshPull() (string, error) {
	pull := app.pull
	opened, err := github.Open(pull.client, strconv.Itoa(pull.opened.Pull.Number))
	if err != nil {
		return "", err
	}
	moved := ""
	if opened.Head != pull.opened.Head {
		moved = fmt.Sprintf("New push: %s → %s", short(pull.opened.Head), short(opened.Head))
	}
	pull.opened = opened
	app.showPull()
	return moved, nil
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// toggleDescription opens or closes the description panel under the code.
func (app *app) toggleDescription() {
	pull := app.pull
	if pull.open {
		app.closeDescription()
		return
	}
	app.right.AddChild(pull.description)
	pull.open = true
}

func (app *app) closeDescription() {
	app.right.RemoveChild(app.pull.description)
	app.pull.open = false
}

// descriptionOpen says whether Escape has the description to close.
func (app *app) descriptionOpen() bool {
	return app.pull != nil && app.pull.open
}
