package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/markdown"
	"github.com/wolfgarnet/goreview/navigate"
)

// discussionEntry is one line of the Discussion panel: a comment in the
// conversation, a review, or a thread. Exactly one is set.
type discussionEntry struct {
	at      time.Time
	comment *github.Comment
	review  *github.PostedReview
	thread  *github.Thread
}

// discussionPanel lists everything said on the pull request, under the
// code: one line an entry, the one selected in full under them.
type discussionPanel struct {
	panel *fixedHeight
	title *widget.Text
	list  *widget.List
	area  *widget.TextArea
	open  bool
	// entries are the list's, kept to find the one selected again.
	entries []any
}

func (app *app) newDiscussionPanel(face *text.Face) {
	theme := codeview.DarkTheme
	scale := app.scale
	background := image.NewNineSliceColor(theme.HeaderBackground)
	panel := &discussionPanel{}
	panel.title = widget.NewText(
		widget.TextOpts.Text("", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	panel.list = app.newList(face, 0,
		func(entry any) string { return entry.(*discussionEntry).line(time.Now()) },
		func(entry any) { app.selectDiscussion(entry.(*discussionEntry)) },
		widget.ListOpts.AllowReselect(),
	)
	listBox := &fixedHeight{
		Container: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		))),
		height: int(140 * scale),
	}
	listBox.AddChild(panel.list)
	panel.area = widget.NewTextArea(
		widget.TextAreaOpts.ContainerOpts(widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(0, int(60*scale)))),
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(app.sliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		widget.TextAreaOpts.FontFace(face),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(background),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, true}),
		)),
	)
	container.AddChild(panel.title, listBox, panel.area)
	panel.panel = newResizable(container, int(360*scale), scale)
	app.discussion = panel
}

// toggleDiscussion opens or closes the Discussion panel.
func (app *app) toggleDiscussion() {
	panel := app.discussion
	if panel.open {
		app.closeDiscussion()
		return
	}
	pull := app.pull
	if pull == nil || pull.opened.Pull.Number == 0 {
		app.view.Notify("No pull request open: p lists them")
		return
	}
	if !pull.hasDiscussion {
		app.view.Notify("The discussion isn't read yet")
		return
	}
	app.fillDiscussion()
	app.right.AddChild(panel.panel)
	panel.open = true
}

func (app *app) closeDiscussion() {
	app.right.RemoveChild(app.discussion.panel)
	app.discussion.open = false
}

func (app *app) discussionOpen() bool { return app.discussion != nil && app.discussion.open }

// fillDiscussion lists the discussion read last, keeping the panel's
// selection when its entry is still there.
func (app *app) fillDiscussion() {
	panel, discussion := app.discussion, app.pull.discussion
	entries := discussionEntries(discussion)
	panel.entries = make([]any, len(entries))
	for index, entry := range entries {
		panel.entries[index] = entry
	}
	panel.list.SetEntries(panel.entries)
	panel.title.Label = discussionTitle(discussion, len(entries))
	panel.area.SetText(markdown.Text("Click an entry to read it; a thread also goes to its line. Escape closes.", hexColour(codeview.DarkTheme.Dim)))
}

// discussionTitle heads the panel, saying when GitHub has more than were
// read.
func discussionTitle(discussion github.Discussion, count int) string {
	title := fmt.Sprintf("Discussion · %d entries", count)
	if count == 1 {
		title = "Discussion · 1 entry"
	}
	var more []string
	for _, kind := range []struct {
		name  string
		read  int
		total int
	}{
		{"threads", len(discussion.Threads), discussion.Totals.Threads},
		{"comments", len(discussion.Comments), discussion.Totals.Comments},
	} {
		if kind.total > kind.read {
			more = append(more, fmt.Sprintf("the first %d of %d %s", kind.read, kind.total, kind.name))
		}
	}
	if len(more) > 0 {
		title += " · showing " + strings.Join(more, " and ") + "; the rest are on GitHub"
	}
	return title + " — click one to read it, Escape closes"
}

// discussionEntries are the comments, reviews and threads in time order, a
// thread at its first comment's time.
func discussionEntries(discussion github.Discussion) []*discussionEntry {
	var entries []*discussionEntry
	for index := range discussion.Comments {
		comment := &discussion.Comments[index]
		entries = append(entries, &discussionEntry{at: comment.At, comment: comment})
	}
	for index := range discussion.Reviews {
		review := &discussion.Reviews[index]
		entries = append(entries, &discussionEntry{at: review.At, review: review})
	}
	for index := range discussion.Threads {
		thread := &discussion.Threads[index]
		var at time.Time
		if len(thread.Comments) > 0 {
			at = thread.Comments[0].At
		}
		entries = append(entries, &discussionEntry{at: at, thread: thread})
	}
	sort.SliceStable(entries, func(first int, second int) bool { return entries[first].at.Before(entries[second].at) })
	return entries
}

// authorLabel names an author, marking a bot.
func authorLabel(name string, bot bool) string {
	if bot {
		return name + " (bot)"
	}
	return name
}

// reviewStates are the words for a review's state.
var reviewStates = map[string]string{
	"APPROVED":          "approved",
	"CHANGES_REQUESTED": "changes requested",
	"COMMENTED":         "commented",
	"DISMISSED":         "dismissed",
}

