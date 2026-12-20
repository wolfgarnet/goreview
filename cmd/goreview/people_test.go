package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"

	"github.com/wolfgarnet/goreview/config"
)

func TestPeopleList(t *testing.T) {
	list := newPeopleList(map[string][]string{
		"Bob":                   {"bob@example.com"},
		"Ada <ada@example.com>": {"ada@home.example.com", "ADA@example.com", "@ada-l"},
	})
	require.Len(t, list.people, 2)
	assert.Equal(t, person{name: "Ada", addresses: []string{"ada@example.com", "ada@home.example.com", "@ada-l"}}, list.people[0],
		"the old form becomes a name, its address first; sorted by name; no address twice")

	tests := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{name: "a person", run: func() (string, error) { return list.addPerson(" Carol ") }},
		{name: "no name", run: func() (string, error) { return list.addPerson(" ") }, want: "type the person's name first"},
		{name: "a name with an address", run: func() (string, error) { return list.addPerson("Dan <d@example.com>") }, want: "type the name alone"},
		{name: "twice", run: func() (string, error) { return list.addPerson("Bob") }, want: "Bob is there already"},
		{name: "an address", run: func() (string, error) { return list.addAddress("Carol", "carol@example.com") }},
		{name: "a login", run: func() (string, error) { return list.addAddress("Carol", "@carol") }},
		{name: "no address", run: func() (string, error) { return list.addAddress("Carol", "") }, want: "type an address first"},
		{name: "another's address", run: func() (string, error) { return list.addAddress("Carol", "Bob@Example.com") }, want: "Bob has Bob@Example.com already"},
		{name: "to no one", run: func() (string, error) { return list.addAddress("Eve", "e@example.com") }, want: "Eve is gone"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.run()
			if test.want == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}

	changes := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{name: "a name", run: func() (string, error) { return list.renamePerson("Carol", "Carol Smith") }},
		{name: "a name to another's", run: func() (string, error) { return list.renamePerson("Carol Smith", "Bob") }, want: "Bob is there already"},
		{name: "a name to itself", run: func() (string, error) { return list.renamePerson("Carol Smith", " Carol Smith ") }},
		{name: "an address", run: func() (string, error) {
			return list.changeAddress("Carol Smith", "carol@example.com", "carol@new.example.com")
		}},
		{name: "an address recased", run: func() (string, error) {
			return list.changeAddress("Carol Smith", "carol@new.example.com", "Carol@New.example.com")
		}},
		{name: "an address to another's", run: func() (string, error) { return list.changeAddress("Carol Smith", "@carol", "bob@example.com") }, want: "Bob has bob@example.com already"},
		{name: "an address gone", run: func() (string, error) { return list.changeAddress("Carol Smith", "x@example.com", "y@example.com") }, want: "has no x@example.com"},
	}
	for _, test := range changes {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.run()
			if test.want == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}
	assert.Equal(t, person{name: "Carol Smith", addresses: []string{"Carol@New.example.com", "@carol"}}, list.people[2], "renamed, sorted, the address in its place")

	list.makeShown("Ada", "ada@home.example.com")
	assert.Equal(t, "ada@home.example.com", list.people[0].shown())
	list.removeAddress("Ada", "@ada-l")
	list.removePerson("Bob")
	text, err := list.text()
	require.NoError(t, err)
	assert.Equal(t, "Ada:\n    - ada@home.example.com\n    - ada@example.com\nCarol Smith:\n    - Carol@New.example.com\n    - '@carol'\n", text)
}

// answerPrompt types over the value in the form over the setting modal,
// and submits it, saying whether it was taken.
func answerPrompt(t *testing.T, application *app, typed string) bool {
	t.Helper()
	prompt := application.valuePrompt
	require.True(t, prompt.IsOpen(), "a form asks")
	prompt.Key(ebiten.KeyA, pixframe.Modifiers{Control: true})
	prompt.Key(ebiten.KeyBackspace, pixframe.Modifiers{})
	for _, character := range typed {
		prompt.Typed(character)
	}
	return prompt.Submit()
}

