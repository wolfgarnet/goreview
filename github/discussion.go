package github

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Comment is one comment of a review thread.
type Comment struct {
	Author string
	Body   string
	At     time.Time
}

// Thread is a review thread on a line of a pull request.
type Thread struct {
	// ID is the thread's GraphQL node id, for replying and resolving.
	ID   string
	Path string
	// Line is on the head's file for Side RIGHT, the base's for LEFT; 0 when
	// the thread is outdated and its line gone.
	Line     int
	Side     string
	Resolved bool
	Outdated bool
	// Text is the line the thread was written on, as it read then, from the
	// first comment's diff hunk; "" when unknown. It places a thread on a
	// line that has moved.
	Text     string
	Comments []Comment
}

// CheckState is how a check ended, or that it has not.
type CheckState int

const (
	CheckPassed CheckState = iota
	CheckFailed
	CheckPending
	// CheckSkipped is skipped, cancelled or neutral: neither good nor bad.
	CheckSkipped
)

// Check is one CI check or commit status of the head.
type Check struct {
	Name  string
	State CheckState
	Link  string
}

// Annotation is a check's message on a line of the head.
type Annotation struct {
	Check string
	Path  string
	Line  int
	// Level is notice, warning or failure.
	Level   string
	Title   string
	Message string
}

// Discussion is what is on GitHub around a pull request's code.
type Discussion struct {
	Threads     []Thread
	Checks      []Check
	Annotations []Annotation
}

// discussionQuery reads threads, and the head's checks with their
// annotations, in one call. It reads the first 100 threads, 50 comments a
// thread, 100 checks and 50 annotations a check; a pull request with more
// shows the first of them.
const discussionQuery = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      reviewThreads(first: 100) {
        nodes {
          id path line diffSide isResolved isOutdated
          comments(first: 50) { nodes { author { login } body createdAt diffHunk } }
        }
      }
      commits(last: 1) {
        nodes { commit { statusCheckRollup { contexts(first: 100) { nodes {
          __typename
          ... on CheckRun {
            name status conclusion detailsUrl
            annotations(first: 50) { nodes {
              path annotationLevel title message location { start { line } }
            } }
          }
          ... on StatusContext { context state targetUrl }
        } } } } }
      }
    }
  }
}`

type discussionResponse struct {
	Data struct {
		Repository struct {
			PullRequest struct {
				ReviewThreads struct {
					Nodes []struct {
						ID         string `json:"id"`
						Path       string `json:"path"`
						Line       int    `json:"line"`
						DiffSide   string `json:"diffSide"`
						IsResolved bool   `json:"isResolved"`
						IsOutdated bool   `json:"isOutdated"`
						Comments   struct {
							Nodes []struct {
								Author *struct {
									Login string `json:"login"`
								} `json:"author"`
								Body      string    `json:"body"`
								CreatedAt time.Time `json:"createdAt"`
								DiffHunk  string    `json:"diffHunk"`
							} `json:"nodes"`
						} `json:"comments"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
				Commits struct {
					Nodes []struct {
						Commit struct {
							StatusCheckRollup *struct {
								Contexts struct {
									Nodes []checkContext `json:"nodes"`
								} `json:"contexts"`
							} `json:"statusCheckRollup"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"commits"`
			} `json:"pullRequest"`
		} `json:"repository"`
	} `json:"data"`
}

