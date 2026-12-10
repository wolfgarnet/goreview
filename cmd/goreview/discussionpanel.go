package main

import (
	"fmt"
	stdimage "image"
	"sort"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/review"
)

// discussionEntry is one line of the Discussion panel: a comment in the
// conversation, a review, or a thread. Exactly one is set.
type discussionEntry struct {
	at      time.Time
	comment *github.Comment
	review  *github.PostedReview
	thread  *github.Thread
	// check is a check on the head; message one of its messages on a line,
	// listed under it.
	check    *github.Check
	messages int
	message  *github.Annotation
}

// discussionPanel lists everything said on the pull request, under the
// code: one line an entry, the one selected in full under them.
type discussionPanel struct {
	panel *widgets.FixedHeight
	title *widget.Text
	list  *widget.List
	area  *widget.TextArea
	open  bool
	// entries are the list's, kept to find the one selected again.
	entries []any
	// expanded is the check whose messages are listed under it.
	expanded *github.Check
	// unresolvedOnly and hideBots filter the discussion, not the checks.
	unresolvedOnly bool
	hideBots       bool
	unresolved     *widget.Button
	bots           *widget.Button
	// stepped is the entry stepping selected; its selection event, which
	// comes a tick later, has nothing left to do.
	stepped *discussionEntry
}

func (app *app) newDiscussionPanel(face *text.Face) {
	theme := app.theme
	scale := app.scale
	background := image.NewNineSliceColor(theme.HeaderBackground)
	panel := &discussionPanel{}
	panel.title = widget.NewText(
		widget.TextOpts.Text("", face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	panel.list = app.kit.List(face, 0,
		func(entry any) string { return entry.(*discussionEntry).line(time.Now()) },
		func(entry any) { app.selectDiscussion(entry.(*discussionEntry)) },
		widget.ListOpts.AllowReselect(),
	)
	listBox := &widgets.FixedHeight{
		Container: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		))),
		Height: int(140 * scale),
	}
	listBox.AddChild(panel.list)
	// The entry read in full sits on a lighter background, set apart from
	// the list above it.
	detail := image.NewNineSliceColor(theme.Raised)
	panel.area = widget.NewTextArea(
		widget.TextAreaOpts.ContainerOpts(widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(0, int(60*scale)))),
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: detail, Disabled: detail, Mask: detail}),
		widget.TextAreaOpts.SliderParams(app.kit.SliderParams()),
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
	panel.unresolved = app.newButton(face, "", "Show only the threads not resolved yet, or every entry again.", func() {
		panel.unresolvedOnly = !panel.unresolvedOnly
		app.fillDiscussion()
	})
	panel.bots = app.newButton(face, "", "Hide or show what bots wrote.", func() {
		panel.hideBots = !panel.hideBots
		app.fillDiscussion()
	})
	header := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(3),
		widget.GridLayoutOpts.Stretch([]bool{true, false, false}, nil),
		widget.GridLayoutOpts.Spacing(int(6*scale), 0),
		widget.GridLayoutOpts.Padding(&widget.Insets{Right: int(10 * scale), Top: int(3 * scale), Bottom: int(3 * scale)}),
	)))
	header.AddChild(panel.title, panel.unresolved, panel.bots)
	container.AddChild(header, listBox, panel.area)
	panel.panel = widgets.NewResizable(container, int(360*scale), scale, &app.theme.Theme)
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
		app.notices.Notify("No pull request open: p lists them")
		return
	}
	if !pull.hasDiscussion {
		app.notices.Notify("The discussion isn't read yet")
		return
	}
	app.fillDiscussion()
	app.right.AddChild(panel.panel)
	panel.open = true
}

func (app *app) closeDiscussion() {
	app.view.HighlightAnnotation("")
	app.right.RemoveChild(app.discussion.panel)
	app.discussion.open = false
}

func (app *app) discussionOpen() bool { return app.discussion != nil && app.discussion.open }

// fillDiscussion lists the discussion read last, keeping the panel's
// selection when its entry is still there.
func (app *app) fillDiscussion() {
	panel, discussion := app.discussion, app.pull.discussion
	var entries []*discussionEntry
	for _, entry := range discussionEntries(discussion) {
		if panel.keeps(entry) {
			entries = append(entries, entry)
		}
	}
	entries = append(entries, checkEntries(discussion, panel.expanded)...)
	panel.unresolved.SetText(map[bool]string{false: "Unresolved only", true: "All entries"}[panel.unresolvedOnly])
	panel.bots.SetText(map[bool]string{false: "Hide bots", true: "Show bots"}[panel.hideBots])
	panel.entries = make([]any, len(entries))
	for index, entry := range entries {
		panel.entries[index] = entry
	}
	panel.list.SetEntries(panel.entries)
	panel.title.Label = discussionTitle(discussion, len(entries))
	panel.area.SetText(app.discussionHint())
}

