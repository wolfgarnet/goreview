package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/markdown"

	"github.com/wolfgarnet/goreview/browse"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/session"
)

// historyPage is how many commits the history reads at a time.
const historyPage = 300

// emptyTree is git's tree with nothing in it: a first commit's change is
// against it.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// browseHistory is the history in the left pane, in place of the tree:
// of the branch, or of one file or folder.
type browseHistory struct {
	// path is the file or folder whose history it is, "" for the branch;
	// file says it is a file, whose renames are followed.
	path    string
	file    bool
	commits []browse.Commit
	// counts are, for a file's history, the lines each commit added and
	// removed in it, by hash.
	counts map[string][2]int
	// more says older commits are left to read.
	more bool
	list *widget.List
	// shown is the commit whose change is on show, -1 for none.
	shown int
}

// historyRow is a line of the history: a commit, or the line that reads
// more.
type historyRow struct {
	commit int
	more   bool
	// echo is set on the row the code selected, as browseRow's.
	echo bool
}

// openHistory is L, the branch's history, and F, that of the file or
// folder picked in the tree (path true). Again, back to the tree.
func (app *app) openHistory(path bool) {
	browser := app.browser
	wanted := ""
	file := false
	if path {
		wanted, file = browser.pickedPath()
		if wanted == "" {
			app.notices.Notify("Pick a file or folder in the tree first")
			return
		}
	}
	if browser.history != nil && browser.history.path == wanted {
		app.closeHistory()
		return
	}
	commits, err := browse.Log(browser.top, browser.revision, wanted, file, 0, historyPage)
	if err != nil {
		app.notices.SetProblem("Reading the history failed: " + err.Error())
		return
	}
	if len(commits) == 0 {
		app.notices.Notify("No commits touched " + wanted)
		return
	}
	history := &browseHistory{path: wanted, file: file, commits: commits, more: len(commits) == historyPage, shown: -1}
	if file {
		// Without them the history still reads: the counts are a help.
		history.counts, _ = browse.LineCounts(browser.top, browser.revision, wanted)
	}
	history.list = app.kit.List(0,
		func(entry any) string { return app.historyLabel(history, entry.(*historyRow)) },
		func(entry any) {
			row := entry.(*historyRow)
			if row.echo {
				row.echo = false
				return
			}
			if row.more {
				app.readMoreHistory()
				return
			}
			if row.commit != history.shown {
				app.showHistoryCommit(row.commit, true)
			}
		},
		widget.ListOpts.AllowReselect(),
		widget.ListOpts.EntryProcessBBCode(true), // the hashes take their own colour
	)
	browser.history = history
	app.listHistory()
	app.placeBrowsePane()
}

// pickedPath is the file or folder picked in the tree, else the file on
// show; file says it is a file.
func (browser *browser) pickedPath() (string, bool) {
	if row, ok := browser.list.SelectedEntry().(*browseRow); ok && row != nil {
		return row.Path, !row.Folder
	}
	return browser.shown, browser.shown != ""
}

// closeHistory puts the tree back, where it was.
func (app *app) closeHistory() {
	app.browser.history = nil
	app.placeBrowsePane()
}

// historyOpen says the history is on show, for Escape.
func (app *app) historyOpen() bool {
	return app.browsing() && app.browser.history != nil
}

// placeBrowsePane puts the heading and the tree, or the history, in the
// left pane.
func (app *app) placeBrowsePane() {
	browser := app.browser
	list := browser.list
	browser.heading.Label = "Browsing " + browser.name() + " · L: history · B: review"
	if history := browser.history; history != nil {
		list = history.list
		of := "the branch"
		if history.path != "" {
			of = history.path
		}
		browser.heading.Label = "History of " + of + " · L or Escape: files"
	}
	app.left.RemoveChildren()
	app.left.AddChild(browser.placeholder, browser.headingRow, list)
}

// listHistory lists the history's commits, the one on show selected.
func (app *app) listHistory() {
	history := app.browser.history
	var entries []any
	var selected *historyRow
	for index := range history.commits {
		row := &historyRow{commit: index}
		entries = append(entries, row)
		if index == history.shown {
			selected = row
		}
	}
	if history.more {
		entries = append(entries, &historyRow{commit: -1, more: true})
	}
	history.list.SetEntries(entries)
	if selected != nil {
		selected.echo = true
		history.list.SetSelectedEntry(selected)
	}
}

// readMoreHistory reads the next page of older commits.
func (app *app) readMoreHistory() bool {
	browser := app.browser
	history := browser.history
	older, err := browse.Log(browser.top, browser.revision, history.path, history.file, len(history.commits), historyPage)
	if err != nil {
		app.notices.SetProblem("Reading the history failed: " + err.Error())
		return false
	}
	history.commits = append(history.commits, older...)
	history.more = len(older) == historyPage
	app.listHistory()
	return len(older) > 0
}

// historyLabel is a commit's line: hash, day, author and subject.
func (app *app) historyLabel(history *browseHistory, row *historyRow) string {
	if row.more {
		return app.listMark("Older commits…")
	}
	commit := history.commits[row.commit]
	author := []rune(commit.Author)
	if len(author) > historyAuthor {
		author = append(author[:historyAuthor-1], '…')
	}
	name := string(author) + strings.Repeat(" ", historyAuthor-utf8.RuneCountInString(string(author)))
	// Names and subjects are anyone's text: what reads as a colour tag
	// stays text.
	counted := ""
	if count, ok := history.counts[commit.Hash]; ok {
		counted = fmt.Sprintf("%*s ", historyCount, fmt.Sprintf("+%d -%d", count[0], count[1]))
	}
	return app.listMark(commit.Short) + " " + commit.When.Format("2006-01-02") + " " +
		markdown.Text(name, "") + " " + counted + markdown.Text(commit.Subject, "")
}

