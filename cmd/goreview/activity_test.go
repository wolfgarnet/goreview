package main

import (
	"errors"
	"github.com/hajimehoshi/ebiten/v2"
	stdimage "image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/detail"

	"github.com/wolfgarnet/goreview/activity"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/session"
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
		{value: "52", want: time.Date(2025, 12, 29, 0, 0, 0, 0, time.UTC)},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			assert.Equal(t, test.want, pickedRange(test.value).since(now), "by week, the current week counted in")
		})
	}
	assert.Equal(t, time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC), pickedRange("4").by(chart.Day).since(now), "by day: the first week's Monday")
	assert.Equal(t, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), pickedRange("4").by(chart.Month).since(now), "by month: the first month whole")
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), pickedRange("52").by(chart.Month).since(now))
	assert.Equal(t, chart.Month, pickedPeriod("month"))
	assert.Equal(t, chart.Week, pickedPeriod("nonsense"), "the default for an unknown value")
	assert.NotEqual(t, pickedRange("4").key(), pickedRange("4").by(chart.Month).key(), "a range is read again by another period")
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

	byMonth := activityChart(teamSummary(), pickedMeasure("commits"), pickedRange("52").by(chart.Month), now)
	assert.Equal(t, chart.Month, byMonth.Period)
	assert.Equal(t, "Commits per month", byMonth.Title)

	assert.Empty(t, activityChart(activity.Summary{}, pickedMeasure("commits"), pickedRange("12"), now).Series, "no one, no series")
}

func TestPeriodStarts(t *testing.T) {
	day := func(month time.Month, number int) time.Time {
		return time.Date(2026, month, number, 0, 0, 0, 0, time.UTC)
	}
	tests := []struct {
		name   string
		period chart.Period
		from   time.Time
		to     time.Time
		want   []time.Time
	}{
		{name: "days", period: chart.Day, from: day(12, 30), to: time.Date(2027, 1, 1, 15, 0, 0, 0, time.UTC),
			want: []time.Time{day(12, 30), day(12, 31), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}},
		{name: "weeks from Monday", period: chart.Week, from: day(11, 18), to: day(12, 9),
			want: []time.Time{day(11, 16), day(11, 23), day(11, 30), day(12, 7)}},
		{name: "months", period: chart.Month, from: day(10, 20), to: day(12, 9), want: []time.Time{day(10, 1), day(11, 1), day(12, 1)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, periodStarts(test.period, test.from, test.to))
		})
	}
}

func TestActivityAddedUp(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	summary := teamSummary()
	first, second := summary.Periods[0], summary.Periods[1]
	ada, bob := summary.People[0], summary.People[1]
	summary.SoFar = map[activity.Person]map[time.Time]activity.Totals{
		ada: {first: {Lines: 13}, second: {Lines: 15}},
		bob: {first: {}, second: {Lines: 4}},
	}
	made := activityAddedUp(summary, pickedMeasure("lines"), pickedRange("4"), now)
	assert.Equal(t, "Lines changed (added + removed, generated files left out) per week, added up", made.Title)
	require.Len(t, made.Series, 2)
	values := func(series chart.Series) []float64 {
		var all []float64
		for _, point := range series.Points {
			all = append(all, point.Y)
		}
		return all
	}
	assert.Equal(t, []float64{0, 0, 13, 15}, values(made.Series[0]), "every week of the range, nothing before the first")
	assert.Equal(t, []float64{0, 0, 0, 4}, values(made.Series[1]))
	assert.Nil(t, made.Series[1].Points[2].Link, "a week Bob did nothing in links nowhere")
	assert.NotNil(t, made.Series[0].Points[2].Link, "one Ada worked in says what she did")
}

// rowLabelsOf are the labels of the people's lines.
func rowLabelsOf(rows []any) []string {
	var labels []string
	for _, entry := range rows {
		labels = append(labels, entry.(*activityRow).label)
	}
	return labels
}

