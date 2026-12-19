package browse

import (
	"fmt"
	"strings"
	"time"
)

// Commit is a commit of the history.
type Commit struct {
	Hash    string
	Short   string
	Author  string
	When    time.Time
	Subject string
	// Body is the message after the subject, "" for none.
	Body string
	// Root says the commit has no parent: its change is all it holds.
	Root bool
}

// Log is the history at revision ("" for HEAD), newest first: of path
// alone when it is set, following a file's renames; skip commits on, at
// most count of them.
func Log(top string, revision string, path string, file bool, skip int, count int) ([]Commit, error) {
	if revision == "" {
		revision = "HEAD"
	}
	arguments := []string{"log", "-z", "--format=%H%x1f%h%x1f%aN%x1f%aI%x1f%P%x1f%s%x1f%b",
		fmt.Sprintf("--skip=%d", skip), fmt.Sprintf("--max-count=%d", count)}
	if path != "" && file {
		arguments = append(arguments, "--follow")
	}
	arguments = append(arguments, revision, "--")
	if path != "" {
		arguments = append(arguments, path)
	}
	output, err := git(top, arguments...)
	if err != nil {
		return nil, err
	}
	return parseLog(string(output)), nil
}

// parseLog reads log's records: NUL ends each, US splits its fields. With
// --follow a record can carry the renames' diffstat after it; only the
// fields are read.
func parseLog(output string) []Commit {
	var commits []Commit
	for _, record := range strings.Split(output, "\x00") {
		record = strings.TrimLeft(record, "\n")
		fields := strings.Split(record, "\x1f")
		if len(fields) < 7 || len(fields[0]) < 40 {
			continue
		}
		when, _ := time.Parse(time.RFC3339, fields[3])
		commits = append(commits, Commit{
			Hash:    fields[0],
			Short:   fields[1],
			Author:  fields[2],
			When:    when,
			Root:    strings.TrimSpace(fields[4]) == "",
			Subject: fields[5],
			Body:    strings.TrimSpace(fields[6]),
		})
	}
	return commits
}

// Message is a commit's message after its subject, "" for none.
func Message(top string, hash string) (string, error) {
	output, err := git(top, "show", "-s", "--format=%b", hash)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}
