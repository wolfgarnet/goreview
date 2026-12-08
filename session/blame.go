package session

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// NotCommitted is the commit blame gives lines not yet committed.
const NotCommitted = "0000000000000000000000000000000000000000"

// Blame says which commit each line of a file came from, by line number
// from 1: the file at revision, or in the working tree when revision is "".
func Blame(directory string, revision string, path string) (map[int]string, error) {
	arguments := []string{"blame", "--porcelain"}
	if revision != "" {
		arguments = append(arguments, revision)
	}
	command := exec.Command("git", append(arguments, "--", path)...)
	command.Dir = directory
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("git blame %s: %w", path, err)
	}
	return parseBlame(string(output)), nil
}

// parseBlame reads porcelain blame: each line of the file follows a header
// "<commit> <old line> <new line> [<count>]".
func parseBlame(output string) map[int]string {
	commits := map[int]string{}
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "\t") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 || len(fields[0]) != 40 || strings.Trim(fields[0], "0123456789abcdef") != "" {
			continue
		}
		if number, err := strconv.Atoi(fields[2]); err == nil {
			commits[number] = fields[0]
		}
	}
	return commits
}
