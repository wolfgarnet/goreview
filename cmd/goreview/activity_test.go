package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wolfgarnet/pixframe/chart"

	"github.com/wolfgarnet/goreview/activity"
	"github.com/wolfgarnet/goreview/github"
)

func TestActivityRangeSince(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC) // a Thursday
	tests := []struct {
		value string
		want  time.Time
	}{
		{value: "4", want: time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)},
		{value: "12", want: time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)},
		{value: "26", want: time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC)},
		{value: "52", want: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			assert.Equal(t, test.want, pickedRange(test.value).since(now), "the current period counted in")
		})
	}
	assert.Equal(t, "12", pickedRange("nonsense").value, "the default for an unknown value")
	assert.Equal(t, "commits", pickedMeasure("nonsense").value)
}

// teamSummary is two people's work over two weeks.
func teamSummary() activity.Summary {
	ada := activity.Person{Name: "Ada", Email: "ada@example.com"}
	bob := activity.Person{Name: "Bob [color=#ff0000]", Email: "bob@example.com"}
	first := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	second := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	return activity.Summary{
		People:  []activity.Person{ada, bob},
		Periods: []time.Time{first, second},
		ByPeriod: map[activity.Person]map[time.Time]activity.Totals{
			ada: {first: {Commits: 2, Lines: 13, Files: 2, ActiveDays: 2}, second: {Commits: 1, Lines: 2, Files: 1, ActiveDays: 1}},
			bob: {second: {Commits: 2, Lines: 4, Files: 3, ActiveDays: 2}},
		},
		Overall: map[activity.Person]activity.Totals{
			ada: {Commits: 3, Lines: 15, Files: 3, ActiveDays: 3},
			bob: {Commits: 2, Lines: 4, Files: 3, ActiveDays: 2},
		},
	}
}

func TestActivityChart(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	made := activityChart(teamSummary(), pickedMeasure("lines"), pickedRange("4"), now)
	assert.Equal(t, chart.StackedBars, made.Kind)
	assert.Equal(t, chart.Times, made.X)
	assert.Equal(t, chart.Week, made.Period)
	assert.Equal(t, "Lines changed (added + removed, generated files left out) per week", made.Title)
	require.Len(t, made.Series, 2)
	assert.Equal(t, "Ada", made.Series[0].Name)

	sums := map[string]float64{}
	var earliest, latest time.Time
	for _, series := range made.Series {
		for _, point := range series.Points {
			sums[series.Name] += point.Y
			if earliest.IsZero() || point.Time.Before(earliest) {
				earliest = point.Time
			}
			if point.Time.After(latest) {
				latest = point.Time
			}
		}
	}
	assert.Equal(t, map[string]float64{"Ada": 15, "Bob [color=#ff0000]": 4}, sums, "lines per person")
	assert.Equal(t, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), earliest, "the range starts four weeks back, current one in")
	assert.Equal(t, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), latest, "and ends with the current week")
	assert.Equal(t, "1234", made.Format(1234.4))

	byMonth := activityChart(teamSummary(), pickedMeasure("commits"), pickedRange("52"), now)
	assert.Equal(t, chart.Month, byMonth.Period)
	assert.Equal(t, "Commits per month", byMonth.Title)

	assert.Empty(t, activityChart(activity.Summary{}, pickedMeasure("commits"), pickedRange("12"), now).Series, "no one, no series")
}

func TestActivityRows(t *testing.T) {
	rows := activityRows(teamSummary(), plain)
	assert.Equal(t, []any{
		"Person                   Commits       Lines       Files Active days      Opened      Merged     Reviews",
		"Ada                            3          15           3           3           0           0           0",
		"Bob [\u00a0color=#ff0000]           2           4           3           2           0           0           0",
	}, rows, "a name is text, never a colour tag, and its columns line up")
}

func TestActivityStatus(t *testing.T) {
	shown := pickedRange("12")
	commits := &activityRead{commits: make([]activity.Commit, 5)}
	tests := []struct {
		name  string
		read  *activityRead
		pulls *pullsRead
		want  string
	}{
		{name: "pull requests still reading", read: commits, want: "5 commits in the last 12 weeks · reading the pull requests…"},
		{name: "both read", read: commits, pulls: &pullsRead{pulls: make([]github.PullActivity, 3)},
			want: "5 commits in the last 12 weeks · 3 pull requests · by 2 people, merges and bots left out"},
		{name: "at the limit", read: commits, pulls: &pullsRead{pulls: make([]github.PullActivity, github.ActivityLimit)},
			want: "5 commits in the last 12 weeks · 1000 pull requests (the latest 1000) · by 2 people, merges and bots left out"},
		{name: "no gh", read: commits, pulls: &pullsRead{err: github.ErrNoGH}, want: "5 commits in the last 12 weeks · no pull requests: gh is not installed"},
		{name: "gh fails", read: commits, pulls: &pullsRead{err: errors.New("not a GitHub repository")}, want: "5 commits in the last 12 weeks · no pull requests: not a GitHub repository"},
		{name: "no commits", read: &activityRead{}, pulls: &pullsRead{}, want: "No commits in the last 12 weeks · 0 pull requests · by 2 people, merges and bots left out"},
		{name: "history unread", read: &activityRead{err: errors.New("broken")}, want: "Can't read the history: broken"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, activityStatus(test.read, test.pulls, teamSummary(), shown))
		})
	}
	assert.Equal(t, "No commits in the last year · reading the pull requests…", activityStatus(&activityRead{}, nil, activity.Summary{}, pickedRange("52")))
}