// checkContext is a check run or a commit status: GraphQL gives either.
type checkContext struct {
	Typename    string `json:"__typename"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Conclusion  string `json:"conclusion"`
	DetailsURL  string `json:"detailsUrl"`
	Annotations struct {
		Nodes []struct {
			Path            string `json:"path"`
			AnnotationLevel string `json:"annotationLevel"`
			Title           string `json:"title"`
			Message         string `json:"message"`
			Location        struct {
				Start struct {
					Line int `json:"line"`
				} `json:"start"`
			} `json:"location"`
		} `json:"nodes"`
	} `json:"annotations"`
	Context   string `json:"context"`
	State     string `json:"state"`
	TargetURL string `json:"targetUrl"`
}

// Discussion reads a pull request's review threads, and its head's checks
// and their annotations.
func (client Client) Discussion(pull Pull) (Discussion, error) {
	repository, err := pull.Repository()
	if err != nil {
		return Discussion{}, err
	}
	output, err := client.run("api", "graphql",
		"-f", "query="+discussionQuery,
		"-f", "owner="+repository.Owner,
		"-f", "name="+repository.Name,
		"-F", fmt.Sprintf("number=%d", pull.Number))
	if err != nil {
		return Discussion{}, err
	}
	return parseDiscussion(output)
}

func parseDiscussion(output []byte) (Discussion, error) {
	var response discussionResponse
	if err := json.Unmarshal(output, &response); err != nil {
		return Discussion{}, fmt.Errorf("reading review threads: %w", err)
	}
	pullRequest := response.Data.Repository.PullRequest
	var discussion Discussion
	for _, node := range pullRequest.ReviewThreads.Nodes {
		thread := Thread{ID: node.ID, Path: node.Path, Line: node.Line, Side: node.DiffSide, Resolved: node.IsResolved, Outdated: node.IsOutdated}
		for index, comment := range node.Comments.Nodes {
			author := "ghost" // GitHub's name for a deleted account
			if comment.Author != nil {
				author = comment.Author.Login
			}
			if index == 0 {
				thread.Text = hunkLine(comment.DiffHunk)
			}
			thread.Comments = append(thread.Comments, Comment{Author: author, Body: comment.Body, At: comment.CreatedAt})
		}
		discussion.Threads = append(discussion.Threads, thread)
	}
	for _, commit := range pullRequest.Commits.Nodes {
		rollup := commit.Commit.StatusCheckRollup
		if rollup == nil {
			continue
		}
		for _, context := range rollup.Contexts.Nodes {
			if context.Typename == "StatusContext" {
				discussion.Checks = append(discussion.Checks, Check{Name: context.Context, State: statusState(context.State), Link: context.TargetURL})
				continue
			}
			discussion.Checks = append(discussion.Checks, Check{Name: context.Name, State: runState(context.Status, context.Conclusion), Link: context.DetailsURL})
			for _, annotation := range context.Annotations.Nodes {
				discussion.Annotations = append(discussion.Annotations, Annotation{
					Check:   context.Name,
					Path:    annotation.Path,
					Line:    annotation.Location.Start.Line,
					Level:   strings.ToLower(annotation.AnnotationLevel),
					Title:   annotation.Title,
					Message: annotation.Message,
				})
			}
		}
	}
	return discussion, nil
}

// hunkLine is the last line of a diff hunk, without its +, - or space: the
// line a comment is on.
func hunkLine(hunk string) string {
	lines := strings.Split(strings.TrimRight(hunk, "\n"), "\n")
	last := lines[len(lines)-1]
	if last == "" || strings.HasPrefix(last, "@@") {
		return ""
	}
	return last[1:]
}

func runState(status string, conclusion string) CheckState {
	if status != "COMPLETED" {
		return CheckPending
	}
	switch conclusion {
	case "SUCCESS":
		return CheckPassed
	case "FAILURE", "TIMED_OUT", "STARTUP_FAILURE", "ACTION_REQUIRED":
		return CheckFailed
	}
	return CheckSkipped
}

func statusState(state string) CheckState {
	switch state {
	case "SUCCESS":
		return CheckPassed
	case "FAILURE", "ERROR":
		return CheckFailed
	case "PENDING", "EXPECTED":
		return CheckPending
	}
	return CheckSkipped
}

// Summary counts checks for the header: "checks: 12 passed, 1 failed, 2
// running", "" with no checks.
func (discussion Discussion) Summary() string {
	counts := map[CheckState]int{}
	for _, check := range discussion.Checks {
		counts[check.State]++
	}
	var parts []string
	for _, state := range []struct {
		state CheckState
		label string
	}{{CheckFailed, "failed"}, {CheckPending, "running"}, {CheckPassed, "passed"}, {CheckSkipped, "skipped"}} {
		if counts[state.state] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[state.state], state.label))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "checks: " + strings.Join(parts, ", ")
}
