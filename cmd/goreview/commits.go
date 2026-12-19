package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/goreview/session"
)

// maxPickerRows is how many picker entries show before it scrolls.
const maxPickerRows = 8

// commitPicker is the list above the files choosing what to review: all
// the range's commits, one of them, or the uncommitted changes.
type commitPicker struct {
	commitRange session.Range
	entries     []any
	list        *widget.List
	panel       *widgets.FixedHeight
	// placeholder stands in the left column's first row when there is no
	// picker, so the file list stays in the row that stretches.
	placeholder *widgets.FixedHeight
	rowHeight   int
	// choice is the entry picked: 0 for all, then the commits in order,
	// then the uncommitted changes.
	choice int
	// following is set while the list is moved to match a key press, so its
	// selection handler does not load again.
	following bool
}

// pickerEntry is one line of the picker.
type pickerEntry struct {
	// hash is a commit's short hash, shown as a mark before label; "" for
	// the other choices.
	hash  string
	label string
	// short names the choice in the header; "" for all.
	short string
	// title names the choice for the window and the notes export.
	title string
}

// text is the entry as the picker shows it, its hash marked by mark. A
// commit's subject is the author's text: what reads as a colour tag in it
// stays text.
func (entry *pickerEntry) text(mark func(text string) string) string {
	label := markdown.Text(entry.label, "")
	if entry.hash == "" {
		return label
	}
	return mark(entry.hash) + " " + label
}

func (app *app) newCommitPicker(face *text.Face) {
	picker := &commitPicker{}
	app.picker = picker
	picker.list = app.kit.List(0,
		func(entry any) string { return entry.(*pickerEntry).text(app.listMark) },
		func(entry any) {
			if picker.following || app.browsing() {
				return
			}
			for index, candidate := range picker.entries {
				if candidate == entry {
					app.pickCommit(index)
				}
			}
		},
		widget.ListOpts.EntryProcessBBCode(true), // the hashes take their own colour
	)
	picker.panel = &widgets.FixedHeight{Container: widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Bottom: int(2 * app.scale)}),
		)),
	)}
	picker.panel.AddChild(picker.list)
	picker.placeholder = &widgets.FixedHeight{Container: widget.NewContainer()}
	metrics := (*face).Metrics()
	picker.rowHeight = int(metrics.HAscent+metrics.HDescent) + int(8*app.scale)
}

// setRange fills the picker from a range, keeping the commit picked when it
// is still in it; it reports whether the choice changed. A range with fewer
// than two choices gets no picker.
func (app *app) setRange(commitRange session.Range) bool {
	picker := app.picker
	previous := picker.entryHash()
	picker.commitRange = commitRange

	picker.entries = nil
	if commitRange.Choices() >= 2 {
		all := fmt.Sprintf("All commits (%d)", len(commitRange.Commits))
		if commitRange.Uncommitted {
			all = fmt.Sprintf("All commits (%d) and uncommitted", len(commitRange.Commits))
		}
		picker.entries = append(picker.entries, &pickerEntry{label: all, title: app.rangeTitle})
		if commitRange.Since != "" {
			short := shortCommit(commitRange.Since)
			picker.entries = append(picker.entries, &pickerEntry{
				label: "Since last review (" + short + ")",
				short: "since " + short,
				title: "since last review (" + short + ")",
			})
		}
		now := time.Now()
		for _, commit := range commitRange.Commits {
			subject := commit.Subject
			if runes := []rune(subject); len(runes) > 36 {
				subject = string(runes[:35]) + "…"
			}
			label := subject
			if !commit.Time.IsZero() {
				label += " · " + when(commit.Time, now)
			}
			picker.entries = append(picker.entries, &pickerEntry{
				hash:  commit.Short,
				label: label,
				short: commit.Short,
				title: commit.Short + " " + commit.Subject,
			})
		}
		if commitRange.Uncommitted {
			picker.entries = append(picker.entries, &pickerEntry{label: "Uncommitted changes", short: "uncommitted", title: "uncommitted changes"})
		}
	}
	picker.list.SetEntries(picker.entries)

	picker.choice = keepChoice(pickerKeys(commitRange), previous)
	changed := picker.entryHash() != previous

	app.left.RemoveChildren()
	if len(picker.entries) > 0 {
		picker.panel.Height = min(len(picker.entries), maxPickerRows)*picker.rowHeight + int(2*app.scale)
		app.left.AddChild(picker.panel)
		picker.following = true
		picker.list.SetSelectedEntry(picker.entries[picker.choice])
		picker.following = false
	} else {
		app.left.AddChild(picker.placeholder)
	}
	if app.grouper != nil {
		app.left.AddChild(app.grouper.toggle)
	} else {
		app.left.AddChild(widget.NewContainer())
	}
	app.left.AddChild(app.list)
	return changed
}

