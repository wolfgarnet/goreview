// Command goreview shows a git diff file by file, whole, with each change
// checkable as reviewed.
//
//	goreview [-C dir] [git diff arguments]
//	goreview [-C dir] pr [-prune] [number | url | branch]
//	goreview [-C dir] browse [revision]
//
// The arguments go to git diff unchanged: none compares the working tree to
// HEAD (staged work included), "master...HEAD" shows a branch, "HEAD~3" the
// last three commits. Press r to run the diff again.
//
// pr reviews a GitHub pull request, read through the gh command and fetched
// into refs/goreview/; with no number, the current branch's. A revision
// named pr is reached with goreview -- pr.
//
// browse shows the repository to read: its files as a tree, at revision
// or in the working tree, each whole. B switches between it and a review
// of the uncommitted changes; in a review, B browses what is reviewed.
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
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/clip"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/dropdown"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/help"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/notice"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/browse"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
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
		fmt.Fprintln(os.Stderr, "       goreview [-C dir] [-fontsize n] browse [revision]")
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
	// browsed is the revision goreview browse starts at, "" for the
	// working tree; browsing says it was asked for.
	browsed, browsing, err := browseArguments(*directory)
	if err != nil {
		log.Fatal(err)
	}
	if browsing {
		loader.Arguments = nil // B reviews the uncommitted changes
		title = "HEAD"
	}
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
	app.window.Face = &listFace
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
	app.packages.on = settings.Display.FilesByPackage
	app.findPackages(app.view.Review())
	if app.grouper == nil || !app.grouper.byGroup {
		app.showFiles()
		app.selectShownFile()
	}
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
	if browsing && !app.startBrowse(browsed, "", 0) {
		log.Fatal(app.notices.Problem())
	}
	if browsing && browsed != "" {
		app.browser.label = flag.Arg(1)
		app.applyChoice()
	}
	if len(report.Warnings) > 0 {
		app.notices.SetProblem(strings.Join(report.Warnings, " · "))
	}
	ebiten.SetWindowSize(1600, 1000)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	err = ebiten.RunGame(app.window)
	app.stopAgents()
	if err != nil {
		log.Fatal(err)
	}
}

type app struct {
	ui *ebitenui.UI
	// window runs the app: the polls, overlays, Escape, blocks, effects
	// and notices.
	window  *pixframe.Window
	scale   float64
	view    *codeview.CodeView
	list    *widget.List
	entries []any
	// packages are the files by package, for the list.
	packages filePackages
	// fittedColumns is the list's width in characters its paths were last
	// fit to.
	fittedColumns int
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
	// notices are the window's notice and problem; the code view draws
	// them in its footer.
	notices *notice.Board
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
	// overview shows every group at a glance; nil until first opened.
	overview *groupOverview
	// activity shows what the team did over time; nil until first opened.
	activity *activityView
	// browser shows the repository to read it; nil until first browsed.
	browser *browser
	// docs are the repository's files, for the documents AI questions
	// name.
	docs repositoryDocs
	// popup is where dropdowns open their choices.
	popup *dropdown.Popup
	// valuePrompt asks for a value over the setting modal.
	valuePrompt *form.Modal
	// ghProgram is the gh command run, "" for gh on PATH: tests give a
	// fake one.
	ghProgram string
	// details are modals of label and value pairs, over every other.
	details *detail.Stack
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
	helpPage *help.Page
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
	result := &app{scale: scale, tabWidth: viewSettings.TabWidth, face: listFace}
	result.startTheme(viewSettings.Theme)

	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(result.theme.Background)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(int(6*scale), 0),
		)),
	)

	result.window = &pixframe.Window{Scale: scale, Theme: &result.theme.Theme, OnUpdate: result.updateWindow}
	result.window.Effect = func() look.Effect {
		if !result.settings.Display.Effects {
			return look.Effect{}
		}
		return result.palette.Effect
	}
	result.notices = &result.window.Notices
	result.view = codeview.New(reviewed, codeFace, scale, viewSettings)
	result.view.Notices = result.notices
	result.list = result.newFileList(listFace)

	result.setEntries(reviewed)

	result.view.OnFileShown = func(index int) {
		if result.grouper != nil && result.grouper.byGroup {
			return // the list shows groups
		}
		result.selectListFile(result.view.Review().Files[index])
	}
	result.view.OnFilesByPackage = result.toggleFilesByPackage
	result.view.OnActivity = result.openActivity
	result.view.OnBrowse = result.toggleBrowse
	result.view.OnHistory = result.openHistory
	result.view.OnBlame = result.toggleBlame
	result.view.OnMarginHover = result.hoverBlame
	result.view.OnMarginClick = result.openBlameCommit
	result.view.OnProgress = func(file *review.File) {
		result.list.UpdateEntry(file)
		result.refreshPackage(file)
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
	result.newDetails(listFace)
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
	result.window.UI = result.ui
	result.popup = dropdown.New(result.kit)
	result.valuePrompt = form.New(result.kit)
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
	app.findPackages(reviewed)
	app.showFiles()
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
	app.docs = repositoryDocs{} // documents may have come or gone
	if app.browsing() {
		// The review changed under browsing, as when its pull request is
		// found: what is browsed stays on show, and the review returned to
		// is the new one.
		browsed := app.view.Place()
		app.view.SetReview(reviewed)
		app.view.Restore(browsed)
		app.browser.review = reviewed
		app.browser.reviewPlace = app.view.Place()
	} else {
		app.view.SetReview(reviewed)
	}
	if app.pull != nil {
		app.placeDiscussion()
	}
	app.startIndexing(reviewed)
	app.applyChoice()
}

