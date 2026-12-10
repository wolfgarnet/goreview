// Command goreview shows a git diff file by file, whole, with each change
// checkable as reviewed.
//
//	goreview [-C dir] [git diff arguments]
//	goreview [-C dir] pr [-prune] [number | url | branch]
//
// The arguments go to git diff unchanged: none compares the working tree to
// HEAD (staged work included), "master...HEAD" shows a branch, "HEAD~3" the
// last three commits. Press r to run the diff again.
//
// pr reviews a GitHub pull request, read through the gh command and fetched
// into refs/goreview/; with no number, the current branch's. A revision
// named pr is reached with goreview -- pr.
//
// Checks are saved as they are made, in the repository's .git/goreview/,
// keyed by each change's content: a change that is the same in a later
// revision stays checked, and one that differs comes back unchecked.
//
// c writes a note on a change and m exports every note as Markdown to the
// repository's .git/goreview/notes.md; -export prints them instead of
// opening a window.
//
// Settings come from ~/.config/goreview/config.yaml and the repository's
// .goreview.yaml, the repository's winning; see the README.
package main

import (
	"errors"
	"flag"
	"fmt"
	stdimage "image"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/coreframe/clip"
	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/keys"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/coreframe/notice"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/session"
	"github.com/wolfgarnet/goreview/store"
	"github.com/wolfgarnet/goreview/themes"
)

func main() {
	directory := flag.String("C", ".", "repository to review")
	fontSize := flag.Float64("fontsize", 0, "code font size, before HiDPI scaling (default from the configuration, else 14)")
	exportOnly := flag.Bool("export", false, "print the notes as Markdown and exit, without opening a window")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: goreview [-C dir] [-fontsize n] [-export] [git diff arguments]")
		fmt.Fprintln(os.Stderr, "       goreview [-C dir] [-fontsize n] [-export] pr [-prune] [number | url | branch]")
		flag.PrintDefaults()
	}
	flag.Parse()

	layers, err := config.Layers(*directory)
	if err != nil {
		log.Fatal(err)
	}
	settings, report, err := config.Load(layers)
	if err != nil {
		log.Fatal(err)
	}
	for _, warning := range report.Warnings {
		fmt.Fprintln(os.Stderr, "goreview: "+warning)
	}
	if *fontSize > 0 {
		settings.Display.FontSize = *fontSize
	}

	checksPath, err := store.Locate(*directory)
	if err != nil {
		log.Fatal(err)
	}
	checks, err := store.Open(checksPath)
	if err != nil {
		log.Fatal(err.Error() + "\n(move the file aside to start with no checks)")
	}
	loader := &session.Loader{
		Directory: *directory,
		Arguments: flag.Args(),
		Scope:     settings.Scope(),
		Checks:    checks,
		Notes:     checks,
		Generated: settings.Generated,
	}
	title := "HEAD"
	if len(flag.Args()) > 0 {
		title = strings.Join(flag.Args(), " ")
	}
	folder := filepath.Dir(checksPath)
	// pull is the pull request to review in goreview pr: zero, with the
	// list open, when the branch has none.
	var pull *github.Opened
	if flag.NArg() > 0 && flag.Arg(0) == "pr" && !afterTerminator() {
		opened, pruned, err := openPull(*directory, folder, flag.Args()[1:])
		if err != nil && !(errors.Is(err, github.ErrNoPull) && !*exportOnly) {
			failPull(*directory, err)
		}
		if pruned {
			return
		}
		pull = &opened
		loader.Arguments = opened.Arguments()
		title = opened.Pull.Name()
	}
	var reviewed *review.Review
	if pull != nil && pull.Pull.Number == 0 {
		reviewed = review.New(nil)
	} else if reviewed, _, err = loader.Load(nil); err != nil {
		log.Fatal(err)
	}
	if *exportOnly {
		fmt.Print(export.Markdown(reviewed, title))
		return
	}

	scale := ebiten.Monitor().DeviceScaleFactor()
	source, err := fonts.Source(0)
	if err != nil {
		log.Fatal(err)
	}
	codeFace := &text.GoTextFace{Source: source, Size: settings.Display.FontSize * scale}
	listFace := text.Face(&text.GoTextFace{Source: source, Size: (settings.Display.FontSize - 1) * scale})

	// The one place a theme is picked; the settings were checked as they
	// loaded, so it is there.
	theme, err := settings.Theme()
	if err != nil {
		log.Fatal(err)
	}
	viewSettings := codeview.Settings{
		Folds:    codeview.FoldSettings{Context: settings.Context.Lines, Minimum: settings.Fold.Minimum},
		TabWidth: settings.Display.TabWidth,
		Split:    settings.Display.Layout == "split",
		Theme:    theme,
	}
	app := newApp(reviewed, codeFace, &listFace, scale, viewSettings)
	app.title, app.rangeTitle = title, title
	app.loader = loader
	app.exportPath = filepath.Join(folder, "notes.md")
	app.view.OnReload = app.reload
	app.face = &listFace
	app.newCommitPicker(&listFace)
	app.view.OnStepCommit = app.stepCommit
	agent, agentErr := ask.Choose(settings.AI.Agent, settings.AI.Command, exec.LookPath)
	app.newAskPanel(&listFace, agent.WithEnvironment(settings.AI.Environment), agentErr)
	app.view.OnAsk = app.startAsk
	app.clipboard = clip.Open()
	app.view.OnCopy = app.copyToClipboard
	app.newNavigator(*directory, &listFace)
	app.navigator.rangeNotes = func() []review.RangeNote { return app.view.Review().AllRangeNotes() }
	if pull != nil {
		app.usePull(*directory, folder, *pull, false, &listFace)
	} else if settings.GitHub.Detect {
		app.detectPull(*directory, folder, &listFace)
	}
	app.view.OnPullList = app.openPullList
	app.quick, app.explain = settings.AI.Quick, settings.AI.Explain
	app.settings = settings
	app.layers = layers
	app.markViewed = settings.GitHub.MarkViewed
	app.view.OnContextMenu = app.contextMenu
	app.newCommandLine(&listFace, store.RecentPath(checksPath))
	app.newGrouper(&listFace, checksPath)
	// After usePull, so a pull request's picker offers since last review.
	commitRange, err := session.Commits(*directory, loader.Arguments)
	if err != nil {
		log.Fatal(err)
	}
	app.setRange(app.withSince(commitRange))
	app.placeGroups(reviewed)
	app.view.OnNavigate = app.navigate
	app.view.OnBack = app.goBack
	app.view.OnForward = app.goForward
	app.view.OnHover = app.hover
	app.startIndexing(reviewed)

	app.applyChoice()
	if len(report.Warnings) > 0 {
		app.notices.SetProblem(strings.Join(report.Warnings, " · "))
	}
	ebiten.SetWindowSize(1600, 1000)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	err = ebiten.RunGame(app)
	app.stopAgents()
	if err != nil {
		log.Fatal(err)
	}
}