func TestActivityRows(t *testing.T) {
	rows, nameWidth := activityRows(teamSummary(), activityDefaultSort, plain)
	for index, entry := range rows {
		assert.Equal(t, index-1, entry.(*activityRow).person, "each line knows its person; the heading none")
	}
	assert.Equal(t, 20, nameWidth, "the widest name, escaped")
	assert.Equal(t, []string{
		"Person                     Commits         Lines         Files Active days ↓        Opened        Merged       Reviews",
		"Ada                              3            15             3             3             0             0             0",
		"Bob [\u00a0color=#ff0000]             2             4             3             2             0             0             0",
	}, rowLabelsOf(rows), "a name is text, never a colour tag, and its columns line up")
}

func TestActivityRowsSorted(t *testing.T) {
	summary := teamSummary()
	cy := activity.Person{Name: "cy", Email: "cy@example.com"}
	summary.People = append(summary.People, cy)
	summary.Overall[cy] = activity.Totals{Commits: 2, Lines: 40, Files: 1, ActiveDays: 1, Reviews: 5}
	people := func(sorted activitySort) []int {
		rows, _ := activityRows(summary, sorted, plain)
		var order []int
		for _, entry := range rows[1:] {
			order = append(order, entry.(*activityRow).person)
		}
		return order
	}
	tests := []struct {
		name   string
		sorted activitySort
		want   []int
	}{
		{name: "the summary's order", sorted: activityDefaultSort, want: []int{0, 1, 2}},
		{name: "lines, the most first", sorted: activitySort{column: 2}, want: []int{2, 0, 1}},
		{name: "commits, ties in the summary's order", sorted: activitySort{column: 1}, want: []int{0, 1, 2}},
		{name: "commits, the fewest first", sorted: activitySort{column: 1, ascending: true}, want: []int{1, 2, 0}},
		{name: "names, A first, any case", sorted: activitySort{column: 0, ascending: true}, want: []int{0, 1, 2}},
		{name: "names, Z first", sorted: activitySort{column: 0}, want: []int{2, 1, 0}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, people(test.sorted))
		})
	}
	rows, _ := activityRows(summary, activitySort{column: 0, ascending: true}, plain)
	assert.True(t, strings.HasPrefix(rows[0].(*activityRow).label, "Person ↑ "), "the column sorted by is marked")
}

func TestActivitySortNext(t *testing.T) {
	assert.Equal(t, activitySort{column: 2}, activityDefaultSort.next(2), "a number column: the most first")
	assert.Equal(t, activitySort{column: 2, ascending: true}, activitySort{column: 2}.next(2), "again: the other way")
	assert.Equal(t, activitySort{column: 0, ascending: true}, activityDefaultSort.next(0), "names: A first")
}

