package github

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const activityAnswer = `[
 {"number": 12, "title": "Add search", "url": "https://github.com/o/r/pull/12", "state": "MERGED",
  "author": {"login": "ada", "name": "Ada", "is_bot": false},
  "createdAt": "2026-12-01T09:00:00Z", "mergedAt": "2026-12-03T15:00:00Z",
  "reviews": [{"author": {"login": "bob"}, "state": "APPROVED", "submittedAt": "2026-12-02T10:00:00Z"}],
  "commits": [
   {"authors": [{"login": "ada", "name": "Ada", "email": "ada@example.com"}]},
   {"authors": [{"login": "ada", "name": "Ada", "email": "ada@example.com"}, {"login": "", "name": "Ada L", "email": "ada@work.example.com"}]}
  ]},
 {"number": 13, "title": "Bump", "url": "https://github.com/o/r/pull/13", "state": "OPEN",
  "author": {"login": "app/dependabot", "is_bot": true},
  "createdAt": "2026-12-04T09:00:00Z", "mergedAt": null, "reviews": [], "commits": []},
 {"number": 14, "title": "Closed", "url": "https://github.com/o/r/pull/14", "state": "CLOSED",
  "author": {"login": "bob"}, "createdAt": "2026-12-05T09:00:00Z", "mergedAt": "0001-01-01T00:00:00Z"}
]`

func TestActivity(t *testing.T) {
	client, log := fakeGH(t, t.TempDir(), activityAnswer)
	pulls, err := Activity(client, time.Date(2026, 11, 30, 23, 0, 0, 0, time.FixedZone("west", -3*3600)))
	require.NoError(t, err)

	logged, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, "pr list --state all --limit 1000 --search updated:>=2026-12-01 --json "+activityFields, strings.TrimSpace(string(logged)), "since, as a UTC date")

	require.Len(t, pulls, 3)
	merged := pulls[0]
	assert.Equal(t, 12, merged.Number)
	assert.Equal(t, "ada", merged.Author.Login)
	assert.Equal(t, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), merged.CreatedAt)
	assert.Equal(t, time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC), merged.MergedAt)
	assert.Equal(t, []ReviewGiven{{Author: Login{Login: "bob"}, State: "APPROVED", SubmittedAt: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}}, merged.Reviews)
	assert.Equal(t, []CommitAuthor{{Login: "ada", Name: "Ada", Email: "ada@example.com"}, {Name: "Ada L", Email: "ada@work.example.com"}}, merged.Authors, "each author once")

	assert.True(t, pulls[1].Author.IsBot)
	assert.True(t, pulls[1].MergedAt.IsZero(), "null: not merged")
	assert.True(t, pulls[2].MergedAt.IsZero(), "the zero time: not merged")
}

func TestActivityFails(t *testing.T) {
	client, _ := fakeGH(t, t.TempDir(), "not json")
	_, err := Activity(client, time.Now())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading gh pr list")

	_, err = Activity(Client{Program: "/no/such/gh"}, time.Now())
	assert.ErrorIs(t, err, ErrNoGH)
}
