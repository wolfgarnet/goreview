package ask

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/review"
)

// maxCodeLines caps the code around a change sent with a question; the
// agent can read the rest of the file itself.
const maxCodeLines = 200

// maxUnitLines caps a unit of code asked about; it is the subject, so more
// of it is sent than of the code around a change.
const maxUnitLines = 400

// maxUnitChanges caps the changes under review sent with a unit.
const maxUnitChanges = 5

// Context is what a question is asked about.
type Context struct {
	// Reviewing names what is under review: a range or a commit.
	Reviewing string
	// Subject names what is asked about when it is not a change: "func
	// fetch in github/fetch.go, lines 10–40".
	Subject string
	// Change is the change with its location, its diff and its note, as
	// the notes export writes it; for a subject, the changes in it.
	Change string
	// Code is the code unit around the change, as it is now, numbered; for
	// a subject, its code.
	Code string
	// Old says Code is from before the changes: a unit on removed lines.
	Old bool
	// Pull is the pull request under review: its title and description.
	Pull string
	// Commits are the commit messages under review, oldest first.
	Commits string
	// Threads are the review threads on the code asked about, written out.
	Threads string
	// Notes are the reviewer's notes on selected lines of the code asked
	// about, written out.
	Notes string
	// Selection is the text the reviewer selected, if any.
	Selection string
	// Docs are the documents the agent is asked to read first.
	Docs []Doc
}

// Turn is one question and its answer.
type Turn struct {
	Question string
	Answer   string
}

const instructions = `You are helping someone review a code change in the repository in the
current directory. Read any files you need, but do not change anything: no
edits, no commands that modify files or state. Answer the question directly
and concisely, in plain text; quote code only where it helps.`

// ChangeContext gathers the context of change index in file: the change as
// the export shows it, and the code unit the view keeps around it.
func ChangeContext(file *review.File, index int, reviewing string, selection string) Context {
	return Context{
		Reviewing: reviewing,
		Change:    export.Change(file, index),
		Code:      unitCode(file, file.Changes[index]),
		Selection: selection,
	}
}

// unitCode is the code around a change as it is now, each line numbered:
// the ranges the view keeps that touch the change, else ten lines either
// side, capped at maxCodeLines. Removed lines are left out; the diff shows
// them.
func unitCode(file *review.File, change review.Change) string {
	first, last := change.First-10, change.Last+10
	touched := false
	for _, kept := range file.Keep {
		if kept.Last < change.First || kept.First > change.Last {
			continue
		}
		if !touched {
			first, last, touched = kept.First, kept.Last, true
		}
		first, last = min(first, kept.First), max(last, kept.Last)
	}
	first, last = max(first, 0), min(last, len(file.Diff.Lines)-1)
	if last-first+1 > maxCodeLines {
		middle := (change.First + change.Last) / 2
		first = max(0, middle-maxCodeLines/2)
		last = min(len(file.Diff.Lines)-1, first+maxCodeLines-1)
	}
	var builder strings.Builder
	for _, line := range file.Diff.Lines[first : last+1] {
		if line.Kind == diff.Removed {
			continue
		}
		fmt.Fprintf(&builder, "%5d  %s\n", line.New, line.Text)
	}
	return builder.String()
}