// discussionHint is what the panel says when no entry is read.
func (app *app) discussionHint() string {
	return markdown.Text("Click an entry to read it; a thread or a check's message also goes to its line. Escape closes.", hexColour(app.theme.Dim))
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
		which string
		read  int
		total int
	}{
		{"threads", "first", len(discussion.Threads), discussion.Totals.Threads},
		{"comments", "latest", len(discussion.Comments), discussion.Totals.Comments},
	} {
		if kind.total > kind.read {
			more = append(more, fmt.Sprintf("the %s %d of %d %s", kind.which, kind.read, kind.total, kind.name))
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
	case entry.check != nil:
		return checkLine(entry.check, entry.messages, now)
	case entry.message != nil:
		return "    " + messageLine(entry.message)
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
	case entry.check != nil:
		return entry.checkDetail(now)
	case entry.message != nil:
		return messageDetail(entry.message)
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
	if panel := app.discussion; entry == panel.stepped {
		panel.stepped = nil
		return
	}
	if panel := app.discussion; entry.check != nil && panel.expanded != entry.check {
		// Show this check's messages only, so the list stays short. The
		// list selects its new entry for the check a tick later, which
		// comes back here with nothing to refill.
		panel.expanded = entry.check
		app.fillDiscussion()
		for _, filled := range panel.entries {
			if filled.(*discussionEntry).check == entry.check {
				panel.list.SetSelectedEntry(filled)
			}
		}
	}
	app.showDetail(entry)
	switch {
	case entry.thread != nil:
		app.goToThread(entry.thread)
	case entry.message != nil:
		app.goToMessage(entry.message)
	}
}

// goToThread shows a thread's line: under it in a file of the review, or in
// the file at the pull request's head, opened as navigation opens one.
func (app *app) goToThread(thread *github.Thread) {
	app.view.HighlightAnnotation(threadKey(*thread))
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
		app.notices.Notify("Its line is no longer in the diff: it shows at the top of the file")
		return
	}
	line := thread.Line
	if line == 0 {
		line = thread.OriginalLine
	}
	if app.navigator == nil || app.navigator.root == "" {
		app.notices.Notify(threadPlace(thread) + " is not in this review")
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

// threadTarget is a thread as a target for the AI: the change its line is
// in, or the lines around it, with the thread itself and the pull request.
func (app *app) threadTarget(thread github.Thread) askTarget {
	place := threadPlace(&thread)
	target := askTarget{
		key:     "thread:" + thread.ID,
		about:   "the thread on " + place,
		context: ask.Context{Reviewing: app.title, Subject: "the review thread on " + place},
		change:  -1,
	}
	file, line := app.threadLine(thread)
	if file != nil && line >= 0 {
		if change := file.ChangeAt(line); change >= 0 {
			target = app.changeTarget(file, change, "")
		} else {
			first, last := max(0, line-threadContext), min(len(file.Diff.Lines)-1, line+threadContext)
			target.context = ask.UnitContext(file, first, last, line, "the lines around "+place, app.title, "")
			target.file = file
		}
		target.key, target.about = "thread:"+thread.ID, "the thread on "+place
	}
	target.context.Pull, target.context.Commits = app.pullBackground(), app.commitMessages()
	target.context.Threads = capText(writeThread(thread), maxThreads)
	return target
}

// threadContext is the lines either side of a thread's line given to the
// AI when the line is in no change.
const threadContext = 15

// threadLine finds a thread's line: placed in a file of the review, else in
// its file at the head as navigation reads it. -1 when it isn't found.
func (app *app) threadLine(thread github.Thread) (*review.File, int) {
	if app.pull != nil {
		for _, file := range app.view.Review().Files {
			if file.Diff.Path() != thread.Path {
				continue
			}
			for _, placed := range app.pull.placed[file] {
				if placed.thread.ID == thread.ID {
					return file, placed.line
				}
			}
			return file, -1
		}
	}
	if app.navigator == nil || app.navigator.root == "" {
		return nil, -1
	}
	source, err := app.navigator.source(thread.Path)
	if err != nil {
		return nil, -1
	}
	line := thread.Line
	if line == 0 {
		line = thread.OriginalLine
	}
	return source, codeview.LineOfNew(source.Diff.Lines, line)
}

// writeThread writes a thread out for a question: where, its state, and
// every comment.
func writeThread(thread github.Thread) string {
	var builder strings.Builder
	builder.WriteString("On " + threadPlace(&thread))
	if states := threadStates(&thread); len(states) > 0 {
		builder.WriteString(" (" + strings.Join(states, ", ") + ")")
	}
	builder.WriteString(":\n")
	for _, comment := range thread.Comments {
		fmt.Fprintf(&builder, "%s: %s\n", authorLabel(comment.Author, comment.Bot), strings.TrimSpace(comment.Body))
	}
	return builder.String()
}

// discussionMenu opens the menu of the Discussion panel's entry under a
// right-click: a thread's actions.
func (app *app) discussionMenu() {
	if !app.discussionOpen() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		return
	}
	x, y := ebiten.CursorPosition()
	found, ok := app.discussion.list.EntryAt(x, y)
	if !ok {
		return
	}
	entry := found.(*discussionEntry)
	if entry.thread == nil {
		return
	}
	app.discussion.list.SetSelectedEntry(entry)
	app.showDetail(entry)
	app.view.OpenMenuAt(app.threadActions(*entry.thread), stdimage.Pt(x, y))
}

// showDetail shows an entry in full under the list.
func (app *app) showDetail(entry *discussionEntry) {
	app.discussion.area.SetText(markdown.Render(entry.detail(time.Now()), app.markdownStyle()))
}
