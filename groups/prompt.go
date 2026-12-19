package groups

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// DefaultMaxDiffLines is how much of each change's diff is sent.
const DefaultMaxDiffLines = 40

// DefaultInstructions say how to group; the answer's format is fixed and
// added after them.
const DefaultInstructions = `Group the changes below by the functionality they serve, so a reviewer can read and approve one piece of functionality at a time. Name groups after what they do, not after files. Order groups as they are best read: what others build on first; tests, renames, formatting, moves and generated code last. In each summary, say what the group does and anything a reviewer should look at closely.`

// format is the answer asked for; Parse reads it.
const format = `Answer with JSON only, in this shape:
{"groups": [
  {"title": "...", "summary": "...", "groups": [
    {"title": "...", "summary": "...", "changes": ["c1", "c4"]},
    {"title": "...", "summary": "...", "mechanical": true, "changes": ["c2"]}]}
]}
Rules:
- Groups nest at most three levels. A group holds either groups or changes, never both.
- Every change ID appears exactly once.
- A title is at most 60 characters. A summary is two or three sentences.
- Set "mechanical": true only on a group of renames, formatting, moved code or generated code.
Do not change any files.`

// Request is what goes with the changes when asking for groups.
type Request struct {
	// Instructions say how to group; DefaultInstructions when "".
	Instructions string
	// Reviewing names what is under review.
	Reviewing string
	// Pull is the pull request's title and description, "" for none.
	Pull string
	// Commits are the commit messages, oldest first, "" for none.
	Commits string
	// Docs lists the documents to read first, "" for none.
	Docs string
	// MaxDiffLines cuts each change's diff.
	MaxDiffLines int
	// Unit names the code unit around a change, such as "func fetch"; nil
	// or "" for none.
	Unit func(file *review.File, change int) string
	// Commit names the commit a change's lines came from, by its subject;
	// nil or "" for none.
	Commit func(file *review.File, change int) string
	// MaxPrompt is the longest prompt sent, in bytes: a review whose
	// prompt is longer is grouped from descriptions of its files, made in
	// batches. 0 means no limit.
	MaxPrompt int
}

// DefaultMaxPrompt is about 75,000 tokens: room in an agent's context for
// the answer and its own instructions.
const DefaultMaxPrompt = 300000

// Prompt asks for the review's changes to be grouped. The changes are
// named c1, c2, … in the prompt; refs maps those back, c1 first.
func Prompt(reviewed *review.Review, request Request) (prompt string, refs []Ref) {
	return groupingPrompt(reviewed, request, nil)
}

// DescribedPrompt asks for the review's changes to be grouped when their
// diffs are too much for one prompt: each file is given with what an
// earlier answer said it does, and each change with its place alone.
func DescribedPrompt(reviewed *review.Review, request Request, descriptions map[string]string) (prompt string, refs []Ref) {
	if descriptions == nil {
		descriptions = map[string]string{}
	}
	return groupingPrompt(reviewed, request, descriptions)
}

// groupingPrompt is Prompt, or with descriptions DescribedPrompt.
func groupingPrompt(reviewed *review.Review, request Request, descriptions map[string]string) (string, []Ref) {
	var builder strings.Builder
	instructions := strings.TrimSpace(request.Instructions)
	if instructions == "" {
		instructions = DefaultInstructions
	}
	builder.WriteString(instructions + "\n\n" + format + "\n")
	writeAccount(&builder, request)

	if descriptions != nil {
		builder.WriteString("\nThe change is too large to send every diff. Each file comes with a short description of what its changes do; each change with its place.\n")
	}
	builder.WriteString("\nThe files changed:\n")
	for _, file := range reviewed.Files {
		if len(file.Changes) == 0 {
			continue
		}
		fmt.Fprintf(&builder, "- %s (%s)\n", file.Diff.Path(), fileStatus(file))
		if description := descriptions[file.Diff.Path()]; description != "" {
			fmt.Fprintf(&builder, "  %s\n", description)
		}
	}
	var refs []Ref
	builder.WriteString("\nThe changes:\n")
	for _, file := range reviewed.Files {
		for index, change := range file.Changes {
			refs = append(refs, Ref{Path: file.Diff.Path(), ID: change.ID})
			fmt.Fprintf(&builder, "\n[c%d] %s", len(refs), changeHeading(file, index, request))
			if descriptions == nil {
				builder.WriteString(changeDiff(file, change, request.MaxDiffLines))
			}
		}
	}
	return builder.String(), refs
}

// writeAccount writes what is under review and the author's account of it.
func writeAccount(builder *strings.Builder, request Request) {
	if request.Reviewing != "" {
		fmt.Fprintf(builder, "\nUnder review: %s\n", request.Reviewing)
	}
	if request.Pull != "" || request.Commits != "" {
		builder.WriteString("\nThe author's account of the changes follows. It says what was meant, not proof of what the code does.\n")
	}
	if request.Pull != "" {
		fmt.Fprintf(builder, "\nThe pull request:\n%s\n", strings.TrimSpace(request.Pull))
	}
	if request.Commits != "" {
		fmt.Fprintf(builder, "\nThe commit messages, oldest first:\n%s\n", strings.TrimSpace(request.Commits))
	}
	if request.Docs != "" {
		builder.WriteString("\n" + request.Docs)
	}
}

// fileStatus says how a file changed.
func fileStatus(file *review.File) string {
	if file.Diff.Status == diff.Renamed {
		return "renamed from " + file.Diff.OldPath
	}
	return map[diff.Status]string{diff.Modified: "changed", diff.AddedFile: "added", diff.DeletedFile: "deleted"}[file.Diff.Status]
}

// changeHeading is a change's line: its place, the unit around it and the
// commit it came from, when known.
func changeHeading(file *review.File, index int, request Request) string {
	heading := changePlace(file, file.Changes[index])
	if request.Unit != nil {
		if unit := request.Unit(file, index); unit != "" {
			heading += " in " + unit
		}
	}
	if request.Commit != nil {
		if commit := request.Commit(file, index); commit != "" {
			heading += fmt.Sprintf(" (from the commit %q)", commit)
		}
	}
	return heading + "\n"
}

// changePlace is where a change is: path and new lines, or old lines for a
// change that only removes.
func changePlace(file *review.File, change review.Change) string {
	first, last := 0, 0
	removed := ""
	for _, line := range file.Diff.Lines[change.First : change.Last+1] {
		number := line.New
		if line.Kind == diff.Removed {
			if change.Added > 0 {
				continue
			}
			number, removed = line.Old, " (removed, old lines)"
		}
		if first == 0 {
			first = number
		}
		last = number
	}
	if first == last {
		return fmt.Sprintf("%s:%d%s", file.Diff.Path(), first, removed)
	}
	return fmt.Sprintf("%s:%d-%d%s", file.Diff.Path(), first, last, removed)
}

// changeDiff is a change's lines, +/- marked, cut to limit lines.
func changeDiff(file *review.File, change review.Change, limit int) string {
	var builder strings.Builder
	lines := file.Diff.Lines[change.First : change.Last+1]
	for index, line := range lines {
		if limit > 0 && index == limit {
			fmt.Fprintf(&builder, "… (%d more lines)\n", len(lines)-limit)
			break
		}
		marker := " "
		switch line.Kind {
		case diff.Added:
			marker = "+"
		case diff.Removed:
			marker = "-"
		}
		builder.WriteString(marker + line.Text + "\n")
	}
	return builder.String()
}