// UnitContext gathers the context of a unit of code, diff lines first to
// last: its code, numbered, from the side line is on, and the changes under
// review in it.
func UnitContext(file *review.File, first int, last int, line int, name string, reviewing string, selection string) Context {
	old := file.Diff.Lines[line].Kind == diff.Removed
	var lines []diff.Line
	clicked := 0
	for index := first; index <= last; index++ {
		candidate := file.Diff.Lines[index]
		if old && candidate.Kind == diff.Added || !old && candidate.Kind == diff.Removed {
			continue
		}
		if index <= line {
			clicked = len(lines)
		}
		lines = append(lines, candidate)
	}
	cut := ""
	if len(lines) > maxUnitLines {
		start := max(0, min(clicked-maxUnitLines/2, len(lines)-maxUnitLines))
		lines = lines[start : start+maxUnitLines]
		cut = " (cut to the lines around the one asked about)"
	}
	number := func(line diff.Line) int {
		if old {
			return line.Old
		}
		return line.New
	}
	var code strings.Builder
	for _, unitLine := range lines {
		fmt.Fprintf(&code, "%5d  %s\n", number(unitLine), unitLine.Text)
	}

	var changes []string
	for index, change := range file.Changes {
		if change.Last < first || change.First > last {
			continue
		}
		if len(changes) == maxUnitChanges {
			changes = append(changes, "(and more)\n")
			break
		}
		changes = append(changes, export.Change(file, index))
	}
	firstNumber, lastNumber := 0, 0
	if len(lines) > 0 {
		firstNumber, lastNumber = number(lines[0]), number(lines[len(lines)-1])
	}
	return Context{
		Reviewing: reviewing,
		Subject:   fmt.Sprintf("%s in %s, lines %d–%d%s", name, file.Diff.Path(), firstNumber, lastNumber, cut),
		Change:    strings.Join(changes, "\n"),
		Code:      code.String(),
		Old:       old,
		Selection: selection,
	}
}

// FirstPrompt is the prompt for the first question about a change.
func FirstPrompt(context Context, question string) string {
	var builder strings.Builder
	builder.WriteString(instructions + "\n")
	writeContext(&builder, context)
	fmt.Fprintf(&builder, "\nQuestion:\n%s\n", question)
	return builder.String()
}

// FollowUpPrompt is the prompt for a question in a conversation the agent
// keeps itself: the question alone.
func FollowUpPrompt(question string) string { return question + "\n" }

// TranscriptPrompt is the prompt for a follow-up to an agent that keeps no
// conversation: everything again, the turns so far, and the new question.
func TranscriptPrompt(context Context, turns []Turn, question string) string {
	var builder strings.Builder
	builder.WriteString(instructions + "\n")
	writeContext(&builder, context)
	builder.WriteString("\nThe conversation so far:\n")
	for _, turn := range turns {
		fmt.Fprintf(&builder, "\nQuestion: %s\nAnswer: %s\n", turn.Question, turn.Answer)
	}
	fmt.Fprintf(&builder, "\nNew question:\n%s\n", question)
	return builder.String()
}

func writeContext(builder *strings.Builder, context Context) {
	if context.Reviewing != "" {
		fmt.Fprintf(builder, "\nUnder review: %s\n", context.Reviewing)
	}
	if context.Pull != "" {
		fmt.Fprintf(builder, "\nThe pull request:\n%s\n", context.Pull)
	}
	if context.Commits != "" {
		fmt.Fprintf(builder, "\nThe commit messages, oldest first (the author's account, not proof of what the code does):\n%s", context.Commits)
	}
	if docs := DocsText(context.Docs); docs != "" {
		builder.WriteString("\n" + docs)
	}
	if context.Subject == "" {
		fmt.Fprintf(builder, "\nThe change:\n%s", context.Change)
		if context.Code != "" {
			fmt.Fprintf(builder, "\nThe code around it, as it is now (line numbers on the left):\n%s", context.Code)
		}
	} else {
		fmt.Fprintf(builder, "\nThe question is about %s.\n", context.Subject)
		when := "as it is now"
		if context.Old {
			when = "as it was before the changes under review"
		}
		if context.Code != "" {
			fmt.Fprintf(builder, "\nIts code, %s (line numbers on the left):\n%s", when, context.Code)
		}
		if context.Change != "" {
			fmt.Fprintf(builder, "\nThe changes under review in it:\n%s", context.Change)
		}
	}
	if context.Selection != "" {
		fmt.Fprintf(builder, "\nThe reviewer selected this text:\n%s\n", context.Selection)
	}
	if context.Threads != "" {
		fmt.Fprintf(builder, "\nReview threads on it:\n%s\n", context.Threads)
	}
	if context.Notes != "" {
		fmt.Fprintf(builder, "\nThe reviewer's notes on these lines:\n%s\n", context.Notes)
	}
}