type app struct {
	ui *ebitenui.UI
	// effects draws the theme's effect over each frame.
	effects effects
	scale   float64
	view    *codeview.CodeView
	list    *widget.List
	entries []any
	// right holds the code view, and the note editor while it is open.
	right  *widget.Container
	editor *noteEditor
	search *searchBar
	// navigator owns Go navigation: the index, back stack, references panel.
	navigator *navigator
	// asker is the AI conversation panel.
	asker *askPanel
	// banner is the row above the code: the pull request's header, or empty.
	banner *widget.Container
	// blocks are the window waiting on work, oldest first: no input
	// reaches it while any is up. working is the work runBlocked waits
	// for.
	blocks  []*block
	working *work
	// notices are the footer's notice and problem; the code view draws
	// them.
	notices *notice.Board
	// overlays are drawn over the window, lowest first; escapes close
	// things on Escape, first taker first; keyTakers are the panels that
	// take typing; polls take what background work finished, each tick.
	overlays  []overlay
	escapes   []escapeHandler
	keyTakers []func() bool
	polls     []func()
	// palette is the theme in use; theme reads it, colour by colour, each
	// time a colour is used, so the window follows a switch. The view
	// keeps its own copy.
	palette themes.Theme
	theme   themes.Theme
	// kit makes widgets in the house style, coloured by theme.
	kit  widgets.Kit
	face *text.Face
	// commands is the command line Shift Shift opens.
	commands *commandLine
	// grouper shows the changes by group.
	grouper *grouper
	// quitting ends the program at the next update.
	quitting bool
	// quitArmed is when Escape last found nothing to close: a second press
	// soon after quits, so a double tap to close one thing does not.
	quitArmed time.Time
	// screenSize is the screen in pixels, as Layout last gave it.
	screenSize stdimage.Point
	// listCharacter is the width of a character in the lists' font.
	listCharacter float64
	// pull is the pull request under review, or nil.
	pull *pullRequest
	// sender is the panel that sends notes as a review, once a pull
	// request is in use.
	sender *sendPanel
	// markViewed marks files viewed on GitHub as they are checked.
	markViewed bool
	// replier is the row where a reply to a thread is written.
	replier *replyEditor
	// discussion lists the pull request's comments, reviews and threads.
	discussion *discussionPanel
	// detecting is the branch's pull request being looked up, for
	// github.detect.
	detecting *detecting
	// quick are the configured questions the context menu offers, and
	// explain what its Explain entries ask.
	quick   []config.Quick
	explain config.Explain
	// settings are the settings in use: from the files, then as changed in
	// the command line.
	settings config.Config
	// layers are the settings files for the repository under review, and
	// runSettings the keys the command line changed for this run.
	layers       []config.Layer
	runSettings  map[string]string
	settingsPage *settingsPage
	// themeEditor edits a theme of the reviewer's own.
	themeEditor *themeEditor
	// settingModal edits a setting over the page, nil when closed.
	settingModal *settingModal
	// helpPage lists every key, over the window.
	helpPage *helpPage
	// left holds the commit picker, when the range has one, and the files.
	left   *widget.Container
	picker *commitPicker
	loader *session.Loader
	// title names what is reviewed; rangeTitle the whole range given on the
	// command line; exportPath is where notes are written.
	title      string
	rangeTitle string
	exportPath string
	clipboard  *clip.Clipboard
	// tabWidth is the columns between tab stops, for editors.
	tabWidth int
	// following is set while the list is being moved to match the view, so
	// its selection handler does not send the view back.
	following bool
}

