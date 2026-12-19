// Package activity reads what a team has done in a repository: commits by
// person, the lines and files they touched, and when, counted per period
// for charts and tables.
package activity

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Person is an author as mailmap makes them: one person for each name and
// address .mailmap joins.
type Person struct {
	Name  string
	Email string
}

// Bot says whether the person is a bot account, as GitHub names them.
func (person Person) Bot() bool {
	return strings.Contains(person.Name, "[bot]") || strings.Contains(person.Email, "[bot]")
}

// FileChange is a file a commit touched, and how much.
type FileChange struct {
	Path    string
	Added   int
	Removed int
	// Binary files count no lines.
	Binary bool
	// Generated files, lock files and those .gitattributes or the
	// generated setting name, count no lines and no files.
	Generated bool
}

// Commit is a commit and what it touched.
type Commit struct {
	Hash   string
	Author Person
	// Written is the author's address as the commit has it, before
	// mailmap, as GitHub knows it.
	Written string
	// Named is the author's name after mailmap, before the aliases and
	// the merge by address made them one person.
	Named   string
	When    time.Time // the author's date, in the author's zone
	Subject string
	Files   []FileChange
}

// Lines are the lines the commit added and removed, generated files left
// out.
func (commit Commit) Lines() int {
	lines := 0
	for _, file := range commit.Files {
		if !file.Generated {
			lines += file.Added + file.Removed
		}
	}
	return lines
}

// Options say which commits to read.
type Options struct {
	// Since and Until bound the author dates; a zero time bounds nothing.
	Since time.Time
	Until time.Time
	// Revision is the history read, HEAD when empty.
	Revision string
	// Bots keeps commits by bot accounts, left out otherwise.
	Bots bool
	// Aliases make one person of several, after mailmap.
	Aliases Aliases
	// ByAddress makes one person of the names one address goes by, named
	// as in their newest commit, after mailmap and the aliases.
	ByAddress bool
	// Generated says which paths a tool made; nil takes none as made.
	Generated func(paths []string) map[string]bool
}

// Separators of git log's output: a record starts with recordStart, its
// header fields are split by fieldSeparator.
const (
	recordStart    = "\x1e"
	fieldSeparator = "\x1f"
)

// Read reads the commits of a repository's history, newest first, merges
// left out, renames followed so a moved file counts its edits only.
func Read(directory string, options Options) ([]Commit, error) {
	revision := options.Revision
	if revision == "" {
		revision = "HEAD"
	}
	arguments := []string{"-C", directory, "log", "--no-merges", "--use-mailmap", "--numstat", "-z", "-M",
		"--format=" + "%x1e%H%x1f%aN%x1f%aE%x1f%ae%x1f%aI%x1f%s"}
	if !options.Since.IsZero() {
		arguments = append(arguments, "--since="+options.Since.Format(time.RFC3339))
	}
	if !options.Until.IsZero() {
		arguments = append(arguments, "--until="+options.Until.Format(time.RFC3339))
	}
	arguments = append(arguments, revision, "--")
	output, err := exec.Command("git", arguments...).Output()
	if err != nil {
		return nil, fmt.Errorf("read the history: %w", gitError(err))
	}
	commits, err := parseLog(string(output))
	if err != nil {
		return nil, err
	}
	for index := range commits {
		commits[index].Named = commits[index].Author.Name
		commits[index].Author = options.Aliases.Person(commits[index].Author, commits[index].Written)
	}
	if options.ByAddress {
		mergeByAddress(commits)
	}
	if !options.Bots {
		kept := commits[:0]
		for _, commit := range commits {
			if !commit.Author.Bot() {
				kept = append(kept, commit)
			}
		}
		commits = kept
	}
	if options.Generated != nil {
		markGenerated(commits, options.Generated)
	}
	return commits, nil
}

// gitError adds git's own words to a failure, when it said any.
func gitError(err error) error {
	var exitError *exec.ExitError
	if errors.As(err, &exitError) && len(exitError.Stderr) > 0 {
		return fmt.Errorf("%s: %w", strings.TrimSpace(string(exitError.Stderr)), err)
	}
	return err
}

// parseLog reads git log's output as Read asks for it: each record a
// header ending in NUL, then a numstat line per file, each ending in NUL;
// a rename's line has an empty path followed by the old and new paths.
func parseLog(output string) ([]Commit, error) {
	var commits []Commit
	for _, record := range strings.Split(output, recordStart) {
		if record == "" {
			continue
		}
		tokens := strings.Split(record, "\x00")
		fields := strings.Split(tokens[0], fieldSeparator)
		if len(fields) != 6 {
			return nil, fmt.Errorf("read the history: a commit has %d fields, not 6", len(fields))
		}
		when, err := time.Parse(time.RFC3339, fields[4])
		if err != nil {
			return nil, fmt.Errorf("read the history: the date of %s: %w", fields[0], err)
		}
		commit := Commit{Hash: fields[0], Author: Person{Name: fields[1], Email: fields[2]}, Written: fields[3], When: when, Subject: fields[5]}
		for index := 1; index < len(tokens); index++ {
			line := strings.TrimLeft(tokens[index], "\n")
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "\t", 3)
			if len(parts) != 3 {
				return nil, fmt.Errorf("read the history: a file line of %s: %q", commit.Hash, line)
			}
			change := FileChange{Path: parts[2]}
			if change.Path == "" && index+2 < len(tokens) {
				change.Path = tokens[index+2] // a rename: old, then new
				index += 2
			}
			if parts[0] == "-" {
				change.Binary = true
			} else {
				change.Added, _ = strconv.Atoi(parts[0])
				change.Removed, _ = strconv.Atoi(parts[1])
			}
			commit.Files = append(commit.Files, change)
		}
		commits = append(commits, commit)
	}
	return commits, nil
}

// markGenerated asks once about every path the commits touched.
func markGenerated(commits []Commit, generated func(paths []string) map[string]bool) {
	seen := map[string]bool{}
	var paths []string
	for _, commit := range commits {
		for _, file := range commit.Files {
			if !seen[file.Path] {
				seen[file.Path] = true
				paths = append(paths, file.Path)
			}
		}
	}
	made := generated(paths)
	for _, commit := range commits {
		for index := range commit.Files {
			commit.Files[index].Generated = made[commit.Files[index].Path]
		}
	}
}

// mergeByAddress makes one person of each address, whatever names it
// went by: the name and address as in the newest commit. A name changed,
// or written differently on another machine, is still the same person.
func mergeByAddress(commits []Commit) {
	newest := map[string]Commit{}
	for _, commit := range commits {
		key := strings.ToLower(commit.Author.Email)
		if seen, ok := newest[key]; !ok || commit.When.After(seen.When) {
			newest[key] = commit
		}
	}
	for index := range commits {
		commits[index].Author = newest[strings.ToLower(commits[index].Author.Email)].Author
	}
}