func TestSettingModalEditsPeople(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	user := application.layers[0].Base

	modal := editInModal(t, application, peopleKey)
	require.NotNil(t, modal.people, "people, not YAML")
	assert.Equal(t, "user", application.targetName(), "people go to the user's own settings at first")
	application.askNewPerson()
	require.True(t, answerPrompt(t, application, "Ada Lovelace"))
	assert.True(t, application.valuePrompt.IsOpen(), "her first address asked for next")
	application.valuePrompt.Close()
	application.saveSettingModal()
	assert.True(t, application.settingModalOpen(), "refused: Ada has no address")
	assert.Contains(t, modal.status.Label, "Ada Lovelace has no address")

	application.askNewAddress("Ada Lovelace")
	require.True(t, answerPrompt(t, application, "ada@example.com"))
	application.askNewAddress("Ada Lovelace")
	assert.False(t, answerPrompt(t, application, "ADA@example.com"), "hers already: refused")
	assert.Equal(t, "Ada Lovelace has ADA@example.com already", application.valuePrompt.Problem(0))
	require.True(t, answerPrompt(t, application, "ada@work.example.com"))
	application.saveSettingModal()
	assert.False(t, application.settingModalOpen())
	assert.Equal(t, map[string][]string{"Ada Lovelace": {"ada@example.com", "ada@work.example.com"}}, application.settings.Activity.People, "in use at once")
	assert.Contains(t, fileText(t, user), "ada@work.example.com")
	assert.Equal(t, "private", application.targetName(), "the page's own target back once closed")

	modal = editInModal(t, application, peopleKey)
	require.Len(t, modal.people.list.people, 1, "as the file sets it")
	application.askPeopleValue("Ada Lovelace", "ada@work.example.com")
	assert.Equal(t, "ada@work.example.com", application.valuePrompt.Text(0), "the address to change")
	require.True(t, answerPrompt(t, application, "ada@lab.example.com"))
	application.askPeopleValue("Ada Lovelace", "")
	require.True(t, answerPrompt(t, application, "Ada King"))
	application.saveSettingModal()
	assert.Equal(t, map[string][]string{"Ada King": {"ada@example.com", "ada@lab.example.com"}}, application.settings.Activity.People, "renamed, the address changed")

	modal = editInModal(t, application, peopleKey)
	modal.people.list.removePerson("Ada King")
	application.saveSettingModal()
	assert.False(t, application.settingModalOpen())
	assert.Empty(t, application.settings.Activity.People, "no people: the setting goes from the file")
}

func TestSettingModalPeopleOverridden(t *testing.T) {
	application := settingsApp(t)
	private := application.layers[2].Base + ".yaml"
	user := application.layers[0].Base + ".yaml"
	require.NoError(t, os.WriteFile(user, []byte("activity:\n  people:\n    Wolfgang:\n      - w@example.com\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Dir(private), 0o755))
	require.NoError(t, os.WriteFile(private, []byte("activity:\n  people:\n    wolfgarnet:\n      - w@example.com\n"), 0o644))
	settings, _, err := config.Load(application.layers)
	require.NoError(t, err)
	application.settings = settings
	application.openSettingsPage()
	require.Equal(t, map[string][]string{"wolfgarnet": {"w@example.com"}}, application.settings.Activity.People, "an old copy in private goes over the user's")

	modal := editInModal(t, application, peopleKey)
	assert.Equal(t, "user", application.targetName())
	assert.Equal(t, "Wolfgang", modal.people.list.people[0].name, "the user's own list to edit")
	assert.Equal(t, "private sets its own list, which goes over this one here: remove it to use this one.", application.peopleSourceNote())
	require.Equal(t, 2, application.overridingPeople())
	application.removeOverridingPeople(2)
	assert.Equal(t, -1, application.overridingPeople())
	assert.Empty(t, application.peopleSourceNote())
	assert.Equal(t, map[string][]string{"Wolfgang": {"w@example.com"}}, application.settings.Activity.People, "the user's list in force")
	assert.NotContains(t, fileText(t, application.layers[2].Base), "people")

	application.chooseModalTarget(2)
	assert.Equal(t, "These are user's. Saved to private, they replace user's list wherever private applies.", application.peopleSourceNote())
	application.askPeopleValue("Wolfgang", "")
	require.True(t, answerPrompt(t, application, "Christian"))
	application.saveSettingModal()
	require.False(t, application.settingModalOpen(), modal.status.Label)
	assert.Equal(t, map[string][]string{"Christian": {"w@example.com"}}, application.settings.Activity.People, "renamed here, not both")
	assert.Equal(t, "private", application.targetName(), "picked: kept")
}
