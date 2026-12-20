package activity

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wolfgarnet/pixframe/chart"
)

// repository is a throwaway repository to commit into.
type repository struct {
	t      *testing.T
	folder string
}

func newRepository(t *testing.T) *repository {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	made := &repository{t: t, folder: t.TempDir()}
	made.git(nil, "init", "-q", "-b", "master")
	return made
}

// git runs git in the repository, with environment added.
func (made *repository) git(environment []string, arguments ...string) string {
	made.t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = made.folder
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_COMMITTER_NAME=Committer", "GIT_COMMITTER_EMAIL=committer@example.com")
	command.Env = append(command.Env, environment...)
	output, err := command.CombinedOutput()
	require.NoError(made.t, err, string(output))
	return string(output)
}

// write puts text in a file of the repository.
func (made *repository) write(name string, text string) {
	made.t.Helper()
	full := filepath.Join(made.folder, name)
	require.NoError(made.t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(made.t, os.WriteFile(full, []byte(text), 0o644))
}

// commit commits everything as author at when, a date git reads.
func (made *repository) commit(author string, when string, subject string) {
	made.t.Helper()
	name, email, _ := strings.Cut(author, " <")
	environment := []string{"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + strings.TrimSuffix(email, ">"), "GIT_AUTHOR_DATE=" + when, "GIT_COMMITTER_DATE=" + when}
	made.git(nil, "add", "-A")
	made.git(environment, "commit", "-q", "--allow-empty", "-m", subject)
}

// lines are count numbered lines, each ending in a newline.
func lines(count int) string {
	var text strings.Builder
	for number := range count {
		text.WriteString(strings.Repeat("x", number+1) + "\n")
	}
	return text.String()
}

const (
	ada   = "Ada <ada@example.com>"
	adaAt = "Ada L <ada@work.example.com>"
	bob   = "Bob <bob@example.com>"
	bot   = "dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>"
)

// team is a repository of a small team's work over two weeks, in two
// zones, with a rename, a binary file, a lock file, a bot and a merge.
func team(t *testing.T) *repository {
	made := newRepository(t)
	made.write(".mailmap", "Ada <ada@example.com> Ada L <ada@work.example.com>\n")
	made.write("main.go", lines(10))
	made.commit(ada, "2026-11-30T09:00:00+01:00", "Start") // Monday, week 1
	made.write("main.go", lines(12))
	made.write("go.sum", lines(50))
	made.commit(adaAt, "2026-12-01T22:30:00-08:00", "More, and a lock file") // Tuesday where Ada was
	require.NoError(t, os.MkdirAll(filepath.Join(made.folder, "cmd"), 0o755))
	made.git(nil, "mv", "main.go", "cmd/main.go")
	made.write("cmd/main.go", lines(13))
	made.write("logo.png", "\x00\x01\x02")
	made.commit(bob, "2026-12-02T10:00:00+00:00", "Move main, add a logo")
	made.write("deps.txt", "x\n")
	made.commit(bot, "2026-12-03T10:00:00+00:00", "Bump a dependency")
	made.git(nil, "checkout", "-q", "-b", "side")
	made.write("side.go", lines(3))
	made.commit(bob, "2026-12-08T10:00:00+00:00", "Side work") // Monday, week 2
	made.git(nil, "checkout", "-q", "master")
	made.write("other.go", lines(2))
	made.commit(ada, "2026-12-08T11:00:00+00:00", "Other work")
	made.git([]string{"GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=ada@example.com", "GIT_AUTHOR_DATE=2026-12-09T10:00:00+00:00", "GIT_COMMITTER_DATE=2026-12-09T10:00:00+00:00"},
		"merge", "-q", "--no-ff", "-m", "Merge side", "side")
	return made
}

// generatedLocks marks lock files as made by a tool, as session does.
func generatedLocks(paths []string) map[string]bool {
	made := map[string]bool{}
	for _, name := range paths {
		made[name] = filepath.Base(name) == "go.sum"
	}
	return made
}

func TestRead(t *testing.T) {
	made := team(t)
	commits, err := Read(made.folder, Options{Generated: generatedLocks})
	require.NoError(t, err)

	var subjects []string
	for _, commit := range commits {
		subjects = append(subjects, commit.Author.Name+": "+commit.Subject)
	}
	assert.Equal(t, []string{"Ada: Other work", "Bob: Side work", "Bob: Move main, add a logo", "Ada: More, and a lock file", "Ada: Start"}, subjects,
		"newest first; no merge, no bot; mailmap makes Ada L Ada")

	move := commits[2]
	assert.Equal(t, []FileChange{{Path: "cmd/main.go", Added: 1}, {Path: "logo.png", Binary: true}}, move.Files, "a rename counts its edits; a binary file no lines")
	assert.Equal(t, 1, move.Lines())

	lockCommit := commits[3]
	assert.Equal(t, 2, lockCommit.Lines(), "the lock file's lines left out")
	assert.Equal(t, "2026-12-01T22:30:00-08:00", lockCommit.When.Format(time.RFC3339), "the author's date in the author's zone")
	assert.Equal(t, Person{Name: "Ada", Email: "ada@example.com"}, lockCommit.Author)
	assert.Equal(t, "ada@work.example.com", lockCommit.Written, "the address as written, before mailmap")
}

func TestReadOptions(t *testing.T) {
	made := team(t)
	tests := []struct {
		name    string
		options Options
		want    int
	}{
		{name: "bots kept", options: Options{Bots: true}, want: 6},
		{name: "since, a moment in any zone", options: Options{Since: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}, want: 4},
		{name: "until", options: Options{Until: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}, want: 1},
		{name: "another history", options: Options{Revision: "side"}, want: 4},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commits, err := Read(made.folder, test.options)
			require.NoError(t, err)
			assert.Len(t, commits, test.want)
		})
	}
}