func TestActivityColumnAt(t *testing.T) {
	tests := []struct {
		character int
		want      int
	}{
		{character: 0, want: 0},
		{character: 24, want: 0},
		{character: 25, want: 1},
		{character: 25 + 14, want: 2},
		{character: 25 + 3*14 + 5, want: 4},
		{character: 500, want: len(activityMeasures)},
	}
	for _, test := range tests {
		assert.Equal(t, test.want, activityColumnAt(test.character, 25), "character %d", test.character)
	}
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
	identities := activity.NewIdentities([]activity.Commit{{Author: ada, Written: "ada@work.example.com"}}, activity.Aliases{})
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

	carol := activity.Person{Name: "Carol", Email: "carol@example.com"}
	dan := activity.Person{Name: "Dan", Email: "dan@example.com"}
	identities = activity.NewIdentities([]activity.Commit{
		{Author: carol, Named: "Carol Smith", Written: "carol@work.example.com"},
		{Author: dan, Named: "dan-the-man", Written: "dan@example.com"},
	}, activity.Aliases{})
	unlinked := func(name string, email string) github.CommitAuthor {
		return github.CommitAuthor{Name: name, Email: email}
	}
	pulls = activityPulls([]github.PullActivity{
		// Commits GitHub links to no login: taken as the author's, the
		// most written first.
		{Number: 4, Author: github.Login{Login: "cs"}, Authors: []github.CommitAuthor{unlinked("Dan", "dan@example.com")}},
		{Number: 5, Author: github.Login{Login: "cs"}, Authors: []github.CommitAuthor{unlinked("Carol Smith", "carol@work.example.com")}},
		{Number: 6, Author: github.Login{Login: "cs"}, Authors: []github.CommitAuthor{unlinked("Carol Smith", "carol@work.example.com")}},
		// A reviewer only, whose login is a name their commits carry.
		{Number: 7, Author: github.Login{Login: "cs"}, Reviews: []github.ReviewGiven{{Author: github.Login{Login: "dan-the-man"}, State: "APPROVED", SubmittedAt: opened}}},
	}, identities)
	assert.Equal(t, carol, pulls[0].Author, "the author's own address outvotes another's commit in their pull request")
	assert.Equal(t, dan, pulls[3].Reviews[0].Reviewer, "a login that is a name as written")

	summary, _ := activitySummary(&activityRead{}, &pullsRead{pulls: []github.PullActivity{
		{Number: 3, Author: github.Login{Login: "app/dependabot", IsBot: true}, CreatedAt: time.Now()},
	}}, pickedRange("4"), time.Now(), activity.Aliases{})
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
	require.NoError(t, os.WriteFile(fakeGH, []byte("#!/bin/sh\nnow=$(date -u +%Y-%m-%dT%H:%M:%SZ)\necho '{\"data\": {\"repository\": {\"pullRequests\": {\"pageInfo\": {\"hasNextPage\": false}, \"nodes\": [{\"number\": 7, \"title\": \"Add a\", \"state\": \"OPEN\", \"author\": {\"login\": \"ada\"}, \"updatedAt\": \"'$now'\", \"createdAt\": \"'$now'\", \"reviews\": {\"nodes\": []}, \"commits\": {\"nodes\": [{\"commit\": {\"authors\": {\"nodes\": [{\"name\": \"Ada\", \"email\": \"ada@example.com\", \"user\": {\"login\": \"ada\"}}]}}}]}}]}}}}'\n"), 0o755))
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

	points := application.activity.chart.Chart().Series[0].Points
	require.NotEmpty(t, points)
	require.NotNil(t, points[0].Link, "a bar links to what was done")
	application.openActivityLink(*points[0].Link)
	require.True(t, application.details.IsOpen(), "a click on a bar opens its detail")
	application.details.CloseAll()

	application.openActivityPull(7)
	require.True(t, application.details.IsOpen(), "outside goreview pr, a detail says how")
	application.details.CloseAll()
	assert.Equal(t, "Commits per week", application.activity.chart.Chart().Title)

	assertBadgeOverLegend(t, application)

	application.activity.measure.Pick("opened")
	assert.Equal(t, "Pull requests opened per week", application.activity.chart.Chart().Title)
	assert.Contains(t, application.activity.people.Entries()[1].(*activityRow).label, "Ada", "the pull request's author is Ada of the history: one person")
	assert.Equal(t, "merged", nextMeasure("opened"))
	assert.Equal(t, "commits", nextMeasure("reviews"), "round to the first")

	application.activity.measure.Pick("days")
	assert.Equal(t, "Active days (days with a commit) per week", application.activity.chart.Chart().Title, "a measure picked shows at once")

	assert.Equal(t, chart.StackedBars, application.activity.chart.Chart().Kind, "stacked at first")
	application.activity.layout.Step(1)
	shown := application.activity.chart.Chart()
	assert.Equal(t, chart.Bars, shown.Kind, "side by side")
	assert.True(t, shown.BarNames, "each named under their bar")
	assert.Equal(t, "Active days (days with a commit) per week", shown.Title, "the same measure")
	application.activity.layout.Step(1)
	assert.Equal(t, chart.StackedBars, application.activity.chart.Chart().Kind, "stacked again")
	application.activity.count.Step(1)
	assert.Contains(t, application.activity.chart.Chart().Title, ", added up")
	application.activity.count.Step(1)
	assert.NotContains(t, application.activity.chart.Chart().Title, "added up", "per period again")

	application.activity.by.Pick("day")
	assert.Contains(t, application.activity.status.Label, "Reading the history", "another period is read again")
	for application.activity.read[application.activityRange().key()] == nil {
		require.True(t, time.Now().Before(deadline), "the history was not read")
		application.pollActivity()
		time.Sleep(5 * time.Millisecond)
	}
	assert.Equal(t, "Active days (days with a commit) per day", application.activity.chart.Chart().Title)
	application.activity.by.Pick("week")

	application.activity.span.Pick("4")
	assert.Contains(t, application.activity.status.Label, "Reading the history of the last 4 weeks", "another range is read")

	application.openActivity()
	assert.False(t, application.activityOpen(), "A again closes it")

	first := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	application.openActivityLink(detail.Link{Kind: linkActivityCommit, ID: first})
	require.True(t, application.details.IsOpen(), "nothing to compare the first commit with: a detail says so")
	application.details.CloseAll()

	require.NoError(t, os.WriteFile(filepath.Join(repository, "b.go"), []byte("package a\n"), 0o644))
	run("add", ".")
	run("commit", "-qm", "Second")
	application.newCommitPicker(application.face) // as the app makes it
	application.openActivity()
	hash := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD"))
	application.openActivityLink(detail.Link{Kind: linkActivityCommit, ID: hash})
	assert.False(t, application.activityOpen(), "opening a commit closes the activity")
	assert.Equal(t, []string{hash + "^!"}, application.loader.Arguments, "and reviews it")
	require.Len(t, application.view.Review().Files, 1)
	assert.Equal(t, "b.go", application.view.Review().Files[0].Diff.Path(), "the commit's own change")
}

