package github

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// activityQuery asks for a page of pull requests, most recently updated
// first, with their reviews and their commits' authors. gh pr list asks
// for so many commits and authors per pull request that GitHub refuses
// more than about 40 at a time; this asks for fewer, a page at a time,
// and gets the login GitHub links each commit's address to.
const activityQuery = `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(first: 50, after: $after, orderBy: {field: UPDATED_AT, direction: DESC}) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number title url state updatedAt createdAt mergedAt
        author { login __typename }
        reviews(first: 50) { nodes { author { login __typename } state submittedAt } }
        commits(first: 50) { nodes { commit { authors(first: 5) { nodes { name email user { login } } } } } }
      }
    }
  }
}`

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
	Author      Login
	State       string
	SubmittedAt time.Time
}

// CommitAuthor is an author of a pull request's commit: the login, when
// GitHub links the commit's address to an account, with the name and
// address the commit carries.
type CommitAuthor struct {
	Login string
	Name  string
	Email string
}

// PullActivity is a pull request as the activity counts it.
type PullActivity struct {
	Number    int
	Title     string
	URL       string
	State     string
	Author    Login
	CreatedAt time.Time
	// MergedAt is zero for a pull request not merged.
	MergedAt time.Time
	Reviews  []ReviewGiven
	// Authors are those of its commits, each once.
	Authors []CommitAuthor
}

// pullActor is an account as GraphQL gives it; a deleted one is null.
type pullActor struct {
	Login    string `json:"login"`
	Typename string `json:"__typename"`
}

func (account *pullActor) login() Login {
	if account == nil {
		return Login{Login: "ghost"} // as GitHub shows a deleted account
	}
	return Login{Login: account.Login, IsBot: account.Typename == "Bot"}
}

// activityPage is one page of the answer.
type activityPage struct {
	Data struct {
		Repository struct {
			PullRequests struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []struct {
					Number    int        `json:"number"`
					Title     string     `json:"title"`
					URL       string     `json:"url"`
					State     string     `json:"state"`
					UpdatedAt time.Time  `json:"updatedAt"`
					CreatedAt time.Time  `json:"createdAt"`
					MergedAt  *time.Time `json:"mergedAt"`
					Author    *pullActor `json:"author"`
					Reviews   struct {
						Nodes []struct {
							Author      *pullActor `json:"author"`
							State       string     `json:"state"`
							SubmittedAt *time.Time `json:"submittedAt"`
						} `json:"nodes"`
					} `json:"reviews"`
					Commits struct {
						Nodes []struct {
							Commit struct {
								Authors struct {
									Nodes []struct {
										Name  string `json:"name"`
										Email string `json:"email"`
										User  *struct {
											Login string `json:"login"`
										} `json:"user"`
									} `json:"nodes"`
								} `json:"authors"`
							} `json:"commit"`
						} `json:"nodes"`
					} `json:"commits"`
				} `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	} `json:"data"`
}

// Activity reads the pull requests updated since a moment, newest first:
// opened, merged, closed or reviewed since. At most ActivityLimit.
func Activity(client Client, since time.Time) ([]PullActivity, error) {
	var pulls []PullActivity
	after := ""
	for len(pulls) < ActivityLimit {
		arguments := []string{"api", "graphql", "-F", "owner={owner}", "-F", "name={repo}", "-f", "query=" + strings.Join(strings.Fields(activityQuery), " ")}
		if after != "" {
			arguments = append(arguments, "-f", "after="+after)
		}
		output, err := client.run(arguments...)
		if err != nil {
			return nil, err
		}
		page, more, cursor, err := parseActivity(output, since)
		if err != nil {
			return nil, err
		}
		pulls = append(pulls, page...)
		if !more || cursor == "" {
			break
		}
		after = cursor
	}
	if len(pulls) > ActivityLimit {
		pulls = pulls[:ActivityLimit]
	}
	return pulls, nil
}

// parseActivity reads a page: the pull requests updated since a moment,
// and whether to read on, from where. Pages come most recently updated
// first, so one reaching back before the moment is the last.
func parseActivity(output []byte, since time.Time) ([]PullActivity, bool, string, error) {
	var page activityPage
	if err := json.Unmarshal(output, &page); err != nil {
		return nil, false, "", fmt.Errorf("reading the pull requests: %w", err)
	}
	read := page.Data.Repository.PullRequests
	more := read.PageInfo.HasNextPage
	pulls := make([]PullActivity, 0, len(read.Nodes))
	for _, node := range read.Nodes {
		if node.UpdatedAt.Before(since) {
			more = false
			break
		}
		pull := PullActivity{Number: node.Number, Title: node.Title, URL: node.URL, State: node.State,
			Author: node.Author.login(), CreatedAt: node.CreatedAt}
		if node.MergedAt != nil {
			pull.MergedAt = *node.MergedAt
		}
		for _, review := range node.Reviews.Nodes {
			given := ReviewGiven{Author: review.Author.login(), State: review.State}
			if review.SubmittedAt != nil {
				given.SubmittedAt = *review.SubmittedAt
			}
			pull.Reviews = append(pull.Reviews, given)
		}
		seen := map[CommitAuthor]bool{}
		for _, commit := range node.Commits.Nodes {
			for _, author := range commit.Commit.Authors.Nodes {
				found := CommitAuthor{Name: author.Name, Email: author.Email}
				if author.User != nil {
					found.Login = author.User.Login
				}
				if !seen[found] {
					seen[found] = true
					pull.Authors = append(pull.Authors, found)
				}
			}
		}
		pulls = append(pulls, pull)
	}
	return pulls, more, read.PageInfo.EndCursor, nil
}
