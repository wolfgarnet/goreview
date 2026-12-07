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
	output, ok := gitOutput(directory, "log", "--reverse", "--format=%H%x1f%h%x1f%at%x1f%s", from+".."+to)
	if !ok {
		return Range{}, nil
	}
	var commitRange Range
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(line, "\x1f", 4)
		if len(fields) != 4 {
			continue
		}
		commit := Commit{Hash: fields[0], Short: fields[1], Subject: fields[3]}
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
