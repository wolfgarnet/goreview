package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/navigate"
)

// maxCheckOutput caps a check's output in the detail; logs can be long.
const maxCheckOutput = 64 * 1024

// checkOrder puts failing checks first, then running ones, then the rest.
var checkOrder = map[github.CheckState]int{
	github.CheckFailed:  0,
	github.CheckPending: 1,
	github.CheckPassed:  2,
	github.CheckSkipped: 3,
}

// checkMarks mark a check's state with glyphs the code font has.
var checkMarks = map[github.CheckState]string{
	github.CheckFailed:  "×",
	github.CheckPending: "●",
	github.CheckPassed:  "√",
	github.CheckSkipped: "–",
}

// checkEntries are the checks on the head, failing first; the expanded one
// is followed by its messages on lines.
func checkEntries(discussion github.Discussion, expanded *github.Check) []*discussionEntry {
	checks := make([]*github.Check, len(discussion.Checks))
	for index := range discussion.Checks {
		checks[index] = &discussion.Checks[index]
	}
	sort.SliceStable(checks, func(first int, second int) bool {
		return checkOrder[checks[first].State] < checkOrder[checks[second].State]
	})
	var entries []*discussionEntry
	for _, check := range checks {
		entry := &discussionEntry{at: check.Started, check: check}
		entries = append(entries, entry)
		for index := range discussion.Annotations {
			message := &discussion.Annotations[index]
			if message.Check != check.Name {
				continue
			}
			entry.messages++
			if check == expanded {
				entries = append(entries, &discussionEntry{at: check.Started, message: message})
			}
		}
	}
	return entries
}

// checkSource names what ran a check: its app, and its workflow.
func checkSource(check *github.Check) string {
	return strings.Join(nonEmpty(check.App, check.Workflow), " / ")
}

// checkProgress says how a check went: "failed after 3 m", "running for
// 40 s", "passed".
func checkProgress(check *github.Check, now time.Time) string {
	took := ""
	if !check.Started.IsZero() && !check.Completed.IsZero() {
		took = duration(check.Completed.Sub(check.Started))
	}
	switch check.State {
	case github.CheckFailed:
		if took != "" {
			return "failed after " + took
		}
		return "failed"
	case github.CheckPending:
		if !check.Started.IsZero() {
			return "running for " + duration(now.Sub(check.Started))
		}
		return "waiting"
	case github.CheckPassed:
		if took != "" {
			return "passed in " + took
		}
		return "passed"
	}
	return "skipped"
}

// checkLine is a check's line in the list, counting its messages.
func checkLine(check *github.Check, messages int, now time.Time) string {
	parts := append([]string{checkMarks[check.State] + " " + check.Name}, nonEmpty(checkSource(check))...)
	parts = append(parts, checkProgress(check, now))
	if messages > 0 {
		parts = append(parts, plural(messages, "message"))
	}
	return strings.Join(parts, " · ")
}

// messageLine is a check's message on a line: "a.go:12 · warning · title".
func messageLine(message *github.Annotation) string {
	title := message.Title
	if title == "" {
		title = firstLine(message.Message)
	}
	return strings.Join(nonEmpty(fmt.Sprintf("%s:%d", message.Path, message.Line), message.Level, title), " · ")
}

// checkDetail is a check in full: its state, output and messages, and a
// link to its page.
func (entry *discussionEntry) checkDetail(now time.Time) string {
	check := entry.check
	parts := []string{strings.Join(append([]string{"**" + check.Name + "**"}, append(nonEmpty(checkSource(check)), checkProgress(check, now))...), " · ")}
	var output []string
	if check.Title != "" {
		output = append(output, "### "+check.Title)
	}
	output = append(output, nonEmpty(strings.TrimSpace(check.Summary), strings.TrimSpace(check.Text))...)
	switch text := strings.Join(output, "\n\n"); {
	case text == "":
		parts = append(parts, "*No output.*")
	case len(text) > maxCheckOutput:
		parts = append(parts, strings.TrimSuffix(capText(text, maxCheckOutput), "\n(cut)")+"\n\n*(cut: the rest is on its page)*")
	default:
		parts = append(parts, text)
	}
	if check.Link != "" {
		parts = append(parts, "Its page: "+check.Link)
	}
	return strings.Join(parts, "\n\n")
}

// messageDetail is a check's message on a line in full.
func messageDetail(message *github.Annotation) string {
	text := fmt.Sprintf("**%s** · `%s:%d` · %s", message.Check, message.Path, message.Line, message.Level)
	if message.Title != "" {
		text += "\n\n### " + message.Title
	}
	return text + "\n\n" + strings.TrimSpace(message.Message)
}

// goToMessage shows a check message's line: in a file of the review, or in
// the file at the head, opened as navigation opens one.
func (app *app) goToMessage(message *github.Annotation) {
	place := fmt.Sprintf("%s:%d", message.Path, message.Line)
	for index, file := range app.view.Review().Files {
		if file.Diff.Path() != message.Path {
			continue
		}
		app.pushPlace(app.view.Place())
		if line := placeLine(file.Diff, "RIGHT", message.Line, ""); line >= 0 {
			app.view.ShowReviewIndex(index, line)
			return
		}
		app.view.ShowReviewIndex(index, 0)
		app.notices.Notify(place + " is not in the diff: its message shows at the top of the file")
		return
	}
	if app.navigator == nil || app.navigator.root == "" {
		app.notices.Notify(place + " is not in this review")
		return
	}
	app.jump(navigate.Location{Path: message.Path, Line: max(message.Line, 1), Column: 1})
}

// duration is a time taken, rounded: "40 s", "3 m", "1 h 5 m".
func duration(span time.Duration) string {
	switch {
	case span < time.Minute:
		return fmt.Sprintf("%d s", int(span.Seconds()))
	case span < time.Hour:
		return fmt.Sprintf("%d m", int(span.Minutes()))
	}
	hours := int(span.Hours())
	if minutes := int(span.Minutes()) % 60; minutes > 0 {
		return fmt.Sprintf("%d h %d m", hours, minutes)
	}
	return fmt.Sprintf("%d h", hours)
}

// nonEmpty keeps the texts that aren't empty.
func nonEmpty(texts ...string) []string {
	var kept []string
	for _, text := range texts {
		if text != "" {
			kept = append(kept, text)
		}
	}
	return kept
}