// historyAuthor is the width of the author's column; historyCount that of
// a file's lines added and removed.
const (
	historyAuthor = 14
	historyCount  = 11
)

// showHistoryCommit shows a commit's change as a review shows it, read
// only: the file on show when the commit changed it, the history's file
// or folder, else its first. A click, as a jump, can be gone back from.
func (app *app) showHistoryCommit(index int, remember bool) bool {
	browser := app.browser
	history := browser.history
	commit := history.commits[index]
	reviewed, err := app.commitReview(commit)
	if err != nil {
		app.notices.SetProblem("Loading " + commit.Short + " failed: " + err.Error())
		return false
	}
	if len(reviewed.Files) == 0 {
		app.notices.Notify(commit.Short + " changes no file")
		return false
	}
	if remember && app.view.File() != nil {
		app.pushPlace(app.view.Place())
	}
	history.shown = index
	path := ""
	if file := app.view.File(); file != nil {
		path = file.Diff.Path()
	}
	app.view.SetReview(reviewed) // keeps the file on show, when the commit changed it
	if shown := app.view.File(); history.path != "" && (shown == nil || !underPath(shown.Diff.Path(), history.path)) {
		for candidate, file := range reviewed.Files {
			if underPath(file.Diff.Path(), history.path) || underPath(file.Diff.OldPath, history.path) {
				app.view.ShowFile(candidate)
				break
			}
		}
	} else if shown != nil && shown.Diff.Path() != path {
		app.view.ShowFile(0)
	}
	app.listHistory()
	app.notices.Notify(fmt.Sprintf("%s · %d %s · < > other commits · [ ] its files · Alt+← back", commit.Short,
		len(reviewed.Files), map[bool]string{true: "file", false: "files"}[len(reviewed.Files) == 1]))
	return true
}

// underPath says whether a file is path or under the folder path.
func underPath(file string, path string) bool {
	return file == path || strings.HasPrefix(file, path+"/")
}

// commitReview is a commit's change, loaded once: against its first
// parent, or for a first commit against nothing. No checks or notes are
// kept for it.
func (app *app) commitReview(commit browse.Commit) (*review.Review, error) {
	browser := app.browser
	if reviewed, ok := browser.commits[commit.Hash]; ok {
		return reviewed, nil
	}
	arguments := []string{commit.Hash + "^", commit.Hash}
	if commit.Root {
		arguments = []string{emptyTree, commit.Hash}
	}
	loader := session.Loader{Directory: browser.top, Arguments: arguments, Scope: app.loader.Scope, Generated: app.settings.Generated}
	reviewed, _, err := loader.Load(nil)
	if err != nil {
		return nil, err
	}
	browser.commits[commit.Hash] = reviewed
	browser.commitOf[reviewed] = commit
	return reviewed, nil
}

// stepHistory is < and > while browsing: the older or newer commit of the
// history, reading more at its end.
func (app *app) stepHistory(direction int) {
	history := app.browser.history
	if history == nil || history.shown < 0 {
		app.notices.Notify("L opens the history; pick a commit, then < and > step through them")
		return
	}
	// The history is newest first: the previous commit is the next line.
	index := history.shown - direction
	if index >= len(history.commits) && history.more {
		app.readMoreHistory()
	}
	switch {
	case index < 0:
		app.notices.Notify("The newest commit of the history")
	case index >= len(history.commits):
		app.notices.Notify("The oldest commit of the history")
	default:
		app.showHistoryCommit(index, true)
	}
}

// syncCommitBanner shows the message of the commit whose change is on
// show above the code, and hides it otherwise, as back and forward move
// between commits and files.
func (app *app) syncCommitBanner() {
	browser := app.browser
	commit, shown := browse.Commit{}, false
	switch {
	case browser == nil || !browser.on:
	case browser.hovered != nil && app.view.MarginFile() == app.view.File():
		// The blame's commit under the mouse.
		commit, shown = *browser.hovered, true
	case app.view.File() != nil && !app.view.InSource():
		commit, shown = browser.commitOf[app.view.Review()]
	}
	if shown {
		browser.commitText.Label = commitMessage(commit)
	}
	if shown != browser.bannerShown() {
		if shown {
			app.banner.AddChild(browser.commitBanner)
		} else {
			app.banner.RemoveChild(browser.commitBanner)
		}
		browser.commitBannerOn = shown
	}
}

// bannerShown says the commit's message is above the code.
func (browser *browser) bannerShown() bool {
	return browser != nil && browser.commitBannerOn
}

// commitMessage is a commit as its banner says it: who, when, and its
// message, a long body cut.
func commitMessage(commit browse.Commit) string {
	text := commit.Short + " · " + commit.Author + " · " + commit.When.Format("2006-01-02 15:04") + "\n" + commit.Subject
	if commit.Body != "" {
		lines := strings.Split(commit.Body, "\n")
		if len(lines) > commitBodyLines {
			lines = append(lines[:commitBodyLines], "…")
		}
		text += "\n\n" + strings.Join(lines, "\n")
	}
	return text
}

// commitBodyLines is how much of a commit's body its banner shows.
const commitBodyLines = 8

// newCommitBanner makes the banner a commit's message shows in.
func (app *app) newCommitBanner(browser *browser) {
	browser.commitText = widget.NewText(
		widget.TextOpts.Text("", app.face, app.theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(12 * app.scale), Right: int(12 * app.scale), Top: int(5 * app.scale), Bottom: int(5 * app.scale)}),
	)
	browser.commitBanner = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(app.theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Bottom: int(2 * app.scale)}),
		)),
	)
	browser.commitBanner.AddChild(browser.commitText)
}
