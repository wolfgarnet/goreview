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
	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/session"
)

// pullRequest is the pull request under review in goreview pr.
type pullRequest struct {
	client github.Client
	// stepped is the ID of the thread last stepped to with . or ,.
	stepped string
	// folder is goreview's folder in git's common directory.
	folder string
	// opened is the pull request on show; its number is 0 when none is
	// yet, as when the branch has none and the list is open.
	opened github.Opened
	// checkout is the repository's top folder; worktree is used instead
	// when the checkout is not at the pull request's head.
	checkout string
	worktree *github.Worktree
	// seen is the head recorded as last reviewed, moved on the first check
	// after a new head is on show.
	seen string
	// places is the file shown in each pull request left this session.
	places map[int]string
	// fetching delivers a pull request being opened in the background,
	// with the window blocked by fetchBlock.
	fetching       chan fetchResult
	fetchingNumber int
	fetchBlock     *coreframe.Block
	// detected says the pull request was found for the branch reviewed
	// with plain goreview (github.detect): it adds its header, threads and
	// checks, and leaves the diff, navigation and last review alone.
	detected bool
	// discussion is the threads and checks, once read; reading delivers a
	// read under way; placed is each review file's threads on their lines.
	discussion    github.Discussion
	hasDiscussion bool
	reading       chan discussionResult
	placed        map[*review.File][]placedThread
	// threads are the threads on show, by their annotation's key.
	threads map[string]github.Thread
	// viewed are the files goreview marks viewed on GitHub.
	viewed viewMarks

	banner      *widget.Text
	description *widgets.FixedHeight
	area        *widget.TextArea
	open        bool
	list        *pullList
}

type fetchResult struct {
	opened github.Opened
	err    error
	// reload says it was read again for a reload, not to switch to it.
	reload bool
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

// usePull puts goreview pr on show: the header line above the code, the
// description panel, navigation at the pull request's head, and the list,
// open from the start when there is no pull request yet.
func (app *app) usePull(directory string, folder string, opened github.Opened, detected bool, face *text.Face) {
	theme := app.theme
	scale := app.scale
	pull := &pullRequest{
		client:   github.Client{Directory: directory},
		folder:   folder,
		opened:   opened,
		checkout: app.navigator.root,
		worktree: github.NewWorktree(directory, folder, opened.Pull.Number),
		places:   map[int]string{},
		detected: detected,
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
		widget.TextAreaOpts.SliderParams(app.kit.SliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		widget.TextAreaOpts.FontFace(face),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
		)),
	)
	container.AddChild(title, pull.area)
	pull.description = widgets.NewResizable(container, int(320*scale), scale, &app.theme.Theme)

	app.newPullList(face)
	app.newSendPanel(face)
	app.newReplyEditor(face)
	app.newDiscussionPanel(face)
	app.view.OnSendReview = app.openSend
	app.view.OnDescription = app.toggleDescription
	app.view.OnDiscussion = app.toggleDiscussion
	app.view.OnStepThread = app.stepThread
	app.view.ExtraHelp = []codeview.HelpKey{{Key: "p", Label: "pull requests"}, {Key: "i", Label: "description"}, {Key: "d", Label: "discussion"}, {Key: ", .", Label: "unresolved threads"}, {Key: "t", Label: "threads"}, {Key: "ctrl+s", Label: "send review"}}
	app.showPull()
	if opened.Pull.Number == 0 {
		app.openPullList()
	}
}

// showDescription shows the pull request's description, if one is open.
func (app *app) showDescription() {
	pull := app.pull
	if pull.opened.Pull.Number == 0 {
		return
	}
	body := markdown.Render(pull.opened.Pull.Body, app.markdownStyle())
	if body == "" {
		body = "No description."
	}
	pull.area.SetText(body)
}

// showPull shows what was last read of the pull request.
func (app *app) showPull() {
	pull := app.pull
	if pull.opened.Pull.Number == 0 {
		pull.banner.Label = "No pull request for this branch · p lists the open ones"
		pull.area.SetText("No pull request open.")
		app.rangeTitle = "no pull request"
		return
	}
	pull.hasDiscussion = false
	app.showBanner()
	app.showDescription()
	app.readDiscussion()
	if pull.detected {
		return
	}
	app.rangeTitle = pull.opened.Pull.Name()
	app.loader.Arguments = pull.opened.Arguments()
	pull.seen = github.Seen(pull.client.Directory, pull.opened.Pull.Number)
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
	var hold func() (func(), error)
	var waiting func() bool
	if !github.AtHead(pull.checkout, pull.opened.Head) {
		worktree, head := pull.worktree, pull.opened.Head
		root = worktree.Path
		prepare = func() error { return worktree.Prepare(head) }
		hold = func() (func(), error) { return worktree.Hold(head) }
		waiting = worktree.Waiting
	}
	if root != navigator.root {
		// Locations are under the root: an index of the other one would
		// send the reviewer to the wrong files.
		navigator.index = nil
		navigator.sources = map[string]*review.File{}
	}
	navigator.root, navigator.prepare, navigator.hold, navigator.waiting = root, prepare, hold, waiting
}

// withSince offers "since last review" in a pull request's commit picker,
// when it was last reviewed at another head than the one on show.
func (app *app) withSince(commitRange session.Range) session.Range {
	pull := app.pull
	if pull == nil || pull.opened.Pull.Number == 0 || pull.detected {
		return commitRange
	}
	if seen := github.Seen(pull.client.Directory, pull.opened.Pull.Number); seen != "" && seen != pull.opened.Head {
		commitRange.Since = seen
	}
	return commitRange
}

