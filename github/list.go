package github

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// listFields are what gh pr list is asked for.
const listFields = "number,title,author,isDraft,headRefName,updatedAt"

// Listed is one open pull request in the list.
type Listed struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	IsDraft     bool      `json:"isDraft"`
	HeadRefName string    `json:"headRefName"`
	UpdatedAt   time.Time `json:"updatedAt"`
	// Requested says the reviewer's review is asked for.
	Requested bool `json:"-"`
}

// Matches says whether the pull request matches a filter: every word of
// it, ignoring case, in the number, title, author or branch.
func (listed Listed) Matches(filter string) bool {
	haystack := strings.ToLower(fmt.Sprintf("#%d %s %s %s", listed.Number, listed.Title, listed.Author.Login, listed.HeadRefName))
	for _, word := range strings.Fields(strings.ToLower(filter)) {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

// List lists the open pull requests: those asking for the reviewer's
// review first, then the rest, each as gh orders them (newest first).
func List(client Client) ([]Listed, error) {
	requested, err := client.list("--search", "review-requested:@me")
	if err != nil {
		return nil, err
	}
	all, err := client.list()
	if err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	result := make([]Listed, 0, len(all)+len(requested))
	for _, listed := range requested {
		listed.Requested = true
		seen[listed.Number] = true
		result = append(result, listed)
	}
	for _, listed := range all {
		if !seen[listed.Number] {
			result = append(result, listed)
		}
	}
	return result, nil
}

func (client Client) list(arguments ...string) ([]Listed, error) {
	arguments = append([]string{"pr", "list", "--state", "open", "--limit", "200", "--json", listFields}, arguments...)
	output, err := client.run(arguments...)
	if err != nil {
		return nil, err
	}
	var listed []Listed
	if err := json.Unmarshal(output, &listed); err != nil {
		return nil, fmt.Errorf("reading gh pr list: %w", err)
	}
	return listed, nil
}

// SeenRef holds the head the reviewer last reviewed a pull request at. The
// ref is the whole record, and keeps the commit after a force-push.
func SeenRef(number int) string { return fmt.Sprintf("refs/goreview/pr/%d/seen", number) }

// Seen is the commit a pull request was last reviewed at, "" for none.
func Seen(directory string, number int) string {
	commit, err := git(directory, "rev-parse", "--verify", "--quiet", SeenRef(number)+"^{commit}")
	if err != nil {
		return ""
	}
	return commit
}

// MarkSeen records that a pull request was reviewed at a commit.
func MarkSeen(directory string, number int, commit string) error {
	if _, err := git(directory, "update-ref", SeenRef(number), commit); err != nil {
		return fmt.Errorf("remembering what was reviewed: %w", err)
	}
	return nil
}