// threadPlace is where a thread is: path:line, its old line when outdated.
func threadPlace(thread *github.Thread) string {
	switch {
	case thread.Line > 0:
		return fmt.Sprintf("%s:%d", thread.Path, thread.Line)
	case thread.OriginalLine > 0:
		return fmt.Sprintf("%s:%d", thread.Path, thread.OriginalLine)
	}
	return thread.Path
}

// threadStates are a thread's state words: resolved, outdated.
func threadStates(thread *github.Thread) []string {
	var states []string
	if thread.Resolved {
		states = append(states, "resolved")
	}
	if thread.Outdated {
		states = append(states, "outdated")
	}
	return states
}

// line is the entry's line in the list.
func (entry *discussionEntry) line(now time.Time) string {
	switch {
	case entry.comment != nil:
		comment := entry.comment
		return strings.Join([]string{authorLabel(comment.Author, comment.Bot), when(comment.At, now), firstLine(comment.Body)}, " · ")
	case entry.review != nil:
		review := entry.review
		parts := []string{authorLabel(review.Author, review.Bot), when(review.At, now), reviewStates[review.State]}
		if body := firstLine(review.Body); body != "" {
			parts = append(parts, body)
		}
		return strings.Join(parts, " · ")
	}
	thread := entry.thread
	parts := []string{"", "", threadPlace(thread)}
	if len(thread.Comments) > 0 {
		first := thread.Comments[0]
		parts[0], parts[1] = authorLabel(first.Author, first.Bot), when(first.At, now)
		summary := firstLine(first.Body)
		switch replies := len(thread.Comments) - 1; replies {
		case 0:
		case 1:
			summary += " (1 reply)"
		default:
			summary += fmt.Sprintf(" (%d replies)", replies)
		}
		parts = append(parts, summary)
	}
	if states := threadStates(thread); len(states) > 0 {
		parts = append(parts, strings.Join(states, ", "))
	}
	return strings.Join(parts, " · ")
}

// detail is the entry in full, as Markdown.
func (entry *discussionEntry) detail(now time.Time) string {
	heading := func(author string, bot bool, at time.Time) string {
		return fmt.Sprintf("**%s**, %s:", authorLabel(author, bot), when(at, now))
	}
	switch {
	case entry.comment != nil:
		comment := entry.comment
		return heading(comment.Author, comment.Bot, comment.At) + "\n\n" + strings.TrimSpace(comment.Body)
	case entry.review != nil:
		review := entry.review
		text := heading(review.Author, review.Bot, review.At) + " " + reviewStates[review.State]
		if body := strings.TrimSpace(review.Body); body != "" {
			text += "\n\n" + body
		}
		return text
	}
	thread := entry.thread
	place := "`" + threadPlace(thread) + "`"
	if states := threadStates(thread); len(states) > 0 {
		place += " · " + strings.Join(states, ", ")
	}
	parts := []string{place}
	for _, comment := range thread.Comments {
		parts = append(parts, heading(comment.Author, comment.Bot, comment.At)+"\n\n"+strings.TrimSpace(comment.Body))
	}
	return strings.Join(parts, "\n\n")
}

// selectDiscussion shows an entry in full, and goes to a thread's line.
func (app *app) selectDiscussion(entry *discussionEntry) {
	app.discussion.area.SetText(markdown.Render(entry.detail(time.Now()), markdownStyle))
	if entry.thread != nil {
		app.goToThread(entry.thread)
	}
}

// goToThread shows a thread's line: under it in a file of the review, or in
// the file at the pull request's head, opened as navigation opens one.
func (app *app) goToThread(thread *github.Thread) {
	for index, file := range app.view.Review().Files {
		if file.Diff.Path() != thread.Path {
			continue
		}
		for _, placed := range app.pull.placed[file] {
			if placed.thread.ID == thread.ID && placed.line >= 0 {
				app.pushPlace(app.view.Place())
				app.view.ShowReviewIndex(index, placed.line)
				return
			}
		}
		app.pushPlace(app.view.Place())
		app.view.ShowReviewIndex(index, 0)
		app.view.Notify("Its line is no longer in the diff: it shows at the top of the file")
		return
	}
	line := thread.Line
	if line == 0 {
		line = thread.OriginalLine
	}
	if app.navigator == nil || app.navigator.root == "" {
		app.view.Notify(threadPlace(thread) + " is not in this review")
		return
	}
	app.jump(navigate.Location{Path: thread.Path, Line: max(line, 1), Column: 1})
}

// discussionCounts are the header's counts: "5 threads, 2 unresolved · 3
// comments", "" with neither.
func discussionCounts(discussion github.Discussion) string {
	var parts []string
	if threads := discussion.Totals.Threads; threads > 0 {
		unresolved := 0
		for _, thread := range discussion.Threads {
			if !thread.Resolved {
				unresolved++
			}
		}
		part := plural(threads, "thread")
		if unresolved > 0 {
			part += fmt.Sprintf(", %d unresolved", unresolved)
		}
		parts = append(parts, part)
	}
	if comments := discussion.Totals.Comments; comments > 0 {
		parts = append(parts, plural(comments, "comment"))
	}
	return strings.Join(parts, " · ")
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
