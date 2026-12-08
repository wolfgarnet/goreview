package github

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Comment is one comment of a review thread, or of the conversation.
type Comment struct {
	Author string
	// Bot says the author is a bot or app.
	Bot  bool
	Body string
	At   time.Time
	URL  string
}

// PostedReview is a review given on the pull request: its state (APPROVED,
// CHANGES_REQUESTED, COMMENTED or DISMISSED) and message. Its comments on
// lines are in Threads.
type PostedReview struct {
	Author string
	Bot    bool
	State  string
	Body   string
	At     time.Time
	URL    string
}

// Totals are how many of each there are on GitHub; more than were read
// when over 100.
type Totals struct {
	Threads  int
	Comments int
	Reviews  int
}

// Thread is a review thread on a line of a pull request.
type Thread struct {
	// ID is the thread's GraphQL node id, for replying and resolving.
	ID   string
	Path string
	// Line is on the head's file for Side RIGHT, the base's for LEFT; 0 when
	// the thread is outdated and its line gone.
	Line int
	// OriginalLine is the line the thread was written on, in the commit it
	// was written on; for an outdated thread, where it was.
	OriginalLine int
	Side         string
	// StartLine is the first line of a comment on several lines, on
	// StartSide; 0 for one line. OriginalStartLine is where it was.
	StartLine         int
	OriginalStartLine int
	StartSide         string
	// StartText is the start line as it read then, from the hunk; "" when
	// unknown.
	StartText string
	Resolved  bool
	Outdated  bool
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
	// App is the app that ran it, Workflow its workflow when it is one.
	App      string
	Workflow string
	// Title, Summary and Text are its output, as Markdown; a status has a
	// Summary only, its description.
	Title   string
	Summary string
	Text    string
	// Started and Completed are zero when unknown or not yet.
	Started   time.Time
	Completed time.Time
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
	// Comments are the conversation's, not on any line.
	Comments []Comment
	// Reviews are the reviews given, with a message or a verdict: a review
	// that only commented on lines is left out, its comments being in
	// Threads.
	Reviews []PostedReview
	Totals  Totals
}

