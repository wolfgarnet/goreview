package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
)

// maxMove is how far a thread's line may have moved, in lines, and still be
// found by its text. Further, and it goes to the top of its file.
const maxMove = 40

// maxBackground and maxThreads cap what the pull request adds to a question,
// in bytes, so a long one doesn't swamp the change.
const (
	maxBackground = 4096
	maxThreads    = 4096
)

// discussionResult is a discussion read in the background, for the pull
// request and head it was read for.
type discussionResult struct {
	number     int
	head       string
	discussion github.Discussion
	err        error
}

// placedThread is a thread on a line of a review file, -1 for none; first
// is the first line it is about, line itself for a thread on one line.
type placedThread struct {
	line   int
	first  int
	thread github.Thread
}

// readDiscussion reads the threads and checks of the pull request on show,
// in the background; pollDiscussion takes them.
func (app *app) readDiscussion() {
	pull := app.pull
	if pull == nil || pull.opened.Pull.Number == 0 {
		return
	}
	results := make(chan discussionResult, 1)
	pull.reading = results
	client, opened := pull.client, pull.opened
	go func() {
		discussion, err := client.Discussion(opened.Pull)
		results <- discussionResult{number: opened.Pull.Number, head: opened.Pull.HeadRefOid, discussion: discussion, err: err}
	}()
}

// pollDiscussion takes a discussion read in the background, on the UI's
// goroutine. One read for another pull request or head is dropped.
func (app *app) pollDiscussion() {
	pull := app.pull
	if pull == nil || pull.reading == nil {
		return
	}
	select {
	case result := <-pull.reading:
		pull.reading = nil
		if result.number != pull.opened.Pull.Number || result.head != pull.opened.Pull.HeadRefOid {
			return
		}
		if result.err != nil {
			// Threads and checks are extra: the review goes on without them.
			log.Printf("reading threads and checks of #%d: %s", result.number, result.err.Error())
			if !pull.detected {
				app.notices.Notify("Threads and checks not read: " + result.err.Error())
			}
			return
		}
		pull.discussion, pull.hasDiscussion = result.discussion, true
		app.showBanner()
		app.placeDiscussion()
		if app.discussionOpen() {
			app.fillDiscussion()
		}
	default:
	}
}

// showBanner writes the header line: the pull request, and its checks.
func (app *app) showBanner() {
	pull := app.pull
	label := pull.opened.Pull.Header()
	if summary := pull.discussion.Summary(); pull.hasDiscussion && summary != "" {
		label += " · " + summary
	}
	if counts := discussionCounts(pull.discussion); pull.hasDiscussion && counts != "" {
		label += " · " + counts + " (d)"
	}
	pull.banner.Label = label
}

// placeDiscussion puts the threads and check messages under their lines in
// every file of the review on show.
func (app *app) placeDiscussion() {
	pull := app.pull
	if pull == nil {
		return
	}
	app.view.ClearAnnotations()
	pull.placed = map[*review.File][]placedThread{}
	pull.threads = map[string]github.Thread{}
	if !pull.hasDiscussion {
		return
	}
	now := time.Now()
	posted, err := github.ReadPosted(pull.folder, pull.opened.Pull.Number)
	if err != nil {
		posted = github.Posted{} // then every note shows: nothing is lost
	}
	for _, file := range app.view.Review().Files {
		path := file.Diff.Path()
		var annotations []codeview.Annotation
		for _, thread := range pull.discussion.Threads {
			if thread.Path != path {
				continue
			}
			line := placeThread(file.Diff, thread)
			first := placeStart(file.Diff, thread, line)
			pull.placed[file] = append(pull.placed[file], placedThread{line: line, first: first, thread: thread})
			annotation := threadAnnotation(thread, line, now)
			annotation.Scope, annotation.First, annotation.Old = line >= 0, first, thread.Side == "LEFT"
			pull.threads[annotation.Key] = thread
			annotations = append(annotations, annotation)
		}
		for _, message := range pull.discussion.Annotations {
			if message.Path != path {
				continue
			}
			line := placeLine(file.Diff, "RIGHT", message.Line, "")
			annotations = append(annotations, checkAnnotation(message, line))
		}
		if len(annotations) > 0 {
			app.view.SetAnnotations(file, annotations)
		}
		if hidden := postedNotes(file, pull.placed[file], posted); len(hidden) > 0 {
			app.view.HideNotes(file, hidden)
		}
	}
	app.view.SetRangeNoteStates(postedRangeNotes(app.view.Review(), pull.placed, posted))
}