func TestReadFails(t *testing.T) {
	made := newRepository(t)
	_, err := Read(made.folder, Options{})
	require.Error(t, err, "no commits yet")
	assert.Contains(t, err.Error(), "read the history")
}

func TestSummarize(t *testing.T) {
	made := team(t)
	commits, err := Read(made.folder, Options{Generated: generatedLocks})
	require.NoError(t, err)
	summary := Summarize(commits, nil, time.Time{}, chart.Week.Start)

	ada := Person{Name: "Ada", Email: "ada@example.com"}
	bob := Person{Name: "Bob", Email: "bob@example.com"}
	firstWeek := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	secondWeek := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

	assert.Equal(t, []Person{ada, bob}, summary.People, "the most active days first")
	assert.Equal(t, []time.Time{firstWeek, secondWeek}, summary.Periods, "weeks by the calendar day they start on")
	assert.Equal(t, map[time.Time]Totals{
		firstWeek:  {Commits: 2, Lines: 1 + 10 + 2, Files: 2, ActiveDays: 2}, // .mailmap, main.go
		secondWeek: {Commits: 1, Lines: 2, Files: 1, ActiveDays: 1},
	}, summary.ByPeriod[ada], "the lock file counts no lines and no file; the late commit is Tuesday where Ada was")
	assert.Equal(t, Totals{Commits: 3, Lines: 15, Files: 3, ActiveDays: 3}, summary.Overall[ada])
	assert.Equal(t, Totals{Commits: 2, Lines: 1 + 3, Files: 3, ActiveDays: 2}, summary.Overall[bob], "the binary file is a file touched")
}

func TestSummarizeSoFar(t *testing.T) {
	ada := Person{Name: "Ada", Email: "ada@example.com"}
	bob := Person{Name: "Bob", Email: "bob@example.com"}
	commit := func(author Person, when string, paths ...string) Commit {
		moment, err := time.Parse(time.RFC3339, when)
		require.NoError(t, err)
		made := Commit{Author: author, When: moment}
		for _, path := range paths {
			made.Files = append(made.Files, FileChange{Path: path, Added: 1})
		}
		return made
	}
	commits := []Commit{
		commit(ada, "2026-11-30T09:00:00Z", "a.go", "b.go"),
		commit(ada, "2026-11-30T15:00:00Z", "a.go"),
		commit(bob, "2026-12-08T09:00:00Z", "c.go"),
		commit(ada, "2026-12-15T09:00:00Z", "a.go", "d.go"),
	}
	pulls := []Pull{{Author: ada, Opened: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)}}
	summary := Summarize(commits, pulls, time.Time{}, chart.Week.Start)
	first, second, third := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, map[time.Time]Totals{
		first:  {Commits: 2, Lines: 3, Files: 2, ActiveDays: 1},
		second: {Commits: 2, Lines: 3, Files: 2, ActiveDays: 1, Opened: 1},
		third:  {Commits: 3, Lines: 5, Files: 3, ActiveDays: 2, Opened: 1},
	}, summary.SoFar[ada], "added up, a period without hers carried on; a file and a day counted once")
	assert.Equal(t, Totals{}, summary.SoFar[bob][first], "nothing yet")
	assert.Equal(t, Totals{Commits: 1, Lines: 1, Files: 1, ActiveDays: 1}, summary.SoFar[bob][third])
	assert.Equal(t, summary.Overall[ada], summary.SoFar[ada][third], "the last is the whole")
}