// discussionQuery reads threads, and the head's checks with their
// annotations, in one call. It reads the first 100 threads, 50 comments a
// thread, the latest 100 comments and reviews, 100 checks and 50
// annotations a check. Threads sit on the code, where an old one matters as
// much as a new one; the conversation is read from its end, where it is.
const discussionQuery = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      reviewThreads(first: 100) {
        totalCount
        nodes {
          id path line originalLine diffSide startLine originalStartLine startDiffSide isResolved isOutdated
          comments(first: 50) { nodes { author { login __typename } body createdAt diffHunk url } }
        }
      }
      comments(last: 100) {
        totalCount
        nodes { author { login __typename } body createdAt url }
      }
      reviews(last: 100) {
        totalCount
        nodes { author { login __typename } state body submittedAt url }
      }
      commits(last: 1) {
        nodes { commit { statusCheckRollup { contexts(first: 100) { nodes {
          __typename
          ... on CheckRun {
            name status conclusion detailsUrl title summary text startedAt completedAt
            checkSuite { app { name } workflowRun { workflow { name } } }
            annotations(first: 50) { nodes {
              path annotationLevel title message location { start { line } }
            } }
          }
          ... on StatusContext { context state targetUrl description createdAt }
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
					TotalCount int `json:"totalCount"`
					Nodes      []struct {
						ID                string `json:"id"`
						Path              string `json:"path"`
						Line              int    `json:"line"`
						OriginalLine      int    `json:"originalLine"`
						DiffSide          string `json:"diffSide"`
						StartLine         int    `json:"startLine"`
						OriginalStartLine int    `json:"originalStartLine"`
						StartDiffSide     string `json:"startDiffSide"`
						IsResolved        bool   `json:"isResolved"`
						IsOutdated        bool   `json:"isOutdated"`
						Comments          struct {
							Nodes []struct {
								Author    *actor    `json:"author"`
								Body      string    `json:"body"`
								CreatedAt time.Time `json:"createdAt"`
								DiffHunk  string    `json:"diffHunk"`
								URL       string    `json:"url"`
							} `json:"nodes"`
						} `json:"comments"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
				Comments struct {
					TotalCount int `json:"totalCount"`
					Nodes      []struct {
						Author    *actor    `json:"author"`
						Body      string    `json:"body"`
						CreatedAt time.Time `json:"createdAt"`
						URL       string    `json:"url"`
					} `json:"nodes"`
				} `json:"comments"`
				Reviews struct {
					TotalCount int `json:"totalCount"`
					Nodes      []struct {
						Author      *actor     `json:"author"`
						State       string     `json:"state"`
						Body        string     `json:"body"`
						SubmittedAt *time.Time `json:"submittedAt"`
						URL         string     `json:"url"`
					} `json:"nodes"`
				} `json:"reviews"`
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
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	Text        string     `json:"text"`
	StartedAt   *time.Time `json:"startedAt"`
	CompletedAt *time.Time `json:"completedAt"`
	CheckSuite  *struct {
		App *struct {
			Name string `json:"name"`
		} `json:"app"`
		WorkflowRun *struct {
			Workflow struct {
				Name string `json:"name"`
			} `json:"workflow"`
		} `json:"workflowRun"`
	} `json:"checkSuite"`
	Context     string     `json:"context"`
	State       string     `json:"state"`
	TargetURL   string     `json:"targetUrl"`
	Description string     `json:"description"`
	CreatedAt   *time.Time `json:"createdAt"`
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
		thread := Thread{
			ID: node.ID, Path: node.Path, Line: node.Line, OriginalLine: node.OriginalLine, Side: node.DiffSide,
			StartLine: node.StartLine, OriginalStartLine: node.OriginalStartLine, StartSide: node.StartDiffSide,
			Resolved: node.IsResolved, Outdated: node.IsOutdated,
		}
		for index, comment := range node.Comments.Nodes {
			if index == 0 {
				thread.Text = hunkLine(comment.DiffHunk)
				if node.StartLine > 0 && node.StartDiffSide == node.DiffSide && node.Line > node.StartLine {
					thread.StartText = hunkLineBack(comment.DiffHunk, node.DiffSide, node.Line-node.StartLine)
				}
			}
			author, bot := comment.Author.name()
			thread.Comments = append(thread.Comments, Comment{Author: author, Bot: bot, Body: comment.Body, At: comment.CreatedAt, URL: comment.URL})
		}
		discussion.Threads = append(discussion.Threads, thread)
	}
	for _, comment := range pullRequest.Comments.Nodes {
		author, bot := comment.Author.name()
		discussion.Comments = append(discussion.Comments, Comment{Author: author, Bot: bot, Body: comment.Body, At: comment.CreatedAt, URL: comment.URL})
	}
	for _, review := range pullRequest.Reviews.Nodes {
		// A pending review is the reader's own, not given yet; one that
		// only commented on lines is in its threads.
		if review.SubmittedAt == nil || review.State == "PENDING" ||
			review.State == "COMMENTED" && strings.TrimSpace(review.Body) == "" {
			continue
		}
		author, bot := review.Author.name()
		discussion.Reviews = append(discussion.Reviews, PostedReview{Author: author, Bot: bot, State: review.State, Body: review.Body, At: *review.SubmittedAt, URL: review.URL})
	}
	discussion.Totals = Totals{
		Threads:  pullRequest.ReviewThreads.TotalCount,
		Comments: pullRequest.Comments.TotalCount,
		Reviews:  pullRequest.Reviews.TotalCount,
	}
	for _, commit := range pullRequest.Commits.Nodes {
		rollup := commit.Commit.StatusCheckRollup
		if rollup == nil {
			continue
		}
		for _, context := range rollup.Contexts.Nodes {
			if context.Typename == "StatusContext" {
				check := Check{Name: context.Context, State: statusState(context.State), Link: context.TargetURL, Summary: context.Description}
				if context.CreatedAt != nil {
					check.Started = *context.CreatedAt
				}
				discussion.Checks = append(discussion.Checks, check)
				continue
			}
			check := Check{
				Name: context.Name, State: runState(context.Status, context.Conclusion), Link: context.DetailsURL,
				Title: context.Title, Summary: context.Summary, Text: context.Text,
			}
			if context.StartedAt != nil {
				check.Started = *context.StartedAt
			}
			if context.CompletedAt != nil {
				check.Completed = *context.CompletedAt
			}
			if suite := context.CheckSuite; suite != nil {
				if suite.App != nil {
					check.App = suite.App.Name
				}
				if suite.WorkflowRun != nil {
					check.Workflow = suite.WorkflowRun.Workflow.Name
				}
			}
			discussion.Checks = append(discussion.Checks, check)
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

// actor is an author as GraphQL gives it: nil for a deleted account.
type actor struct {
	Login    string `json:"login"`
	Typename string `json:"__typename"`
}

// name is the author's login, "ghost" for a deleted account as GitHub
// calls it, and whether it is a bot.
func (author *actor) name() (string, bool) {
	if author == nil {
		return "ghost", false
	}
	return author.Login, author.Typename == "Bot"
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

// hunkLineBack is the line back lines before a hunk's last on one side
// (LEFT skips added lines, RIGHT removed ones), without its prefix; "" when
// the hunk is too short.
func hunkLineBack(hunk string, side string, back int) string {
	lines := strings.Split(strings.TrimRight(hunk, "\n"), "\n")
	skip := byte('-')
	if side == "LEFT" {
		skip = '+'
	}
	for index := len(lines) - 1; index >= 0; index-- {
		line := lines[index]
		if line == "" || strings.HasPrefix(line, "@@") {
			return ""
		}
		if line[0] == skip {
			continue
		}
		if back == 0 {
			return line[1:]
		}
		back--
	}
	return ""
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