func newApp(reviewed *review.Review, codeFace *text.GoTextFace, listFace *text.Face, scale float64, viewSettings codeview.Settings) *app {
	result := &app{scale: scale, tabWidth: viewSettings.TabWidth}
	result.startTheme(viewSettings.Theme)

	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(result.theme.Background)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(int(6*scale), 0),
		)),
	)

	result.view = codeview.New(reviewed, codeFace, scale, viewSettings)
	result.notices = result.view.Notices
	result.list = result.newFileList(listFace)

	result.setEntries(reviewed)

	result.view.OnFileShown = func(index int) {
		if result.grouper != nil && result.grouper.byGroup {
			return // the list shows groups
		}
		result.following = true
		result.list.SetSelectedEntry(result.entries[index])
		result.following = false
	}
	result.view.OnProgress = func(file *review.File) {
		result.list.UpdateEntry(file)
		result.refreshGroups()
		result.markSeen()
		result.syncViewed(file)
	}

	result.right = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false, false, false, false, false}),
		)),
	)
	// Empty, the banner takes no room; a pull request fills it.
	result.banner = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
	)))
	result.right.AddChild(result.banner, result.view)
	result.runSettings = map[string]string{}
	result.newSettingsPage(listFace)
	result.newThemeEditor(listFace)
	result.newHelpPage(listFace)
	result.editor = result.newNoteEditor(listFace, notePlaceholder, func(note string) { result.finishNote(note, true) })
	result.view.OnEditNote = result.editNote
	result.view.OnEditRangeNote = result.editRangeNote
	result.view.OnEditOldNote = result.editOldNote
	result.view.OnNoteSelection = result.noteSelection
	result.search = newSearchBar(listFace, scale, result.theme, result.view.SetSearch, result.view.StepMatch)
	result.view.OnFind = result.find
	result.view.OnExport = result.exportNotes

	result.left = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			// The commit picker, By file or By group, the list.
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, true}),
		)),
	)
	result.left.AddChild(&widgets.FixedHeight{Container: widget.NewContainer()}, widget.NewContainer(), result.list)
	root.AddChild(widgets.NewSideWidth(result.left, int(380*scale), int(6*scale), scale, &result.theme.Theme))
	root.AddChild(result.right)
	// Tab is the text editors' own (it types a tab), not a move between
	// widgets: nothing in the window is reached by Tab.
	result.ui = &ebitenui.UI{Container: root, DisableDefaultFocus: true}
	result.registerOverlays()
	result.registerEscapes()
	result.registerKeyTakers()
	result.registerPolls()

	if len(result.entries) > 0 {
		result.list.SetSelectedEntry(result.entries[0])
		result.view.ShowFile(0)
	}
	return result
}

// copyToClipboard puts text on the clipboard and says so in the footer.
func (app *app) copyToClipboard(text string, description string) {
	if err := app.clipboard.Write(text); err != nil {
		app.notices.SetProblem(err.Error())
		return
	}
	app.notices.Notify("Copied " + description)
}