// postedRangeNotes say which notes on selected lines were posted: hidden
// when a thread on their lines has a comment that reads as the note, else
// labelled posted, as a note in the review's message is.
func postedRangeNotes(reviewed *review.Review, placed map[*review.File][]placedThread, posted github.Posted) map[string]codeview.RangeNoteState {
	states := map[string]codeview.RangeNoteState{}
	for _, note := range reviewed.AllRangeNotes() {
		if posted.Has(rangeKey(note), note.Note) {
			states[note.ID] = codeview.RangeNotePosted
		}
	}
	for _, file := range reviewed.Files {
		for _, note := range file.Placed {
			if states[note.ID] != codeview.RangeNotePosted || note.Lost() {
				continue
			}
			for _, thread := range placed[file] {
				if thread.line < note.First || thread.line > note.Last {
					continue
				}
				for _, comment := range thread.thread.Comments {
					if strings.TrimSpace(comment.Body) == strings.TrimSpace(note.Note) {
						states[note.ID] = codeview.RangeNoteHidden
					}
				}
			}
		}
	}
	return states
}

// postedNotes are the changes whose note was posted and is now a comment in
// a thread on the change's lines: the thread shows it, so the note needn't.
// A note edited since it was posted, or whose thread isn't read yet, stays.
func postedNotes(file *review.File, threads []placedThread, posted github.Posted) map[int]bool {
	hidden := map[int]bool{}
	for index, change := range file.Changes {
		note := strings.TrimSpace(file.Notes[index])
		if note == "" || !posted.Has(change.ID, file.Notes[index]) {
			continue
		}
		for _, placed := range threads {
			if placed.line < change.First || placed.line > change.Last {
				continue
			}
			for _, comment := range placed.thread.Comments {
				if strings.TrimSpace(comment.Body) == note {
					hidden[index] = true
				}
			}
		}
	}
	return hidden
}

// placeThread finds a thread's line in a review file, or -1.
func placeThread(file *diff.File, thread github.Thread) int {
	if thread.Line == 0 {
		return -1 // outdated: its line is gone
	}
	return placeLine(file, thread.Side, thread.Line, thread.Text)
}

// placeStart finds the first line of a thread on several lines, placed at
// line: line itself for a thread on one, or when its start isn't found.
func placeStart(file *diff.File, thread github.Thread, line int) int {
	if line < 0 || thread.StartLine == 0 || thread.Line == 0 {
		return line
	}
	side := thread.StartSide
	if side == "" {
		side = thread.Side
	}
	first := placeLine(file, side, thread.StartLine, thread.StartText)
	if first < 0 || first > line {
		return line
	}
	return first
}

// placeLine finds a line, numbered on one side (LEFT is the old file), in a
// review file. With its text known, a line that reads otherwise is looked
// for nearby by that text, nearest first, since the review may not be at
// the head the line was numbered on.
func placeLine(file *diff.File, side string, number int, text string) int {
	oldSide, newSide := file.Sides()
	lines := newSide.Lines
	if side == "LEFT" {
		lines = oldSide.Lines
	}
	at := number - 1
	reads := func(index int) bool {
		return index >= 0 && index < len(lines) && (text == "" || file.Lines[lines[index]].Text == text)
	}
	if reads(at) {
		return lines[at]
	}
	if text == "" {
		return -1
	}
	for distance := 1; distance <= maxMove; distance++ {
		for _, index := range []int{at - distance, at + distance} {
			if reads(index) {
				return lines[index]
			}
		}
	}
	return -1
}

// threadKey is a thread's annotation key: kept across reads, so a thread
// stays open or closed.
func threadKey(thread github.Thread) string {
	if len(thread.Comments) == 0 {
		return ""
	}
	first := thread.Comments[0]
	return fmt.Sprintf("thread:%s:%s:%d", thread.Path, first.Author, first.At.Unix())
}

