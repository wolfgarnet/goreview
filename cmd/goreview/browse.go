package main

import (
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/goreview/browse"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/session"
)

// browser shows the repository to read it: its files as a tree in the
// left pane, a file whole in the code view. It keeps its place while the
// review is on show, and the review keeps its own meanwhile.
type browser struct {
	on bool
	// top is the repository's top folder; revision the commit browsed, ""
	// for the working tree.
	top      string
	revision string
	// label names the revision as given, "" for its short hash.
	label string
	tree  *browse.Tree
	// generated are the files a tool made, as the review marks them.
	generated map[string]bool
	list      *widget.List
	heading   *widget.Text
	// headingRow holds the heading; placeholder stands where the commit
	// picker is in a review.
	headingRow  *widget.Container
	placeholder *widgets.FixedHeight
	// history is on show in place of the tree, nil for the tree.
	history *browseHistory
	// commits are the commits' changes loaded from the history, by hash;
	// commitOf says which commit a loaded change is.
	commits  map[string]*review.Review
	commitOf map[*review.Review]browse.Commit
	// commitBanner shows the message of the commit on show above the code.
	commitBanner   *widget.Container
	commitText     *widget.Text
	commitBannerOn bool
	// blameOn shows who changed each line beside the files browsed;
	// blames are those read, by path, blameReading those being read, and
	// blameResults delivers them.
	blameOn      bool
	blames       map[string]*fileBlame
	blameReading map[string]bool
	blameResults chan blameRead
	// hovered is the blame's commit under the mouse, its message above
	// the code; messages are the commits' bodies read, by hash.
	hovered  *browse.Commit
	messages map[string]string
	// review is the review left for browsing, put back on return; groups
	// says its group header was on show.
	review *review.Review
	groups bool
	// sources are the files read, so going back to one doesn't read it
	// again.
	sources map[string]*review.File
	// shown is the path of the file on show.
	shown string
	// places are browse's back and forward while the review is on show;
	// reviewHistory and reviewPlace the review's while browsing.
	places        codeview.History
	reviewHistory codeview.History
	reviewPlace   codeview.Place
	// following is set while the list is moved to match the file shown,
	// so its selection handler doesn't show it again.
	following bool
}

// browseRow is a line of the tree.
type browseRow struct {
	browse.Row
	// echo is set on the row the code selected: the list tells of that
	// selection a tick later, and it must not show the file again. Two
	// files shown in one tick would otherwise swap for ever.
	echo bool
}

// browsing says whether the repository is browsed, not reviewed.
func (app *app) browsing() bool {
	return app.browser != nil && app.browser.on
}

// toggleBrowse is B: from the review, browse what is reviewed at the file
// and line on show; from browsing, back to the review as it was left.
func (app *app) toggleBrowse() {
	if app.browsing() {
		app.stopBrowse()
		return
	}
	path, line := app.shownPathLine()
	app.startBrowse(app.reviewedRevision(), path, line)
}

// reviewedRevision is the commit the review shows the code at: the
// commit picked, or the range's last; "" for the working tree, when the
// review holds uncommitted changes.
func (app *app) reviewedRevision() string {
	var commitRange session.Range
	if app.picker != nil {
		switch key := app.picker.entryHash(); key {
		case "", sinceKey:
		case uncommittedKey:
			return ""
		default:
			return key
		}
		commitRange = app.picker.commitRange
	}
	arguments := app.loader.Arguments
	if len(arguments) == 1 && strings.HasSuffix(arguments[0], "^!") {
		return strings.TrimSuffix(arguments[0], "^!")
	}
	if commitRange.Uncommitted || len(commitRange.Commits) == 0 {
		return ""
	}
	return commitRange.Commits[len(commitRange.Commits)-1].Hash
}

// shownPathLine is the file on show and the line at the top of the view;
// "" when nothing is shown.
func (app *app) shownPathLine() (string, int) {
	file := app.view.File()
	if file == nil {
		return "", 0
	}
	return file.Diff.NewPath, app.view.TopLine()
}

