// Package export writes a review's notes as Markdown, to hand back to the
// author of the change — a person, or an AI to paste them to.
package export

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/codereview/diff"
	"github.com/wolfgarnet/codereview/review"
)

// MaxSnippetLines caps the diff lines quoted under a note; a longer change is
// cut with a line saying how much was left out.
const MaxSnippetLines = 30

// Markdown is every note in the review, file by file in review order, each
// with where it is, the change it is on, and the note itself. title names
// what was reviewed. With no notes it says so.
func Markdown(reviewed *review.Review, title string) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# Review notes: %s\n", title)

	count := 0
	for _, file := range reviewed.Files {
		if file.NoteCount() == 0 {
			continue
		}
		fmt.Fprintf(&builder, "\n## %s\n", file.Diff.Path())
		for index, note := range file.Notes {
			if note == "" {
				continue
			}
			count++
			builder.WriteString("\n" + Change(file, index))
		}
	}
	if count == 0 {
		builder.WriteString("\nNo notes.\n")
	}
	return builder.String()
}

// Change is one change in the export's shape: a heading with its location,
// the change as a diff, and its note quoted when it has one.
func Change(file *review.File, index int) string {
	var builder strings.Builder
	change := file.Changes[index]
	fmt.Fprintf(&builder, "### %s\n\n", Location(file.Diff, change))
	writeSnippet(&builder, file.Diff.Lines[change.First:change.Last+1])
	if note := file.Notes[index]; note != "" {
		builder.WriteString("\n")
		for _, line := range strings.Split(note, "\n") {
			fmt.Fprintf(&builder, "> %s\n", line)
		}
	}
	return builder.String()
}

// Location names a change's lines as path:first-last in the new file, or in
// the old file for a change that only removes lines.
func Location(file *diff.File, change review.Change) string {
	first, last, side := 0, 0, ""
	for _, line := range file.Lines[change.First : change.Last+1] {
		if line.Kind == diff.Added {
			if first == 0 {
				first = line.New
			}
			last = line.New
		}
	}
	if first == 0 {
		path := file.OldPath
		if path == "" {
			path = file.Path()
		}
		for _, line := range file.Lines[change.First : change.Last+1] {
			if first == 0 {
				first = line.Old
			}
			last = line.Old
		}
		side = " (removed; old line numbers)"
		return fmt.Sprintf("%s%s%s", path, lineRange(first, last), side)
	}
	return fmt.Sprintf("%s%s", file.Path(), lineRange(first, last))
}

func lineRange(first int, last int) string {
	if first == last {
		return fmt.Sprintf(":%d", first)
	}
	return fmt.Sprintf(":%d-%d", first, last)
}

// writeSnippet quotes the change's lines as a diff block. The fence is
// longer than any run of backticks in the code, so code containing ``` does
// not end it early.
func writeSnippet(builder *strings.Builder, lines []diff.Line) {
	fence := "```"
	for _, line := range lines {
		for strings.Contains(line.Text, fence) {
			fence += "`"
		}
	}
	builder.WriteString(fence + "diff\n")
	for index, line := range lines {
		if index == MaxSnippetLines {
			fmt.Fprintf(builder, "… %d more lines\n", len(lines)-MaxSnippetLines)
			break
		}
		prefix := "+"
		if line.Kind == diff.Removed {
			prefix = "-"
		}
		builder.WriteString(prefix + line.Text + "\n")
	}
	builder.WriteString(fence + "\n")
}