// setEntries fills the file list from a review.
func (app *app) setEntries(reviewed *review.Review) {
	app.entries = nil
	for _, file := range reviewed.Files {
		app.entries = append(app.entries, file)
	}
	if elsewhere := export.Elsewhere(reviewed); len(elsewhere) > 0 {
		app.entries = append(app.entries, &otherNotes{notes: elsewhere})
	}
	app.list.SetEntries(app.entries)
	app.placeGroups(reviewed)
}

// reload runs the diff again and swaps the result in, keeping the
// reviewer's place. The range's commits are listed again: the commit picked
// stays picked while it is in the range, else the whole range is reviewed.
// A failed reload leaves the review as it was.
func (app *app) reload() {
	pull := app.pull
	switch {
	case pull != nil && pull.opened.Pull.Number == 0:
		app.notices.Notify("No pull request open: p lists them")
	case pull != nil && !pull.detected:
		app.refreshPull() // reloads once fetched
	case pull != nil:
		app.refreshDetected()
		app.reloadReview("")
	default:
		app.reloadReview("")
	}
}

// reloadReview is reload's diff: moved says what a new push moved the
// pull request's head from and to, or "".
func (app *app) reloadReview(moved string) {
	commitRange, err := session.Commits(app.loader.Directory, app.loader.Arguments)
	if err != nil {
		app.notices.SetProblem("Reload failed: " + err.Error())
		return
	}
	changed := app.setRange(app.withSince(commitRange))
	app.loader.Selected = app.selectedArguments()
	previous := app.view.Review()
	if changed {
		previous = nil // another choice: nothing in it is new since the last
	}
	reviewed, summary, err := app.loader.Load(previous)
	if err != nil {
		app.notices.SetProblem("Reload failed: " + err.Error())
		return
	}
	app.notices.SetProblem("")
	app.showReview(reviewed)
	message := summary.String()
	if changed {
		message = "The commit picked is no longer in the range: reviewing all of it"
	}
	if moved != "" {
		message = moved + " · " + message
	}
	app.notices.Notify(message)
}

// showReview puts a freshly loaded review on show, keeping the reviewer's
// place by file path where it can.
func (app *app) showReview(reviewed *review.Review) {
	if app.asker.open {
		app.closeAsk()
	}
	app.resetAsk() // the change it was about may be gone
	app.setEntries(reviewed)
	app.forgetPlaces()
	app.view.SetReview(reviewed)
	if app.pull != nil {
		app.placeDiscussion()
	}
	app.startIndexing(reviewed)
	app.applyChoice()
}

func (app *app) newFileList(face *text.Face) *widget.List {
	app.listCharacter = text.Advance("x", *face)
	return app.kit.List(face, 0,
		func(entry any) string {
			switch entry := entry.(type) {
			case *otherNotes:
				return entry.label()
			case *groupRow:
				return groupLabel(entry, app.listMark)
			}
			return fileLabel(entry.(*review.File), app.listMark)
		},
		func(entry any) {
			if app.following {
				return
			}
			if row, ok := entry.(*groupRow); ok {
				app.pickGroupRow(row)
				return
			}
			if notes, ok := entry.(*otherNotes); ok {
				app.showOtherNotes(notes)
				app.selectShownFile()
				return
			}
			file := entry.(*review.File)
			if app.onFileBox() {
				app.view.ToggleFile(file)
				app.selectShownFile() // the box only checks
				return
			}
			for index, reviewed := range app.view.Review().Files {
				if reviewed == file {
					app.view.ShowFile(index)
				}
			}
		},
		widget.ListOpts.AllowReselect(),
		widget.ListOpts.EntryProcessBBCode(true), // the marks take their own colour
	)
}

// onFileBox says whether the mouse is on the box in front of a file in the
// list, the first fileBox columns after the entry's padding.
func (app *app) onFileBox() bool {
	x, _ := ebiten.CursorPosition()
	left := float64(app.list.GetWidget().Rect.Min.X) + widgets.EntryPadding*app.scale
	return float64(x) >= left-2*app.scale && float64(x) < left+fileBox*app.listCharacter
}

// fileBox is how many columns of a file's label are its box, "[x] ".
const fileBox = 4