// startBrowse browses revision ("" for the working tree), at path and
// line when the tree holds it.
func (app *app) startBrowse(revision string, path string, line int) bool {
	if app.browser == nil || app.browser.revision != revision {
		made, err := app.newBrowser(revision)
		if err != nil {
			app.notices.SetProblem("Browsing failed: " + err.Error())
			return false
		}
		app.browser = made
	}
	browser := app.browser
	browser.on = true
	browser.review = app.view.Review()
	browser.reviewPlace = app.view.Place()
	browser.reviewHistory = app.navigator.history
	app.navigator.history = browser.places
	app.view.Browsing = true
	app.view.SourceTag = browser.name()
	app.view.SetScope("") // the review's commit picked is not what is browsed
	browser.groups = app.grouper != nil && app.grouper.shown
	if browser.groups {
		app.banner.RemoveChild(app.grouper.header) // the review's group, not what is browsed
		app.grouper.shown = false
	}
	app.placeBrowsePane()
	app.showTree()
	switch {
	case path != "" && browser.tree.Reveal(path):
		app.showTree()
		app.browseFile(path, line, false)
	case browser.shown != "":
		app.browseFile(browser.shown, 0, false)
	default:
		if first := browser.firstFile(); first != "" {
			app.browseFile(first, 0, false)
		}
	}
	app.showBack()
	app.applyChoice()
	app.notices.Notify("Browsing " + browser.name() + " · B returns to the review")
	return true
}

// stopBrowse returns to the review as it was left.
func (app *app) stopBrowse() {
	browser := app.browser
	browser.on = false
	browser.places = app.navigator.history
	app.navigator.history = browser.reviewHistory
	app.view.Browsing = false
	app.view.SourceTag = ""
	app.syncCommitBanner()
	if browser.groups {
		app.banner.AddChild(app.grouper.header)
		app.grouper.shown = true
	}
	app.setRange(app.picker.commitRange)
	if app.view.Review() != browser.review || len(browser.review.Files) == 0 {
		app.view.SetReview(browser.review) // a commit's change was on show
	}
	if len(browser.review.Files) > 0 {
		app.view.Restore(browser.reviewPlace)
	}
	app.showBack()
	app.applyChoice() // the title
}

// newBrowser reads the repository's files at revision.
func (app *app) newBrowser(revision string) (*browser, error) {
	top, err := browse.Top(app.loader.Directory)
	if err != nil {
		return nil, err
	}
	files, err := browse.Files(top, revision)
	if err != nil {
		return nil, err
	}
	browser := &browser{
		top:       top,
		revision:  revision,
		tree:      browse.NewTree(files),
		generated: session.GeneratedByName(top, files, app.settings.Generated),
		sources:   map[string]*review.File{},
		commits:   map[string]*review.Review{},
		commitOf:  map[*review.Review]browse.Commit{},
		blames:    map[string]*fileBlame{},
		messages:  map[string]string{},
		// Each file is read at most once at a time: room for a few.
		blameReading: map[string]bool{},
		blameResults: make(chan blameRead, 16),
	}
	browser.placeholder = &widgets.FixedHeight{Container: widget.NewContainer()}
	browser.heading = widget.NewText(
		widget.TextOpts.Text("", app.face, app.theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * app.scale), Top: int(4 * app.scale), Bottom: int(4 * app.scale)}),
	)
	browser.newHeadingRow(app)
	app.newCommitBanner(browser)
	browser.list = app.kit.List(0,
		func(entry any) string { return app.treeLabel(entry.(*browseRow)) },
		func(entry any) {
			if browser.following {
				return
			}
			row := entry.(*browseRow)
			if row.echo {
				row.echo = false
				return
			}
			if row.Folder {
				browser.tree.Toggle(row.Path)
				// The folder stays picked: picking the file on show would
				// scroll the list to it, often far below.
				app.showTreeAt(row.Path)
				return
			}
			if row.Path == browser.shown {
				return
			}
			app.browseFile(row.Path, 0, true)
		},
		widget.ListOpts.AllowReselect(),
		widget.ListOpts.EntryProcessBBCode(true), // the folds take their own colour
	)
	return browser, nil
}