// threadAnnotation shows a thread: its first comment's first line and how
// many replies, open to all of it while it is under discussion.
func threadAnnotation(thread github.Thread, line int, now time.Time) codeview.Annotation {
	annotation := codeview.Annotation{Line: line, Label: "talk", Tone: codeview.ToneComment, Open: true}
	var summary strings.Builder
	if len(thread.Comments) > 0 {
		first := thread.Comments[0]
		fmt.Fprintf(&summary, "%s: %s", authorLabel(first.Author, first.Bot), firstLine(first.Body))
		annotation.Key = threadKey(thread)
	}
	if replies := len(thread.Comments) - 1; replies == 1 {
		summary.WriteString(" (1 reply)")
	} else if replies > 1 {
		fmt.Fprintf(&summary, " (%d replies)", replies)
	}
	var state []string
	if thread.Resolved {
		state = append(state, "resolved")
	}
	if thread.Outdated {
		state = append(state, "outdated")
	}
	if line < 0 && thread.Line > 0 {
		state = append(state, fmt.Sprintf("was line %d", thread.Line))
	}
	if len(state) > 0 {
		annotation.Tone, annotation.Open = codeview.ToneDone, false
		fmt.Fprintf(&summary, " · %s", strings.Join(state, ", "))
	}
	if line < 0 {
		annotation.Open = false
	}
	annotation.Summary = summary.String()
	// Open, the first comment's author heads it and every comment follows
	// in full, so nothing shows twice.
	var body []string
	for index, comment := range thread.Comments {
		heading := fmt.Sprintf("%s, %s:", authorLabel(comment.Author, comment.Bot), when(comment.At, now))
		if index == 0 {
			annotation.OpenSummary = heading
			if len(state) > 0 {
				annotation.OpenSummary += " · " + strings.Join(state, ", ")
			}
			body = append(body, strings.TrimSpace(comment.Body))
			continue
		}
		body = append(body, heading+"\n"+strings.TrimSpace(comment.Body))
	}
	annotation.Body = strings.Join(body, "\n\n")
	return annotation
}

// checkAnnotation shows a check's message; failures start open.
func checkAnnotation(message github.Annotation, line int) codeview.Annotation {
	annotation := codeview.Annotation{
		Key:  fmt.Sprintf("check:%s:%s:%d:%s", message.Check, message.Path, message.Line, message.Title),
		Line: line,
		Body: message.Message,
	}
	switch message.Level {
	case "failure":
		annotation.Label, annotation.Tone, annotation.Open = "fail", codeview.ToneFailure, line >= 0
	case "warning":
		annotation.Label, annotation.Tone = "warn", codeview.ToneWarning
	default:
		annotation.Label, annotation.Tone = "info", codeview.ToneDone
	}
	title := message.Title
	if title == "" {
		title = firstLine(message.Message)
	}
	annotation.Summary = message.Check + ": " + title
	if line < 0 {
		annotation.Summary += fmt.Sprintf(" · line %d", message.Line)
	}
	return annotation
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return strings.TrimSpace(text[:index]) + " …"
	}
	return text
}

// pullBackground is the pull request's title and description for a
// question, cut to maxBackground; "" outside a pull request.
func (app *app) pullBackground() string {
	pull := app.pull
	if pull == nil || pull.opened.Pull.Number == 0 {
		return ""
	}
	return capText(pull.opened.Pull.Name()+"\n\n"+strings.TrimSpace(pull.opened.Pull.Body), maxBackground)
}

// maxCommitMessages caps the commit messages sent to an AI, in bytes.
const maxCommitMessages = 4096

// commitMessages are the messages of the commits under review, for an AI:
// all the range's, not only the one picked, as they tell what the whole is
// for.
func (app *app) commitMessages() string {
	if app.picker == nil {
		return ""
	}
	return app.picker.commitRange.Messages(maxCommitMessages)
}

// threadsBetween are the threads on the lines first to last of a file,
// written out for a question, cut to maxThreads.
func (app *app) threadsBetween(file *review.File, first int, last int) string {
	pull := app.pull
	if pull == nil {
		return ""
	}
	var threads []string
	for _, placed := range pull.placed[file] {
		if placed.line < first || placed.line > last {
			continue
		}
		var comments []string
		for _, comment := range placed.thread.Comments {
			comments = append(comments, authorLabel(comment.Author, comment.Bot)+": "+strings.TrimSpace(comment.Body))
		}
		state := ""
		if placed.thread.Resolved {
			state = " (resolved)"
		}
		line := file.Diff.Lines[placed.line]
		threads = append(threads, fmt.Sprintf("On the line %q%s:\n%s", strings.TrimSpace(line.Text), state, strings.Join(comments, "\n")))
	}
	return capText(strings.Join(threads, "\n\n"), maxThreads)
}

// capText cuts text to at most limit bytes, at a rune, saying so.
func capText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "\n(cut)"
}

func utf8RuneStart(character byte) bool { return character&0xC0 != 0x80 }