// fileLabel is a file's line in the list: a done mark or its progress, a
// star when it has new changes still open, its status, and its path,
// shortened from the left to fit.
func fileLabel(file *review.File, mark func(text string) string) string {
	progress := fmt.Sprintf("%d/%d", file.Reviewed(), len(file.Changes))
	name := file.Diff.Path()
	const room = 30
	// Counted and cut in characters: a byte count would cut one in half.
	if utf8.RuneCountInString(name) > room {
		base := path.Base(name)
		directory := []rune(path.Dir(name))
		keep := max(0, room-utf8.RuneCountInString(base)-4)
		if len(directory) > keep {
			directory = append([]rune("..."), directory[len(directory)-keep:]...)
		}
		name = string(directory) + "/" + base
	}
	// A path is anyone's text: what reads as a colour tag stays text.
	name = markdown.Text(name, "")
	marker := " "
	if file.FreshOpen() > 0 {
		marker = "*"
	}
	if file.Generated != "" {
		name += " · gen"
	}
	box := "[ ] "
	switch {
	case len(file.Changes) == 0:
		box = "    "
	case file.Done():
		box = "[x] "
	case file.Reviewed() > 0:
		box = "[-] "
	}
	padding := strings.Repeat(" ", max(0, 5-len(progress)))
	return mark(box+progress) + padding + marker + " " + mark(file.Diff.Status.Letter()) + " " + name
}

// listMark colours a mark at the start of a list entry, in the colour the
// theme in use gives marks.
func (app *app) listMark(text string) string {
	return "[color=" + look.Format(app.palette.ListMark)[:7] + "]" + text + "[/color]"
}

// plain leaves a mark as it is, for labels read as text.
func plain(text string) string {
	return text
}

// registerPolls lists what takes background work's results, on the UI's
// goroutine. Every poll runs every tick, whatever the window is doing: a
// result can land under an overlay or the blocked screen, and work that
// ends a block always gets to end it.
func (app *app) registerPolls() {
	app.polls = []func(){
		app.pollIndex,
		app.pollPull,
		app.pollDiscussion,
		app.pollDetect,
		app.pollViewed,
		app.pollGroups,
		app.pollAsk,
		app.pollWork,
	}
}

func (app *app) Update() error {
	// Blocked when the tick began: a key pressed then was pressed at the
	// blocked screen, even when a poll ends the block now.
	blocked := app.shownBlock() != nil
	for _, poll := range app.polls {
		poll()
	}
	if blocked || app.shownBlock() != nil {
		// Loading: the window takes no input, so nothing the reviewer does
		// meanwhile lands when it is done.
		app.updateBlocked()
		return nil
	}
	if app.commands != nil && app.topOverlay() == nil {
		app.watchCommandKeys(app.takesKeys())
	}
	if top := app.topOverlay(); top != nil {
		// The window waits, but the polls ran.
		top.update()
		app.updateTextCursor()
		return nil
	}
	typing := app.takesKeys()
	if settingsKeyPressed() {
		app.openSettingsPage()
	}
	if !typing && helpKeyPressed() {
		app.openHelpPage()
	}
	if !typing && keys.ControlPressed(ebiten.KeyQ) {
		return ebiten.Termination // checks and notes are saved as made
	}
	if app.quitting || app.handleEscape() {
		return ebiten.Termination
	}
	app.updatePullList()
	app.updateSend()
	app.updateReply()
	app.updateEditor()
	app.discussionMenu()
	app.updateSearch()
	app.updateAsk()
	// The view's keys pause while typing goes to the note editor, the search
	// or the question.
	app.view.Suspended = typing
	app.ui.Update()
	app.updateTextCursor()
	return nil
}

func (app *app) Draw(screen *ebiten.Image) {
	var effect look.Effect
	if app.settings.Display.Effects {
		effect = app.palette.Effect
	}
	frame := app.effects.target(screen, effect)
	app.ui.Draw(frame)
	app.drawOverlays(frame)
	// Pinned over the overlays: one opened while blocked shows when the
	// block ends.
	app.drawBlocked(frame)
	app.effects.finish(screen, frame, effect, app.scale)
}

func (app *app) Layout(outsideWidth int, outsideHeight int) (int, int) {
	app.screenSize = stdimage.Pt(int(float64(outsideWidth)*app.scale), int(float64(outsideHeight)*app.scale))
	return app.screenSize.X, app.screenSize.Y
}

// afterTerminator says whether the arguments came after --, so a revision
// named pr is not taken for the pr command.
func afterTerminator() bool {
	consumed := len(os.Args) - 1 - flag.NArg()
	return consumed > 0 && os.Args[consumed] == "--"
}
