package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"

	"github.com/wolfgarnet/goreview/activity"
)

func TestPersonIdentities(t *testing.T) {
	ada := activity.Person{Name: "Ada", Email: "ada@example.com"}
	commits := []activity.Commit{
		{Author: ada, Written: "ada@example.com"},
		{Author: ada, Written: "Ada@Home.example.com"},
		{Author: ada, Written: "ada@home.example.com"},
		{Author: activity.Person{Name: "Bob", Email: "bob@example.com"}, Written: "bob@example.com"},
	}
	assert.Equal(t, []string{"ada@example.com", "Ada@Home.example.com"}, personIdentities(ada, commits), "shown, then as written, each once")
	assert.Equal(t, []string{"@octocat"}, personIdentities(activity.Person{Name: "octocat"}, commits), "a GitHub account by its login")
}

func TestPlacePerson(t *testing.T) {
	start := func() *peopleList {
		return newPeopleList(map[string][]string{"Ada": {"ada@example.com"}, "Bob": {"bob@example.com", "ada@home.example.com"}})
	}
	tests := []struct {
		name       string
		identities []string
		is         string
		named      string
		want       map[string][]string
		problem    string
	}{
		{name: "joins a person, taken from another", identities: []string{"ada@home.example.com", "@ada-l"}, is: "Ada",
			want: map[string][]string{"Ada": {"ada@example.com", "ada@home.example.com", "@ada-l"}, "Bob": {"bob@example.com"}}},
		{name: "a person of their own", identities: []string{"carol@example.com"}, is: ownPerson, named: " Carol ",
			want: map[string][]string{"Ada": {"ada@example.com"}, "Bob": {"bob@example.com", "ada@home.example.com"}, "Carol": {"carol@example.com"}}},
		{name: "renamed, as their own", identities: []string{"bob@example.com", "ada@home.example.com"}, is: ownPerson, named: "Robert",
			want: map[string][]string{"Ada": {"ada@example.com"}, "Robert": {"bob@example.com", "ada@home.example.com"}}},
		{name: "no name", identities: []string{"carol@example.com"}, is: ownPerson, named: " ", problem: "needs a name"},
		{name: "a name with an address", identities: []string{"carol@example.com"}, is: ownPerson, named: "Carol <c@example.com>", problem: "type the name alone"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			list := start()
			_, problem := placePerson(list, test.identities, test.is, test.named)
			if test.problem != "" {
				assert.Contains(t, problem, test.problem)
				assert.Equal(t, start(), list, "refused: the list as it was")
				return
			}
			require.Empty(t, problem)
			got := map[string][]string{}
			for _, entry := range list.people {
				got[entry.name] = entry.addresses
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestActivityRightClickSaysWhoTheyAre(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	application := settingsApp(t)
	repository := filepath.Join(t.TempDir(), "repository")
	require.NoError(t, os.MkdirAll(repository, 0o755))
	commit := func(name string, email string, file string) {
		for _, arguments := range [][]string{{"add", "."}, {"commit", "-qm", file}} {
			command := exec.Command("git", arguments...)
			command.Dir = repository
			command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email,
				"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email)
			output, err := command.CombinedOutput()
			require.NoError(t, err, string(output))
		}
	}
	command := exec.Command("git", "init", "-q")
	command.Dir = repository
	require.NoError(t, command.Run())
	require.NoError(t, os.WriteFile(filepath.Join(repository, "a.go"), []byte("package a\n"), 0o644))
	commit("Ada", "ada@example.com", "a")
	require.NoError(t, os.WriteFile(filepath.Join(repository, "b.go"), []byte("package b\n"), 0o644))
	commit("A. Lovelace", "lovelace@home.example.com", "b")
	application.loader.Directory = repository
	application.ghProgram = "/no/such/gh"

	application.openActivity()
	waitForActivity := func() {
		deadline := time.Now().Add(10 * time.Second)
		for application.activity.read[application.activityRange().key()] == nil {
			require.True(t, time.Now().Before(deadline), "the history was not read")
			application.pollActivity()
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitForActivity()
	people := application.activity.shown.summary.People
	require.Len(t, people, 2, "two people at first")

	lovelace := 0
	if people[0].Name != "A. Lovelace" {
		lovelace = 1
	}
	application.askWhoIs(lovelace)
	prompt := application.valuePrompt
	require.True(t, prompt.IsOpen())
	prompt.Key(ebiten.KeyTab, pixframe.Modifiers{}) // to the name
	prompt.Key(ebiten.KeyA, pixframe.Modifiers{Control: true})
	for _, character := range "Ada" {
		prompt.Typed(character)
	}
	require.True(t, prompt.Submit(), prompt.Problem(1))

	assert.Equal(t, map[string][]string{"Ada": {"lovelace@home.example.com"}}, application.settings.Activity.People, "in the user's settings, in use")
	assert.Contains(t, fileText(t, application.layers[0].Base), "lovelace@home.example.com")
	waitForActivity()
	people = application.activity.shown.summary.People
	require.Len(t, people, 1, "read again: one person")
	assert.Equal(t, "Ada", people[0].Name)
}
