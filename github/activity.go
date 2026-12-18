package github

import (
	"encoding/json"
	"fmt"
	"time"
)

// activityFields are what gh pr list is asked for to count a team's pull
// requests and reviews: commits give their authors' names and addresses,
// which join a login to the people of the history.
const activityFields = "number,title,url,state,author,createdAt,mergedAt,reviews,commits"

// ActivityLimit is the most pull requests read for the activity.
const ActivityLimit = 1000

// Login is a GitHub account as gh reports it.
type Login struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	IsBot bool   `json:"is_bot"`
}

// ReviewGiven is a review submitted on a pull request.
type ReviewGiven struct {
	Author      Login     `json:"author"`
	State       string    `json:"state"`
	SubmittedAt time.Time `json:"submittedAt"`
}

// CommitAuthor is an author of a pull request's commit: the login, when
// GitHub knows it, with the name and address the commit carries.
type CommitAuthor struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// PullActivity is a pull request as the activity counts it.
type PullActivity struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	State     string `json:"state"`
	Author    Login  `json:"author"`
	CreatedAt time.Time
	// MergedAt is zero for a pull request not merged.
	MergedAt time.Time
	Reviews  []ReviewGiven
	// Authors are those of its commits, each once.
	Authors []CommitAuthor
}

// pullActivityJSON is gh's answer for one pull request, as read.
type pullActivityJSON struct {
	PullActivity
	CreatedAt time.Time     `json:"createdAt"`
	MergedAt  *time.Time    `json:"mergedAt"`
	Reviews   []ReviewGiven `json:"reviews"`
	Commits   []struct {
		Authors []CommitAuthor `json:"authors"`
	} `json:"commits"`
}

// Activity reads the pull requests updated since a moment, newest first:
// opened, merged, closed or reviewed since. At most ActivityLimit.
func Activity(client Client, since time.Time) ([]PullActivity, error) {
	output, err := client.run("pr", "list", "--state", "all", "--limit", fmt.Sprint(ActivityLimit),
		"--search", "updated:>="+since.UTC().Format(time.DateOnly), "--json", activityFields)
	if err != nil {
		return nil, err
	}
	return parseActivity(output)
}

// parseActivity reads gh pr list's answer for Activity.
func parseActivity(output []byte) ([]PullActivity, error) {
	var read []pullActivityJSON
	if err := json.Unmarshal(output, &read); err != nil {
		return nil, fmt.Errorf("reading gh pr list: %w", err)
	}
	pulls := make([]PullActivity, 0, len(read))
	for _, one := range read {
		pull := one.PullActivity
		pull.CreatedAt = one.CreatedAt
		// gh gives null, or the zero time, for a pull request not merged.
		if one.MergedAt != nil && one.MergedAt.Year() > 1 {
			pull.MergedAt = *one.MergedAt
		}
		pull.Reviews = one.Reviews
		seen := map[CommitAuthor]bool{}
		for _, commit := range one.Commits {
			for _, author := range commit.Authors {
				if !seen[author] {
					seen[author] = true
					pull.Authors = append(pull.Authors, author)
				}
			}
		}
		pulls = append(pulls, pull)
	}
	return pulls, nil
}
