package browse

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// NotCommitted is the commit blame gives lines not committed yet.
const NotCommitted = "0000000000000000000000000000000000000000"

// Blame says which commit last changed each line of a file.
type Blame struct {
	// Lines are by line number from 1.
	Lines map[int]BlameLine
	// Commits are the commits named, by hash.
	Commits map[string]Commit
}

// BlameLine is a line's last change: the commit, the line's number in
// that commit's file, and the file's path there (it may have been
// renamed since).
type BlameLine struct {
	Hash string
	Line int
	Path string
}

// ReadBlame blames a file at revision, or with revision "" as on disk.
func ReadBlame(top string, revision string, path string) (Blame, error) {
	arguments := []string{"blame", "--porcelain"}
	if revision != "" {
		arguments = append(arguments, revision)
	}
	output, err := git(top, append(arguments, "--", path)...)
	if err != nil {
		return Blame{}, err
	}
	return parseBlame(string(output))
}

// parseBlame reads porcelain blame: each line of the file comes after a
// header "<commit> <line there> <line here> [<count>]"; a commit's first
// header is followed by what is known of it.
func parseBlame(output string) (Blame, error) {
	blame := Blame{Lines: map[int]BlameLine{}, Commits: map[string]Commit{}}
	current := ""
	paths := map[string]string{}
	var pending BlameLine
	pendingNumber := 0
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "\t") {
			pending.Path = paths[current]
			blame.Lines[pendingNumber] = pending
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 3 && len(fields[0]) == 40 && strings.Trim(fields[0], "0123456789abcdef") == "" {
			there, errThere := strconv.Atoi(fields[1])
			here, errHere := strconv.Atoi(fields[2])
			if errThere != nil || errHere != nil {
				return Blame{}, fmt.Errorf("blame header %q: not line numbers", line)
			}
			current = fields[0]
			pending, pendingNumber = BlameLine{Hash: current, Line: there}, here
			if _, ok := blame.Commits[current]; !ok {
				blame.Commits[current] = Commit{Hash: current, Short: current[:7]}
			}
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		commit := blame.Commits[current]
		switch key {
		case "author":
			commit.Author = value
		case "author-time":
			if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
				commit.When = time.Unix(seconds, 0)
			}
		case "summary":
			commit.Subject = value
		case "boundary":
			commit.Root = true // blame went no further: no parent to compare with
		case "filename":
			paths[current] = value
		default:
			continue
		}
		blame.Commits[current] = commit
	}
	return blame, nil
}

// LineCounts are the lines each commit of a file's history added and
// removed in it, by hash, following its renames.
func LineCounts(top string, revision string, path string) (map[string][2]int, error) {
	if revision == "" {
		revision = "HEAD"
	}
	output, err := git(top, "log", "--format=%x1e%H", "--numstat", "--follow", revision, "--", path)
	if err != nil {
		return nil, err
	}
	counts := map[string][2]int{}
	for _, record := range strings.Split(string(output), "\x1e") {
		lines := strings.Split(strings.TrimSpace(record), "\n")
		if len(lines[0]) != 40 {
			continue
		}
		var total [2]int
		for _, stat := range lines[1:] {
			fields := strings.SplitN(stat, "\t", 3)
			if len(fields) < 3 {
				continue
			}
			// A binary file counts "-": no lines.
			added, _ := strconv.Atoi(fields[0])
			removed, _ := strconv.Atoi(fields[1])
			total[0] += added
			total[1] += removed
		}
		counts[lines[0]] = total
	}
	return counts, nil
}