// gitOutput runs git in a folder and gives what it printed.
func gitOutput(t *testing.T, folder string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = folder
	output, err := command.Output()
	require.NoError(t, err)
	return string(output)
}

func TestActivityDetail(t *testing.T) {
	summary := teamSummary()
	ada, bob := summary.People[0], summary.People[1]
	first := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	when := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	shown := activityShown{
		summary: summary,
		since:   time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		period:  chart.Week,
		commits: []activity.Commit{
			{Hash: "aaa", Author: ada, When: when, Subject: "Start", Files: []activity.FileChange{{Path: "a.go", Added: 3, Removed: 1}, {Path: "go.sum", Added: 40, Generated: true}}},
			{Hash: "bbb", Author: ada, When: when.AddDate(0, 0, 7), Subject: "Next week"},
			{Hash: "ccc", Author: bob, When: when, Subject: "Bob's"},
		},
		pulls: []activity.Pull{
			{Number: 1, Title: "Search", Author: ada, Opened: when, Merged: when.Add(time.Hour)},
			{Number: 2, Title: "Fix", Author: bob, Opened: when, Reviews: []activity.Review{{Reviewer: ada, When: when}, {Reviewer: ada, When: when.Add(time.Hour)}}},
			{Number: 3, Title: "Old", Author: ada, Opened: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Merged: when},
		},
	}
	made := activityDetail(shown, ada, first)
	assert.Equal(t, "Ada · 2026 W49", made.Title)
	require.Len(t, made.Sections, 4)
	assert.Equal(t, "In all", made.Sections[0].Name)
	assert.Equal(t, detail.Field{Label: "Address", Value: "ada@example.com"}, made.Sections[0].Fields[0])
	assert.Equal(t, []detail.Field{
		{Label: "Tue 1 Dec", Value: "Start · +3 -1 · 2 files", Link: &detail.Link{Kind: linkActivityCommit, ID: "aaa"}},
	}, made.Sections[1].Fields, "her commits that week, generated lines left out")
	assert.Equal(t, []detail.Field{
		{Label: "#1", Value: "Search · opened and merged", Link: &detail.Link{Kind: linkActivityPull, ID: "1"}},
		{Label: "#3", Value: "Old · merged", Link: &detail.Link{Kind: linkActivityPull, ID: "3"}},
	}, made.Sections[2].Fields, "opened before the range, merged in the week")
	assert.Equal(t, []detail.Field{
		{Label: "#2", Value: "Fix · by Bob [color=#ff0000] · 2 reviews", Link: &detail.Link{Kind: linkActivityPull, ID: "2"}},
	}, made.Sections[3].Fields)

	many := shown
	many.commits = nil
	for range activityDetailMost + 3 {
		many.commits = append(many.commits, activity.Commit{Author: ada, When: when})
	}
	fields := activityDetail(many, ada, first).Sections[1].Fields
	assert.Len(t, fields, activityDetailMost+1)
	assert.Equal(t, "and 3 more", fields[activityDetailMost].Value)
}

