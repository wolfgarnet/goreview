package github

import (
	"encoding/json"
	"fmt"
)

// Kind is what a review says overall.
type Kind string

const (
	KindComment        Kind = "COMMENT"
	KindApprove        Kind = "APPROVE"
	KindRequestChanges Kind = "REQUEST_CHANGES"
)

// Label is the kind as the panel names it.
func (kind Kind) Label() string {
	switch kind {
	case KindApprove:
		return "approve"
	case KindRequestChanges:
		return "request changes"
	}
	return "comment"
}

// ReviewComment is a comment on lines of one side of a file: Line, or
// StartLine to Line when StartLine is set. Side is LEFT (the base) or RIGHT
// (the head).
type ReviewComment struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Side      string `json:"side"`
	StartLine int    `json:"start_line,omitempty"`
	StartSide string `json:"start_side,omitempty"`
	Body      string `json:"body"`
}

// Review is a review sent in one go.
type Review struct {
	// Commit is the head the comments' lines are on.
	Commit   string          `json:"commit_id"`
	Kind     Kind            `json:"event"`
	Body     string          `json:"body,omitempty"`
	Comments []ReviewComment `json:"comments"`
}

// SendReview posts a review and submits it at once, with its comments.
func (client Client) SendReview(pull Pull, review Review) error {
	repository, err := pull.Repository()
	if err != nil {
		return err
	}
	if review.Comments == nil {
		review.Comments = []ReviewComment{} // GitHub wants a list, not null
	}
	body, err := json.Marshal(review)
	if err != nil {
		return fmt.Errorf("writing the review: %w", err)
	}
	path := fmt.Sprintf("repos/%s/%s/pulls/%d/reviews", repository.Owner, repository.Name, pull.Number)
	_, err = client.runInput(body, "api", "--method", "POST", path, "--input", "-")
	return err
}

// Reply adds a comment to a review thread.
func (client Client) Reply(threadID string, body string) error {
	return client.mutate(`mutation($id: ID!, $body: String!) {
  addPullRequestReviewThreadReply(input: {pullRequestReviewThreadId: $id, body: $body}) { comment { id } }
}`, map[string]string{"id": threadID, "body": body})
}

// Resolve resolves a review thread, or unresolves it.
func (client Client) Resolve(threadID string, resolved bool) error {
	name := "resolveReviewThread"
	if !resolved {
		name = "unresolveReviewThread"
	}
	return client.mutate(fmt.Sprintf(`mutation($id: ID!) { %s(input: {threadId: $id}) { thread { id } } }`, name),
		map[string]string{"id": threadID})
}

// MarkViewed marks a file of a pull request viewed, or not, for the one
// signed in to gh. Only they see it.
func (client Client) MarkViewed(pullID string, path string, viewed bool) error {
	name := "markFileAsViewed"
	if !viewed {
		name = "unmarkFileAsViewed"
	}
	return client.mutate(fmt.Sprintf(`mutation($id: ID!, $path: String!) { %s(input: {pullRequestId: $id, path: $path}) { clientMutationId } }`, name),
		map[string]string{"id": pullID, "path": path})
}

// mutate runs a GraphQL mutation with string variables. Errors GraphQL
// reports in its answer make gh fail, so a nil error means it was done.
func (client Client) mutate(query string, variables map[string]string) error {
	arguments := []string{"api", "graphql", "-f", "query=" + query}
	for name, value := range variables {
		arguments = append(arguments, "-f", name+"="+value)
	}
	_, err := client.run(arguments...)
	return err
}