// pickerKeys names each picker entry the same way across reloads: "" for
// all, a commit's hash, "uncommitted" — nil when there is no picker.
func pickerKeys(commitRange session.Range) []string {
	if commitRange.Choices() < 2 {
		return nil
	}
	keys := []string{""}
	if commitRange.Since != "" {
		keys = append(keys, sinceKey)
	}
	for _, commit := range commitRange.Commits {
		keys = append(keys, commit.Hash)
	}
	if commitRange.Uncommitted {
		keys = append(keys, uncommittedKey)
	}
	return keys
}

const (
	uncommittedKey = "uncommitted"
	sinceKey       = "since"
)

// keepChoice is the entry with key previous, or 0 (all) when it is gone.
func keepChoice(keys []string, previous string) int {
	for index, key := range keys {
		if key == previous {
			return index
		}
	}
	return 0
}

// entryHash is the picked entry's key.
func (picker *commitPicker) entryHash() string {
	keys := pickerKeys(picker.commitRange)
	if picker.choice < 0 || picker.choice >= len(keys) {
		return ""
	}
	return keys[picker.choice]
}

// selectedArguments are the diff arguments for the entry picked, nil for
// the whole range.
func (app *app) selectedArguments() []string {
	switch key := app.picker.entryHash(); key {
	case "":
		return nil
	case uncommittedKey:
		return session.UncommittedArguments
	case sinceKey:
		return app.sinceArguments()
	default:
		return session.CommitArguments(app.loader.Directory, session.Commit{Hash: key})
	}
}

// pickCommit reviews entry index of the picker. Nothing is marked new:
// another commit is not a later version of this one.
func (app *app) pickCommit(index int) {
	picker := app.picker
	if index < 0 || index >= len(picker.entries) {
		return
	}
	previous := picker.choice
	picker.choice = index
	app.loader.Selected = app.selectedArguments()
	reviewed, _, err := app.loader.Load(nil)
	if err != nil {
		picker.choice = previous
		app.loader.Selected = app.selectedArguments()
		app.notices.SetProblem("Loading the commit failed: " + err.Error())
		return
	}
	app.notices.SetProblem("")
	app.showReview(reviewed)
	app.notices.Notify("Reviewing " + picker.entries[index].(*pickerEntry).title)
}

// stepCommit picks the next (1) or previous (-1) picker entry, wrapping.
func (app *app) stepCommit(direction int) {
	if app.browsing() {
		app.stepHistory(direction)
		return
	}
	picker := app.picker
	count := len(picker.entries)
	if count == 0 {
		app.notices.Notify("The range has a single commit to review")
		return
	}
	index := (picker.choice + direction + count) % count
	picker.following = true
	picker.list.SetSelectedEntry(picker.entries[index])
	picker.following = false
	app.pickCommit(index)
}

// applyChoice names what is reviewed in the header, the window title and
// the notes export.
func (app *app) applyChoice() {
	picker := app.picker
	app.title = app.rangeTitle
	short := ""
	if picker.choice > 0 && picker.choice < len(picker.entries) {
		entry := picker.entries[picker.choice].(*pickerEntry)
		app.title, short = entry.title, entry.short
	}
	if app.browsing() {
		app.view.SetScope("")
		ebiten.SetWindowTitle("goreview browse " + app.browser.name())
		return
	}
	app.view.SetScope(short)
	ebiten.SetWindowTitle("goreview " + strings.TrimSpace(app.title))
}

// when says how long ago a commit was written, the way a person would: by
// minutes and hours today, by days this week, then by date.
func when(then time.Time, now time.Time) string {
	age := now.Sub(then)
	switch {
	case age < time.Minute:
		return "just now"
	case age < time.Hour:
		return fmt.Sprintf("%d min ago", int(age/time.Minute))
	case age < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(age/time.Hour))
	case age < 48*time.Hour:
		return "yesterday"
	case age < 7*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(age/(24*time.Hour)))
	case then.Year() == now.Year():
		return then.Format("2 Jan")
	}
	return then.Format("2 Jan 2006")
}