func TestSummarizeNothing(t *testing.T) {
	summary := Summarize(nil, nil, time.Time{}, chart.Week.Start)
	assert.Empty(t, summary.People)
	assert.Empty(t, summary.Periods)
}

func TestSummarizePulls(t *testing.T) {
	ada := Person{Name: "Ada", Email: "ada@example.com"}
	bob := Person{Name: "Bob", Email: "bob@example.com"}
	day := func(month time.Month, number int) time.Time {
		return time.Date(2026, month, number, 12, 0, 0, 0, time.UTC)
	}
	since := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	pulls := []Pull{
		{Number: 1, Author: ada, Opened: day(12, 1), Merged: day(12, 9), Reviews: []Review{{Reviewer: bob, When: day(12, 2)}, {Reviewer: ada, When: day(12, 2)}}},
		{Number: 2, Author: bob, Opened: day(11, 20), Merged: day(12, 1), Reviews: []Review{{Reviewer: ada, When: day(11, 21)}, {Reviewer: ada, When: day(12, 1)}}},
		{Number: 3, Author: bob, Opened: day(12, 8)},
	}
	summary := Summarize(nil, pulls, since, chart.Week.Start)
	firstWeek := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	secondWeek := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

	assert.Equal(t, []time.Time{firstWeek, secondWeek}, summary.Periods, "nothing before since")
	assert.Equal(t, map[time.Time]Totals{
		firstWeek:  {Opened: 1, Reviews: 1},
		secondWeek: {Merged: 1},
	}, summary.ByPeriod[ada], "a review of her own pull request is none; one before since is left out")
	assert.Equal(t, map[time.Time]Totals{
		firstWeek:  {Merged: 1, Reviews: 1},
		secondWeek: {Opened: 1},
	}, summary.ByPeriod[bob], "opened before since, merged in it: the merge counts")
	assert.Equal(t, Totals{Opened: 1, Merged: 1, Reviews: 1}, summary.Overall[ada])
}

func TestIdentities(t *testing.T) {
	ada := Person{Name: "Ada", Email: "ada@example.com"}
	cy := Person{Name: "Cy", Email: "cy@example.com"}
	identities := NewIdentities([]Commit{
		{Author: ada, Written: "Ada@Work.example.com"},
		{Author: cy, Written: "1234+cyrus@users.noreply.github.com"},
	}, Aliases{})
	tests := []struct {
		name    string
		account Account
		want    Person
	}{
		{name: "by an address as written, any case", account: Account{Login: "ada-l", Emails: []string{"ada@work.example.com"}}, want: ada},
		{name: "by the address after mailmap", account: Account{Login: "ada-l", Emails: []string{"ada@example.com"}}, want: ada},
		{name: "by the login in a noreply address", account: Account{Login: "cyrus"}, want: cy},
		{name: "by name", account: Account{Login: "someone", Names: []string{"Ada"}}, want: ada},
		{name: "unknown: by login", account: Account{Login: "dana"}, want: Person{Name: "dana"}},
		{name: "a bot stays a bot", account: Account{Login: "app/dependabot", Bot: true}, want: Person{Name: "app/dependabot[bot]"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := identities.Person(test.account)
			assert.Equal(t, test.want, got)
		})
	}
	assert.True(t, identities.Person(Account{Login: "app/dependabot", Bot: true}).Bot())
	assert.Equal(t, "login", noreplyLogin("login@users.noreply.github.com"))
	assert.Empty(t, noreplyLogin("login@example.com"))
}

