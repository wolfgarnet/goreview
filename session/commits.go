package session

import (
	"bytes"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Commit is one commit of the reviewed range.
type Commit struct {
	Hash    string
	Short   string
	Subject string
	// Body is the message after the subject, "" for none.
	Body string
	// Time is when the commit was written: its author date.
	Time time.Time
}

// Range is what the review's arguments cover, commit by commit: the commits
// oldest first, and whether the working tree's uncommitted changes come
// after them. A range of no commits gets no picker.
type Range struct {
	Commits     []Commit
	Uncommitted bool
	// Since, when set, is a commit the range was last reviewed at, offered
	// as "since last review". The caller sets it; Commits never does.
	Since string
}

// Choices is how many entries a picker over the range has besides "all":
// one per commit, one for the uncommitted changes, and one for since last
// review.
func (commitRange Range) Choices() int {
	count := len(commitRange.Commits)
	if commitRange.Uncommitted {
		count++
	}
	if commitRange.Since != "" {
		count++
	}
	return count
}

// Commits works out the commits the diff arguments cover. It understands
// the forms that name commits — "A" (A to the working tree), "A..B" and
// "A...B" (from their merge base) — and gives an empty range for anything
// else, including no arguments (only uncommitted changes), paths and flags.
func Commits(directory string, arguments []string) (Range, error) {
	if len(arguments) != 1 || strings.HasPrefix(arguments[0], "-") {
		return Range{}, nil
	}
	argument := arguments[0]
	var from, to string
	uncommitted := false
	switch {
	case strings.Contains(argument, "..."):
		first, second, _ := strings.Cut(argument, "...")
		first, second = orHead(first), orHead(second)
		base, ok := gitOutput(directory, "merge-base", first, second)
		if !ok {
			return Range{}, nil
		}
		from, to = base, second
	case strings.Contains(argument, ".."):
		first, second, _ := strings.Cut(argument, "..")
		from, to = orHead(first), orHead(second)
	default:
		from, to, uncommitted = argument, "HEAD", true
	}
	if !isCommit(directory, from) || !isCommit(directory, to) {
		return Range{}, nil // a path, or something git diff reads its own way
	}
	output, ok := gitOutput(directory, "log", "--reverse", "--format=%H%x1f%h%x1f%at%x1f%s%x1f%b%x1e", from+".."+to)
	if !ok {
		return Range{}, nil
	}
	var commitRange Range
	// A body has lines of its own: records end with RS, not a newline.
	for _, record := range strings.Split(output, "\x1e") {
		fields := strings.SplitN(strings.TrimLeft(record, "\n"), "\x1f", 5)
		if len(fields) != 5 {
			continue
		}
		commit := Commit{Hash: fields[0], Short: fields[1], Subject: fields[3], Body: strings.TrimSpace(fields[4])}
		if seconds, err := strconv.ParseInt(fields[2], 10, 64); err == nil {
			commit.Time = time.Unix(seconds, 0)
		}
		commitRange.Commits = append(commitRange.Commits, commit)
	}
	commitRange.Uncommitted = uncommitted && hasUncommitted(directory)
	return commitRange, nil
}

// CommitArguments are the git diff arguments showing one commit: against
// its first parent, or the empty tree for a root commit.
func CommitArguments(directory string, commit Commit) []string {
	if isCommit(directory, commit.Hash+"^") {
		return []string{commit.Hash + "^", commit.Hash}
	}
	empty, ok := gitOutput(directory, "hash-object", "-t", "tree", "--stdin")
	if !ok {
		return []string{commit.Hash}
	}
	return []string{empty, commit.Hash}
}

// UncommittedArguments show the working tree against HEAD, staged work
// included.
var UncommittedArguments = []string{"HEAD"}

func orHead(revision string) string {
	if revision == "" {
		return "HEAD"
	}
	return revision
}

func isCommit(directory string, revision string) bool {
	_, ok := gitOutput(directory, "rev-parse", "--verify", "--quiet", revision+"^{commit}")
	return ok
}

func hasUncommitted(directory string) bool {
	command := exec.Command("git", "diff", "--quiet", "HEAD")
	command.Dir = directory
	return command.Run() != nil
}

// gitOutput runs git and gives its output trimmed, ok false when it fails.
// Standard input is empty, which hash-object --stdin reads as no content.
func gitOutput(directory string, arguments ...string) (string, bool) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	command.Stdin = bytes.NewReader(nil)
	output, err := command.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(output)), true
}

// Messages are the range's commit messages, oldest first, for an AI: every
// subject whole, the bodies cut to share what is left of limit bytes.
func (commitRange Range) Messages(limit int) string {
	if len(commitRange.Commits) == 0 {
		return ""
	}
	subjects := 0
	for _, commit := range commitRange.Commits {
		subjects += len(commit.Subject) + 2
	}
	left := max(0, limit-subjects)
	var builder strings.Builder
	for index, commit := range commitRange.Commits {
		if index > 0 {
			builder.WriteString("\n")
		}
		builder.WriteString("- " + commit.Subject + "\n")
		if commit.Body == "" {
			continue
		}
		share := left / (len(commitRange.Commits) - index)
		body := commit.Body
		if len(body) > share {
			body = strings.ToValidUTF8(body[:max(0, share-len("…"))], "") + "…"
		}
		if share > 0 {
			builder.WriteString(indent(body) + "\n")
			left -= len(body)
		}
	}
	return builder.String()
}

// indent puts two spaces before every line of text.
func indent(text string) string {
	return "  " + strings.ReplaceAll(text, "\n", "\n  ")
}
