package main

import (
	"slices"
	"time"

	"github.com/wolfgarnet/goreview/browse"
	"github.com/wolfgarnet/goreview/codeview"
)

// fileBlame is a file's blame, read once per revision browsed, and the
// margin made of it.
type fileBlame struct {
	blame  browse.Blame
	margin *codeview.Margin
	err    error
}

// blameRead is a blame read in the background, for the browser that
// asked.
type blameRead struct {
	browser *browser
	path    string
	blame   browse.Blame
	err     error
}

// blameWidth is the margin's width: hash, day and the author's name.
const blameWidth = 32

// toggleBlame is b while browsing: who last changed each line of a file
// browsed, beside it; again, hidden.
func (app *app) toggleBlame() {
	browser := app.browser
	if !browser.blameOn && !app.view.InSource() {
		app.notices.Notify("Blame shows beside a file browsed: open one from the tree")
		return
	}
	browser.blameOn = !browser.blameOn
	if !browser.blameOn {
		browser.hovered = nil
		app.view.SetMargin(nil, nil)
		app.notices.Notify("Blame hidden")
		return
	}
	app.syncBlame()
	if app.view.MarginFile() == nil {
		app.notices.Notify("Reading who changed each line…")
	}
}

// syncBlame puts the blame beside the file browsed on show, reading it
// first when it isn't read; every tick, as files change by clicks, jumps,
// back and forward.
func (app *app) syncBlame() {
	browser := app.browser
	file := app.view.File()
	if !browser.on || !browser.blameOn || !app.view.InSource() || file == nil {
		if app.view.MarginFile() != nil && !browser.on {
			app.view.SetMargin(nil, nil) // the review shows no blame
		}
		return
	}
	if app.view.MarginFile() == file {
		return
	}
	path := file.Diff.Path()
	if read, ok := browser.blames[path]; ok {
		if read.err == nil {
			app.view.SetMargin(file, read.margin)
		}
		return
	}
	if browser.blameReading[path] {
		return
	}
	browser.blameReading[path] = true
	go func() {
		blame, err := browse.ReadBlame(browser.top, browser.revision, path)
		browser.blameResults <- blameRead{browser: browser, path: path, blame: blame, err: err}
	}()
}

// pollBlame takes the blames read in the background.
func (app *app) pollBlame() {
	browser := app.browser
	if browser == nil {
		return
	}
	for {
		select {
		case read := <-browser.blameResults:
			delete(browser.blameReading, read.path)
			browser.blames[read.path] = &fileBlame{blame: read.blame, margin: blameMargin(read.blame), err: read.err}
			if read.err != nil {
				app.notices.SetProblem("Blame failed: " + read.err.Error())
			}
			app.syncBlame()
		default:
			return
		}
	}
}

// blameMargin is the margin of a blame: each run of lines from one commit
// says its hash, day and author; the older half of the file's commits
// dimmed.
func blameMargin(blame browse.Blame) *codeview.Margin {
	var times []time.Time
	for hash, commit := range blame.Commits {
		if hash != browse.NotCommitted {
			times = append(times, commit.When)
		}
	}
	slices.SortFunc(times, func(first time.Time, second time.Time) int { return first.Compare(second) })
	middle := time.Time{}
	if len(times) > 1 {
		middle = times[len(times)/2]
	}
	margin := &codeview.Margin{Lines: map[int]codeview.MarginLine{}, Width: blameWidth}
	for number, line := range blame.Lines {
		if line.Hash == browse.NotCommitted {
			margin.Lines[number] = codeview.MarginLine{Text: "not committed", Key: line.Hash}
			continue
		}
		commit := blame.Commits[line.Hash]
		margin.Lines[number] = codeview.MarginLine{
			Text: commit.Short + " " + commit.When.Format("2006-01-02") + " " + commit.Author,
			Key:  line.Hash,
			Dim:  commit.When.Before(middle),
		}
	}
	return margin
}

// shownBlame is the blame of the file on show, if read.
func (app *app) shownBlame() (browse.Blame, bool) {
	file := app.view.File()
	if file == nil || app.browser == nil {
		return browse.Blame{}, false
	}
	read, ok := app.browser.blames[file.Diff.Path()]
	if !ok || read.err != nil {
		return browse.Blame{}, false
	}
	return read.blame, true
}

// hoverBlame shows the message of the commit under the mouse in the
// margin above the code, while the mouse is on its lines.
func (app *app) hoverBlame(key string) {
	browser := app.browser
	browser.hovered = nil
	blame, ok := app.shownBlame()
	if !ok || key == "" {
		return
	}
	if key == browse.NotCommitted {
		app.notices.Notify("Not committed yet")
		return
	}
	commit := app.withMessage(blame.Commits[key])
	browser.hovered = &commit
	app.notices.Notify(commit.Short + " · click: its change")
}

// withMessage is a commit with its whole message: blame gives the
// subject alone, so the rest is read, once per commit.
func (app *app) withMessage(commit browse.Commit) browse.Commit {
	browser := app.browser
	if commit.Body != "" {
		return commit
	}
	body, ok := browser.messages[commit.Hash]
	if !ok {
		body, _ = browse.Message(browser.top, commit.Hash) // without it, the subject still says
		browser.messages[commit.Hash] = body
	}
	commit.Body = body
	return commit
}

// openBlameCommit is a click on the margin: the change of the commit that
// last changed the line, at the line, as the history shows a commit's.
func (app *app) openBlameCommit(key string, number int) {
	blame, ok := app.shownBlame()
	if !ok {
		return
	}
	if key == browse.NotCommitted {
		app.notices.Notify("Not committed yet: there is no commit to show")
		return
	}
	line := blame.Lines[number]
	commit := app.withMessage(blame.Commits[key])
	reviewed, err := app.commitReview(commit)
	if err != nil {
		app.notices.SetProblem("Loading " + commit.Short + " failed: " + err.Error())
		return
	}
	for index, file := range reviewed.Files {
		if file.Diff.NewPath != line.Path {
			continue
		}
		app.pushPlace(app.view.Place())
		app.view.SetReview(reviewed)
		app.view.ShowReviewLine(index, line.Line, 0, 0)
		app.notices.Notify(commit.Short + " · " + commit.Subject + " · Alt+← back")
		return
	}
	app.notices.Notify(commit.Short + " changed no file " + line.Path)
}