// sinceArguments are the diff arguments from the head last reviewed to the
// head on show.
func (app *app) sinceArguments() []string {
	return []string{app.picker.commitRange.Since + ".." + app.pull.opened.Head}
}

// markSeen records the head on show as last reviewed, on the first check
// after it is on show.
func (app *app) markSeen() {
	pull := app.pull
	if pull == nil || pull.opened.Pull.Number == 0 || pull.detected || pull.seen == pull.opened.Head {
		return
	}
	if err := github.MarkSeen(pull.client.Directory, pull.opened.Pull.Number, pull.opened.Head); err != nil {
		app.notices.SetProblem("Not saved: " + err.Error())
		return
	}
	pull.seen = pull.opened.Head
}

// refreshPull reads the pull request again and fetches it in the
// background, the window blocked meanwhile; pollPull then reloads.
func (app *app) refreshPull() {
	pull := app.pull
	if pull.fetching != nil {
		app.notices.Notify(fmt.Sprintf("Still fetching #%d", pull.fetchingNumber))
		return
	}
	app.fetchPull(pull.opened.Pull.Number, true)
}

// fetchPull reads and fetches a pull request in the background, for a
// reload or to switch to it, and blocks the window until it is in.
func (app *app) fetchPull(number int, reload bool) {
	pull := app.pull
	results := make(chan fetchResult, 1)
	pull.fetching, pull.fetchingNumber = results, number
	pull.fetchBlock = app.window.Block(fmt.Sprintf("Fetching #%d", number), coreframe.BlockOptions{Cancel: func() {
		app.cancelFetch()
		app.notices.Notify("Cancelled")
	}})
	client := pull.client
	go func() {
		opened, err := github.Open(client, strconv.Itoa(number))
		results <- fetchResult{opened: opened, err: err, reload: reload}
	}()
}

// finishRefresh reloads with a pull request read again: it says when the
// author pushed.
func (app *app) finishRefresh(result fetchResult) {
	pull := app.pull
	if result.err != nil {
		app.notices.SetProblem("Reload failed: " + result.err.Error())
		return
	}
	moved := ""
	if result.opened.Head != pull.opened.Head {
		moved = fmt.Sprintf("New push: %s → %s", shortCommit(pull.opened.Head), shortCommit(result.opened.Head))
	}
	pull.opened = result.opened
	app.showPull()
	app.reloadReview(moved)
}

// cancelFetch drops a fetch under way: its result is ignored when it comes.
func (app *app) cancelFetch() {
	if app.pull != nil {
		app.pull.fetching = nil
	}
}

// switchPull opens another pull request: fetched in the background, then
// swapped in by pollPull. The review on show stays until then.
func (app *app) switchPull(number int) {
	pull := app.pull
	if pull.fetching != nil {
		app.notices.Notify(fmt.Sprintf("Still fetching #%d", pull.fetchingNumber))
		return
	}
	if number == pull.opened.Pull.Number {
		// Not closed here: this may run inside the UI's update.
		app.notices.Notify(fmt.Sprintf("#%d is the one open", number))
		return
	}
	app.fetchPull(number, false)
}

// pollPull takes a pull request fetched in the background, on the UI's
// goroutine.
func (app *app) pollPull() {
	pull := app.pull
	if pull == nil || pull.fetching == nil {
		return
	}
	select {
	case result := <-pull.fetching:
		pull.fetching = nil
		app.window.EndBlock(pull.fetchBlock)
		if result.reload {
			app.finishRefresh(result)
			return
		}
		if result.err != nil {
			app.notices.SetProblem(fmt.Sprintf("Opening #%d failed: %s", pull.fetchingNumber, result.err.Error()))
			return
		}
		app.applyPull(result.opened)
	default:
	}
}

// applyPull swaps a fetched pull request in, the way reload swaps a review:
// it loads first, so a failure leaves everything as it was.
func (app *app) applyPull(opened github.Opened) {
	pull := app.pull
	arguments := opened.Arguments()
	commitRange, err := session.Commits(app.loader.Directory, arguments)
	if err != nil {
		app.notices.SetProblem(fmt.Sprintf("Opening #%d failed: %s", opened.Pull.Number, err.Error()))
		return
	}
	next := *app.loader
	next.Arguments, next.Selected = arguments, nil
	reviewed, _, err := next.Load(nil)
	if err != nil {
		app.notices.SetProblem(fmt.Sprintf("Opening #%d failed: %s", opened.Pull.Number, err.Error()))
		return
	}

	if number := pull.opened.Pull.Number; number != 0 {
		if index := app.view.FileIndex(); index >= 0 && index < len(app.view.Review().Files) {
			pull.places[number] = app.view.Review().Files[index].Diff.Path()
		}
	}
	if opened.Pull.Number != pull.opened.Pull.Number {
		// The marks are another pull request's files. One on its way still
		// lands, on the channel it was given.
		pull.viewed = viewMarks{}
	}
	pull.opened, pull.detected = opened, false
	pull.worktree = github.NewWorktree(pull.client.Directory, pull.folder, opened.Pull.Number)
	*app.loader = next
	app.closePullList()
	if pull.open {
		app.closeDescription()
	}
	app.notices.SetProblem("")
	app.showPull()
	app.picker.choice = 0
	app.setRange(app.withSince(commitRange))
	app.showReview(reviewed)
	if len(reviewed.Files) > 0 {
		target := 0
		for index, file := range reviewed.Files {
			if file.Diff.Path() == pull.places[opened.Pull.Number] {
				target = index
			}
		}
		app.view.ShowFile(target)
	}
	app.notices.Notify("Reviewing " + opened.Pull.Name())
}

func shortCommit(commit string) string {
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