func TestFocusActivityPerson(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.activity = &activityView{chart: chart.New(application.kit)}
	summary := teamSummary()
	application.activity.shown = activityShown{summary: summary}
	application.activity.chart.SetChart(activityChart(summary, pickedMeasure("commits"), pickedRange("4"), time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)))
	view := application.activity.chart

	application.focusActivityPerson(1)
	assert.True(t, view.Hidden(0), "only Bob shown")
	assert.False(t, view.Hidden(1))
	application.focusActivityPerson(1)
	assert.False(t, view.Hidden(0), "again: everyone")
	application.focusActivityPerson(0)
	assert.True(t, view.Hidden(1))
	application.focusActivityPerson(-1)
	assert.False(t, view.Hidden(1), "the heading shows everyone")
}

func TestOpenActivityCommitInRange(t *testing.T) {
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
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		require.NoError(t, os.WriteFile(filepath.Join(repository, name), []byte("package a\n"), 0o644))
		run("add", ".")
		run("commit", "-qm", "Add "+name)
	}
	middle := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD~1"))
	application.loader.Directory = repository
	application.loader.Arguments = []string{"HEAD~2..HEAD"}
	application.newCommitPicker(application.face)
	application.reloadReview("")
	require.Len(t, application.view.Review().Files, 2, "the range: b.go and c.go")

	// In a pull request opened with goreview pr, a commit it holds is picked.
	application.pull = &pullRequest{}
	application.openActivityCommit(middle)
	assert.Equal(t, []string{"HEAD~2..HEAD"}, application.loader.Arguments, "the range stays")
	assert.Equal(t, middle, application.picker.entryHash(), "the commit picked, as < and > pick one")
	require.Len(t, application.view.Review().Files, 1)
	assert.Equal(t, "b.go", application.view.Review().Files[0].Diff.Path())

	first := strings.TrimSpace(gitOutput(t, repository, "rev-parse", "HEAD~2"))
	application.openActivityCommit(first)
	require.True(t, application.details.IsOpen(), "one outside it: a detail says how, where it is seen")
}

func TestOpenActivityCommitAlone(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	application.newCommitPicker(application.face)
	application.picker.commitRange = session.Range{Commits: []session.Commit{{Hash: "abc123"}}}
	application.pull = &pullRequest{}
	application.openActivityCommit("abc123")
	assert.False(t, application.details.IsOpen(), "a pull request of one commit: that commit is on show")
	assert.Contains(t, application.notices.Notice(), "the range is this commit")
}