func TestActivityPulls(t *testing.T) {
	ada := activity.Person{Name: "Ada", Email: "ada@example.com"}
	identities := activity.NewIdentities([]activity.Commit{{Author: ada, Written: "ada@work.example.com"}})
	opened := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	pulls := activityPulls([]github.PullActivity{
		{Number: 1, Author: github.Login{Login: "ada-l"}, CreatedAt: opened, Authors: []github.CommitAuthor{{Login: "ada-l", Name: "Ada L", Email: "ada@work.example.com"}}},
		{Number: 2, Author: github.Login{Login: "bob"}, CreatedAt: opened, Reviews: []github.ReviewGiven{
			{Author: github.Login{Login: "ada-l"}, State: "APPROVED", SubmittedAt: opened},
			{Author: github.Login{Login: "ada-l"}, State: "PENDING"},
		}},
		{Number: 3, Author: github.Login{Login: "app/dependabot", IsBot: true}, CreatedAt: opened},
	}, identities)
	require.Len(t, pulls, 3)
	assert.Equal(t, ada, pulls[0].Author, "a login joined to the history by its commits' address")
	assert.Equal(t, activity.Person{Name: "bob"}, pulls[1].Author, "one the history doesn't know is named by login")
	assert.Equal(t, []activity.Review{{Reviewer: ada, When: opened}}, pulls[1].Reviews, "a reviewer joined by what their own pull requests say; a pending review left out")
	assert.True(t, pulls[2].Author.Bot())

	summary := activitySummary(&activityRead{}, &pullsRead{pulls: []github.PullActivity{
		{Number: 3, Author: github.Login{Login: "app/dependabot", IsBot: true}, CreatedAt: time.Now()},
	}}, pickedRange("4"), time.Now())
	assert.Empty(t, summary.People, "bots left out")
}

func TestActivityView(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	folder := t.TempDir()
	application := groupsApp(t, folder, echoAgent)
	repository := filepath.Join(folder, "repository")
	require.NoError(t, os.MkdirAll(repository, 0o755))
	run := func(arguments ...string) {
		command := exec.Command("git", arguments...)
		command.Dir = repository
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}
	run("init", "-q")
	require.NoError(t, os.WriteFile(filepath.Join(repository, "a.go"), []byte("package a\n"), 0o644))
	run("add", ".")
	run("commit", "-qm", "First")
	application.loader.Directory = repository
	fakeGH := filepath.Join(folder, "gh")
	require.NoError(t, os.WriteFile(fakeGH, []byte("#!/bin/sh\necho '[{\"number\": 7, \"title\": \"Add a\", \"state\": \"OPEN\", \"author\": {\"login\": \"ada\"}, \"createdAt\": \"'$(date -u +%Y-%m-%dT%H:%M:%SZ)'\", \"commits\": [{\"authors\": [{\"login\": \"ada\", \"name\": \"Ada\", \"email\": \"ada@example.com\"}]}]}]'\n"), 0o755))
	application.ghProgram = fakeGH

	application.openActivity()
	require.True(t, application.activityOpen())
	assert.Contains(t, application.activity.status.Label, "Reading the history of the last 12 weeks")

	deadline := time.Now().Add(10 * time.Second)
	for len(application.activity.read) == 0 || len(application.activity.pulls) == 0 {
		require.True(t, time.Now().Before(deadline), "the history was not read")
		application.pollActivity()
		time.Sleep(5 * time.Millisecond)
	}
	assert.Equal(t, "1 commit in the last 12 weeks · 1 pull request · by 1 person, merges and bots left out", application.activity.status.Label)
	assert.Len(t, application.activity.people.Entries(), 2, "a heading and Ada")
	assert.Equal(t, "Commits per week", application.activity.chart.Chart().Title)

	application.activity.measure.Pick("opened")
	assert.Equal(t, "Pull requests opened per week", application.activity.chart.Chart().Title)
	assert.Contains(t, application.activity.people.Entries()[1], "Ada", "the pull request's author is Ada of the history: one person")
	assert.Equal(t, "merged", nextMeasure("opened"))
	assert.Equal(t, "commits", nextMeasure("reviews"), "round to the first")

	application.activity.measure.Pick("days")
	assert.Equal(t, "Active days (days with a commit) per week", application.activity.chart.Chart().Title, "a measure picked shows at once")

	application.activity.span.Pick("4")
	assert.Contains(t, application.activity.status.Label, "Reading the history of the last 4 weeks", "another range is read")

	application.openActivity()
	assert.False(t, application.activityOpen(), "A again closes it")
}