// name says what is browsed: the working tree, or a commit by its short
// hash.
func (browser *browser) name() string {
	switch {
	case browser.revision == "":
		return "working tree"
	case browser.label != "":
		return browser.label
	}
	return shortCommit(browser.revision)
}

// newHeadingRow makes the line over the tree: what is browsed, and the
// keys.
func (browser *browser) newHeadingRow(app *app) {
	row := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(app.theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false}),
		)),
	)
	row.AddChild(browser.heading)
	browser.headingRow = row
}

// firstFile is the file to show first: a readme at the top, else the
// first file at the top.
func (browser *browser) firstFile() string {
	first := ""
	for _, row := range browser.tree.Rows() {
		if row.Folder || row.Depth > 0 {
			continue
		}
		if strings.HasPrefix(strings.ToLower(row.Name), "readme") {
			return row.Path
		}
		if first == "" {
			first = row.Path
		}
	}
	return first
}

// showTree lists the tree's rows, the file on show selected and so
// scrolled into view.
func (app *app) showTree() {
	app.showTreeAt(app.browser.shown)
}

// showTreeAt lists the tree's rows, the row of path selected.
func (app *app) showTreeAt(path string) {
	browser := app.browser
	var entries []any
	var selected *browseRow
	for _, row := range browser.tree.Rows() {
		entry := &browseRow{Row: row}
		entries = append(entries, entry)
		if row.Path == path && selected == nil {
			selected = entry
		}
	}
	browser.list.SetEntries(entries)
	if selected != nil {
		selected.echo = true
		browser.following = true
		browser.list.SetSelectedEntry(selected)
		browser.following = false
	}
}

// treeLabel is a row of the tree: set in by depth, a folder with its fold.
func (app *app) treeLabel(row *browseRow) string {
	indent := strings.Repeat("  ", row.Depth)
	// A name is anyone's text: what reads as a colour tag stays text.
	name := markdown.Text(row.Name, "")
	if row.Folder {
		fold := "► "
		if row.Open {
			fold = "▼ "
		}
		return indent + app.listMark(fold) + name + "/"
	}
	if app.browser.generated[row.Path] {
		name += " · gen"
	}
	return indent + "  " + name
}

// browseFile shows a file of the tree whole, line at the top when above
// 0. A click from the tree, as a jump, can be gone back from.
func (app *app) browseFile(path string, line int, remember bool) bool {
	browser := app.browser
	file, err := app.browseSource(path)
	if err != nil {
		app.notices.Notify("Cannot open " + path + ": " + err.Error())
		return false
	}
	if remember && app.view.File() != nil {
		app.pushPlace(app.view.Place())
	}
	browser.shown = path
	if line > 0 {
		app.view.ShowSourceTop(file, line)
	} else {
		app.view.ShowSource(file)
	}
	app.selectTreeFile(path)
	return true
}

// selectTreeFile selects a file's row, unfolding its folders.
func (app *app) selectTreeFile(path string) {
	browser := app.browser
	if !browser.tree.Reveal(path) {
		return
	}
	app.showTree()
}

// browseSource reads a file at the revision browsed, once.
func (app *app) browseSource(path string) (*review.File, error) {
	browser := app.browser
	if file, ok := browser.sources[path]; ok {
		return file, nil
	}
	content, err := browse.Read(browser.top, browser.revision, path)
	if err != nil {
		return nil, err
	}
	file := review.Source(path, content)
	if browser.generated[path] {
		file.Generated = "generated"
	}
	browser.sources[path] = file
	return file, nil
}

// browseJump is a jump while browsing: Go navigation and the command
// line land in the tree's files, not the review's.
func (app *app) browseJump(location navigate.Location) bool {
	file, err := app.browseSource(location.Path)
	if err != nil {
		app.notices.Notify("Cannot open " + location.Path + ": " + err.Error())
		return false
	}
	app.pushPlace(app.view.Place())
	app.browser.shown = location.Path
	app.view.ShowSourceLine(file, location.Line, location.Column, location.Length)
	app.selectTreeFile(location.Path)
	return true
}