func (app *app) newFileList(face *text.Face) *widget.List {
	app.listCharacter = text.Advance("x", *face)
	return app.kit.List(0,
		func(entry any) string {
			switch entry := entry.(type) {
			case *otherNotes:
				return entry.label()
			case *groupRow:
				return groupLabel(entry, app.listMark)
			case *packageRow:
				return app.packageLabel(entry)
			}
			return app.listedFileLabel(entry.(*review.File), app.listMark)
		},
		func(entry any) {
			if app.following || app.browsing() {
				return // hidden while browsing: only a selection the code made comes
			}
			if row, ok := entry.(*groupRow); ok {
				app.pickGroupRow(row)
				return
			}
			if row, ok := entry.(*packageRow); ok {
				app.togglePackage(row)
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
	if app.packages.on {
		left += float64(len(packageIndent)) * app.listCharacter // set in under its package
	}
	return float64(x) >= left-2*app.scale && float64(x) < left+fileBox*app.listCharacter
}

// listColumns is how many characters fit on a line of the file list, 0
// before it is laid out.
func (app *app) listColumns() int {
	width := float64(app.list.GetWidget().Rect.Dx())
	if width <= 0 || app.listCharacter <= 0 {
		return 0
	}
	// Padding either side of an entry, and the scrollbar.
	width -= (2*widgets.EntryPadding + listScrollbar) * app.scale
	return max(0, int(width/app.listCharacter))
}

// listScrollbar is the width of the list's scrollbar, before scaling.
const listScrollbar = 16

// fitListWidth lays the file list's lines out again when its width
// changes, so paths show more of their folders as it widens.
func (app *app) fitListWidth() {
	columns := app.listColumns()
	if columns == app.fittedColumns {
		return
	}
	app.fittedColumns = columns
	if app.grouper != nil && app.grouper.byGroup {
		return // group titles aren't cut
	}
	for _, entry := range app.list.Entries() {
		if _, ok := entry.(*review.File); ok {
			app.list.UpdateEntry(entry)
		}
	}
}

// fileBox is how many columns of a file's label are its box, "[x] ".
const fileBox = 4

// fileLabel is a file's line in the list: a done mark or its progress, a
// star when it has new changes still open, its status, and its path,
// shortened from the left to fit 30 characters.
func fileLabel(file *review.File, mark func(text string) string) string {
	return pathLabel(file, file.Diff.Path(), "", 0, mark)
}

// pathLabel is a file's line in the list with name as its path, set in by
// indent, and fit to columns: the path is shortened from the left only as
// far as it must be. Columns of 0, not known yet, fit the path to 30.
func pathLabel(file *review.File, name string, indent string, columns int, mark func(text string) string) string {
	progress := fmt.Sprintf("%d/%d", file.Reviewed(), len(file.Changes))
	generated := ""
	if file.Generated != "" {
		generated = " · gen"
	}
	room := 30
	if columns > 0 {
		// What comes before the path: indent, box, progress, marker and
		// status, "[ ] 0/2    M ".
		before := len(indent) + fileBox + max(5, len(progress)) + 4
		room = max(minimumPath, columns-before-utf8.RuneCountInString(generated))
	}
	name = shortenPath(name, room)
	// A path is anyone's text: what reads as a colour tag stays text.
	name = markdown.Text(name, "")
	marker := " "
	if file.FreshOpen() > 0 {
		marker = "*"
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
	return indent + mark(box+progress) + padding + marker + " " + mark(file.Diff.Status.Letter()) + " " + name + generated
}

// minimumPath is the fewest characters of a path shown, however narrow the
// list: enough to tell a file by.
const minimumPath = 12

// shortenPath cuts a path to room characters, folders first from the left,
// the file's name kept whole while it fits.
func shortenPath(name string, room int) string {
	// Counted and cut in characters: a byte count would cut one in half.
	if utf8.RuneCountInString(name) <= room {
		return name
	}
	base := path.Base(name)
	directory := []rune(path.Dir(name))
	keep := max(0, room-utf8.RuneCountInString(base)-4)
	if len(directory) > keep {
		directory = append([]rune("..."), directory[len(directory)-keep:]...)
	}
	return string(directory) + "/" + base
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

// registerPolls adds what takes background work's results, on the UI's
// goroutine, every tick.
func (app *app) registerPolls() {
	for _, poll := range []func(){
		app.pollIndex,
		app.pollPull,
		app.pollDiscussion,
		app.pollDetect,
		app.pollViewed,
		app.pollGroups,
		app.pollAsk,
		app.pollBlame,
	} {
		app.window.AddPoll(poll)
	}
}

// updateWindow runs each tick the window takes input, before its UI.
func (app *app) updateWindow(typing bool) {
	if settingsKeyPressed() {
		app.openSettingsPage()
	}
	app.updatePullList()
	app.updateSend()
	app.updateReply()
	app.updateEditor()
	app.discussionMenu()
	app.updateSearch()
	app.updateAsk()
	app.fitListWidth()
	if app.browser != nil {
		app.syncCommitBanner()
		app.syncBlame()
	}
	// The view's keys pause while typing goes to the note editor, the search
	// or the question.
	app.view.Suspended = typing
}

// browseArguments reads goreview browse [revision]: the commit to
// browse, "" for the working tree, and whether browse was asked for.
func browseArguments(directory string) (string, bool, error) {
	if flag.NArg() == 0 || flag.Arg(0) != "browse" || afterTerminator() {
		return "", false, nil
	}
	if flag.NArg() > 2 {
		return "", false, errors.New("goreview browse takes one revision at most")
	}
	if flag.NArg() == 1 {
		return "", true, nil
	}
	top, err := browse.Top(directory)
	if err != nil {
		return "", false, fmt.Errorf("goreview browse: %w", err)
	}
	hash, err := browse.Resolve(top, flag.Arg(1))
	if err != nil {
		return "", false, fmt.Errorf("goreview browse %s: %w", flag.Arg(1), err)
	}
	return hash, true, nil
}

// afterTerminator says whether the arguments came after --, so a revision
// named pr is not taken for the pr command.
func afterTerminator() bool {
	consumed := len(os.Args) - 1 - flag.NArg()
	return consumed > 0 && os.Args[consumed] == "--"
}
