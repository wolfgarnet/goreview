package github

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// activityPages are two pages of the answer: the second reaches back
// before the moment asked for, so a third is never read.
var activityPages = []string{`{"data": {"repository": {"pullRequests": {
 "pageInfo": {"hasNextPage": true, "endCursor": "page2"},
 "nodes": [
  {"number": 12, "title": "Add search", "url": "https://github.com/o/r/pull/12", "state": "MERGED",
   "updatedAt": "2026-12-04T09:00:00Z", "createdAt": "2026-12-01T09:00:00Z", "mergedAt": "2026-12-03T15:00:00Z",
   "author": {"login": "ada", "__typename": "User"},
   "reviews": {"nodes": [{"author": {"login": "bob", "__typename": "User"}, "state": "APPROVED", "submittedAt": "2026-12-02T10:00:00Z"}]},
   "commits": {"nodes": [
    {"commit": {"authors": {"nodes": [{"name": "Ada", "email": "ada@example.com", "user": {"login": "ada"}}]}}},
    {"commit": {"authors": {"nodes": [{"name": "Ada", "email": "ada@example.com", "user": {"login": "ada"}}, {"name": "Ada L", "email": "ada@work.example.com", "user": null}]}}}
   ]}},
  {"number": 13, "title": "Bump", "url": "https://github.com/o/r/pull/13", "state": "OPEN",
   "updatedAt": "2026-12-04T08:00:00Z", "createdAt": "2026-12-04T08:00:00Z", "mergedAt": null,
   "author": {"login": "dependabot", "__typename": "Bot"}, "reviews": {"nodes": []}, "commits": {"nodes": []}}
 ]}}}}`, `{"data": {"repository": {"pullRequests": {
 "pageInfo": {"hasNextPage": true, "endCursor": "page3"},
 "nodes": [
  {"number": 14, "title": "Closed", "url": "https://github.com/o/r/pull/14", "state": "CLOSED",
   "updatedAt": "2026-12-03T09:00:00Z", "createdAt": "2026-12-01T09:00:00Z", "mergedAt": null,
   "author": null, "reviews": {"nodes": [{"author": {"login": "bob"}, "state": "PENDING", "submittedAt": null}]}, "commits": {"nodes": []}},
  {"number": 9, "title": "Old", "url": "https://github.com/o/r/pull/9", "state": "MERGED",
   "updatedAt": "2026-11-20T09:00:00Z", "createdAt": "2026-11-01T09:00:00Z", "mergedAt": "2026-11-02T09:00:00Z",
   "author": {"login": "ada"}, "reviews": {"nodes": []}, "commits": {"nodes": []}}
 ]}}}}`}

func TestActivity(t *testing.T) {
	client, log := fakeGH(t, t.TempDir(), activityPages...)
	pulls, err := Activity(client, time.Date(2026, 11, 30, 23, 0, 0, 0, time.FixedZone("west", -3*3600)))
	require.NoError(t, err)

	logged, err := os.ReadFile(log)
	require.NoError(t, err)
	calls := strings.Split(strings.TrimSpace(string(logged)), "\n")
	require.Len(t, calls, 2, "a page reaching back before the moment is the last")
	assert.True(t, strings.HasPrefix(calls[0], "api graphql -F owner={owner} -F name={repo} -f query="), calls[0])
	assert.NotContains(t, calls[0], "after=")
	assert.True(t, strings.HasSuffix(calls[1], "-f after=page2"), "the next page from where the last ended")

	require.Len(t, pulls, 3, "the one updated before the moment left out")
	merged := pulls[0]
	assert.Equal(t, 12, merged.Number)
	assert.Equal(t, Login{Login: "ada"}, merged.Author)
	assert.Equal(t, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), merged.CreatedAt)
	assert.Equal(t, time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC), merged.MergedAt)
	assert.Equal(t, []ReviewGiven{{Author: Login{Login: "bob"}, State: "APPROVED", SubmittedAt: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}}, merged.Reviews)
	assert.Equal(t, []CommitAuthor{{Login: "ada", Name: "Ada", Email: "ada@example.com"}, {Name: "Ada L", Email: "ada@work.example.com"}}, merged.Authors, "each author once; the login GitHub links, if any")

	assert.True(t, pulls[1].Author.IsBot)
	assert.True(t, pulls[1].MergedAt.IsZero(), "null: not merged")
	assert.Equal(t, "ghost", pulls[2].Author.Login, "a deleted account")
	assert.True(t, pulls[2].Reviews[0].SubmittedAt.IsZero(), "pending: not submitted")
}

func TestActivityFails(t *testing.T) {
	client, _ := fakeGH(t, t.TempDir(), "not json")
	_, err := Activity(client, time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading the pull requests")

	_, err = Activity(Client{Program: "/no/such/gh"}, time.Now())
	assert.ErrorIs(t, err, ErrNoGH)
}