func TestAliases(t *testing.T) {
	ada := Person{Name: "Ada", Email: "ada@example.com"}
	aliases, err := ParseAliases(map[string][]string{
		"Ada <ada@example.com>": {"Ada@Home.example.com", "Ada Lovelace", "@ada-l"},
	})
	require.NoError(t, err)
	tests := []struct {
		name    string
		person  Person
		written []string
		want    Person
	}{
		{name: "by another address, any case", person: Person{Name: "A", Email: "ada@home.example.com"}, want: ada},
		{name: "by the address as written", person: Person{Name: "A", Email: "mapped@example.com"}, written: []string{"ada@home.example.com"}, want: ada},
		{name: "by her own address, the name made hers", person: Person{Name: "ada", Email: "ada@example.com"}, want: ada},
		{name: "by another name", person: Person{Name: "Ada Lovelace", Email: "al@example.com"}, want: ada},
		{name: "someone else as they are", person: Person{Name: "Bob", Email: "bob@example.com"}, want: Person{Name: "Bob", Email: "bob@example.com"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, aliases.Person(test.person, test.written...))
		})
	}
	found, ok := aliases.Login("ADA-L")
	assert.True(t, ok)
	assert.Equal(t, ada, found)

	identities := NewIdentities(nil, aliases)
	assert.Equal(t, ada, identities.Person(Account{Login: "ada-l"}), "a login among the aliases")
	assert.Equal(t, ada, identities.Person(Account{Login: "other", Emails: []string{"ada@home.example.com"}}), "a login no commit knows, by an alias address")
}

func TestAliasesByName(t *testing.T) {
	aliases, err := ParseAliases(map[string][]string{
		"Ada Lovelace": {"@ada-l", "ada@example.com", "Ada@Work.example.com", "ada l"},
	})
	require.NoError(t, err)
	ada := Person{Name: "Ada Lovelace", Email: "ada@example.com"}
	tests := []struct {
		name   string
		person Person
	}{
		{name: "the first address, shown", person: Person{Name: "Ada", Email: "ada@example.com"}},
		{name: "another address", person: Person{Name: "A", Email: "ada@work.example.com"}},
		{name: "another name", person: Person{Name: "ada l", Email: "al@example.com"}},
		{name: "her name", person: Person{Name: "Ada Lovelace", Email: "lovelace@example.com"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, ada, aliases.Person(test.person))
		})
	}
	found, ok := aliases.Login("ada-l")
	assert.True(t, ok)
	assert.Equal(t, ada, found)
}

func TestParseAliasesFails(t *testing.T) {
	tests := []struct {
		name   string
		people map[string][]string
		want   string
	}{
		{name: "no address", people: map[string][]string{"Ada": {"@ada-l", "Ada L"}}, want: "Ada has no address; list at least one"},
		{name: "no name", people: map[string][]string{"<a@example.com>": nil}, want: "is no name"},
		{name: "an empty name", people: map[string][]string{" ": {"a@example.com"}}, want: "is no name"},
		{name: "an empty alias", people: map[string][]string{"Ada <a@example.com>": {" "}}, want: "Ada has an empty alias"},
		{name: "one alias, two people", people: map[string][]string{"Ada <a@example.com>": {"x@example.com"}, "Bob <b@example.com>": {"x@example.com"}}, want: `"x@example.com" is both`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseAliases(test.people)
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}
}

func TestReadAliases(t *testing.T) {
	made := newRepository(t)
	made.write("a.go", "a\n")
	made.commit("Ada <ada@example.com>", "2026-12-01T10:00:00+00:00", "One")
	made.write("b.go", "b\n")
	made.commit("ada <ada@home.example.com>", "2026-12-02T10:00:00+00:00", "Two")
	aliases, err := ParseAliases(map[string][]string{"Ada <ada@example.com>": {"ada@home.example.com"}})
	require.NoError(t, err)
	commits, err := Read(made.folder, Options{Aliases: aliases})
	require.NoError(t, err)
	require.Len(t, commits, 2)
	assert.Equal(t, commits[0].Author, commits[1].Author, "two addresses, one person")
	assert.Equal(t, "ada@home.example.com", commits[0].Written, "as written still")
}

func TestReadByAddress(t *testing.T) {
	made := newRepository(t)
	made.write("a.go", "a\n")
	made.commit("Bob <bob@example.com>", "2026-12-01T10:00:00+00:00", "One")
	made.write("b.go", "b\n")
	made.commit("Robert Smith <Bob@Example.com>", "2026-12-03T10:00:00+00:00", "Three")
	made.write("c.go", "c\n")
	made.commit("bob s <bob@example.com>", "2026-12-02T10:00:00+00:00", "Two")
	tests := []struct {
		name      string
		byAddress bool
		want      []string
	}{
		{name: "one person, by the newest commit's name", byAddress: true, want: []string{"Robert Smith", "Robert Smith", "Robert Smith"}},
		{name: "off: each name its own", byAddress: false, want: []string{"bob s", "Robert Smith", "Bob"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			commits, err := Read(made.folder, Options{ByAddress: test.byAddress})
			require.NoError(t, err)
			var names []string
			for _, commit := range commits {
				names = append(names, commit.Author.Name)
			}
			assert.Equal(t, test.want, names)
		})
	}
}