// A click on a commit in a bar's detail goes to the commit, as Enter on
// it does: found by the hand cursor, pressed and released there.
func TestActivityDetailCommitClick(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	folder := t.TempDir()
	application := groupsApp(t, folder, echoAgent)
	repository := filepath.Join(folder, "repository")
	require.NoError(t, os.MkdirAll(repository, 0o755))
	for _, name := range []string{"a.go", "b.go"} {
		require.NoError(t, os.WriteFile(filepath.Join(repository, name), []byte("package a\n"), 0o644))
		for _, arguments := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "Add " + name}} {
			command := exec.Command("git", arguments...)
			command.Dir = repository
			command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com",
				"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=ada@example.com")
			output, err := command.CombinedOutput()
			require.NoError(t, err, string(output))
		}
	}
	application.loader.Directory = repository
	application.ghProgram = filepath.Join(folder, "no-gh")
	application.newCommitPicker(application.face)
	application.openActivity()
	deadline := time.Now().Add(10 * time.Second)
	for len(application.activity.read) == 0 {
		require.True(t, time.Now().Before(deadline), "the history was not read")
		application.pollActivity()
		time.Sleep(5 * time.Millisecond)
	}
	application.openActivityLink(*application.activity.chart.Chart().Series[0].Points[0].Link)
	require.True(t, application.details.IsOpen())

	application.details.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 1200, 800) }
	link := stdimage.Pt(-1, -1)
	for y := 0; y < 800 && link.X < 0; y += 2 {
		for x := 0; x < 1200; x += 10 {
			if application.details.CursorAt(stdimage.Pt(x, y)) == pixframe.CursorPointer {
				link = stdimage.Pt(x, y)
				break
			}
		}
	}
	require.GreaterOrEqual(t, link.X, 0, "a link in the detail")
	application.details.Pointer(link, true, false, pixframe.Modifiers{})
	application.details.Pointer(link, false, true, pixframe.Modifiers{})
	assert.False(t, application.activityOpen(), "the click went to the commit")
	require.Len(t, application.loader.Arguments, 1)
	assert.True(t, strings.HasSuffix(application.loader.Arguments[0], "^!"))
}

func TestPersonBadge(t *testing.T) {
	bob := activity.Person{Name: "Robert", Email: "bob@example.com"}
	summary := activity.Summary{People: []activity.Person{bob, {Name: "octocat"}}}
	commits := []activity.Commit{
		{Author: bob, Named: "Robert", Written: "bob@example.com"},
		{Author: bob, Named: "bob s", Written: "Bob@Home.example.com"},
		{Author: bob, Named: "Bob", Written: "bob@example.com"},
		{Author: activity.Person{Name: "Ada", Email: "ada@example.com"}, Named: "Ada L", Written: "ada@work.example.com"},
	}
	assert.Equal(t, "Robert\nbob@example.com\nAlso named: Bob, bob s\nAlso wrote as: bob@home.example.com",
		personBadgeText(summary, commits, 0), "who they are, and what else their commits say")
	assert.Equal(t, "octocat\nA GitHub account no commit's author matched:\nadd @octocat to a person in activity.people", personBadgeText(summary, commits, 1))
	assert.Empty(t, personBadgeText(summary, commits, -1), "the heading has none")
}

// assertBadgeOverLegend checks that a person's entry in the chart's
// legend is a person, and that their badge draws.
func assertBadgeOverLegend(t *testing.T, application *app) {
	t.Helper()
	view := application.activity
	area := stdimage.Rect(0, 0, 800, 400)
	view.chart.SetLocation(area)
	shown := view.chart.Chart()
	defer view.chart.SetChart(shown)
	// A legend shows for two people or more.
	view.chart.SetChart(chart.Chart{Kind: chart.StackedBars, Series: []chart.Series{
		{Name: "Ada", Points: []chart.Point{{Label: "a", Y: 1}}}, {Name: "Bob", Points: []chart.Point{{Label: "a", Y: 1}}},
	}})
	found := stdimage.Point{X: -1}
	for y := 0; y < 120 && found.X < 0; y += 2 {
		for x := 0; x < 800; x += 4 {
			view.chart.Pointer(stdimage.Pt(x, y), false)
			if view.chart.LegendHovered() >= 0 {
				found = stdimage.Pt(x, y)
				break
			}
		}
	}
	require.GreaterOrEqual(t, found.X, 0, "the legend names Ada")
	assert.Equal(t, 0, application.personAt(found), "the legend's entry is Ada")
	view.chart.Pointer(stdimage.Pt(400, 399), false)
	assert.Equal(t, -1, application.personAt(stdimage.Pt(400, 399)), "the plot is no one")

	view.badge = badge{person: 0, since: time.Now().Add(-time.Second)}
	application.drawBadge(ebiten.NewImage(800, 600))
}
