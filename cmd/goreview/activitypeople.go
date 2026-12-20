package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe/form"
	"gopkg.in/yaml.v3"

	"github.com/wolfgarnet/goreview/activity"
	"github.com/wolfgarnet/goreview/config"
)

// ownPerson is the choice that makes someone a person of their own.
const ownPerson = "A person of their own"

// askWhoIs is a right-click on a person in the activity: whether they are
// one of the people set, or one of their own by a name; their addresses
// go there, in the user's settings, and the history is read again.
func (app *app) askWhoIs(index int) {
	view := app.activity
	summary := view.shown.summary
	if index >= len(summary.People) {
		return
	}
	who := summary.People[index]
	user := app.layerIndex("user")
	if user < 0 {
		view.status.Label = "There are no user settings to keep people in"
		return
	}
	list, err := app.layerPeople(user)
	if err != nil {
		view.status.Label = err.Error()
		return
	}
	identities := personIdentities(who, view.shown.commits)
	choices := []string{ownPerson}
	chosen := ownPerson
	for _, entry := range list.people {
		choices = append(choices, entry.name)
		if entry.name == who.Name {
			chosen = entry.name
		}
	}
	app.valuePrompt.Open(form.Form{
		Title: "Who is " + who.Name + "?",
		Text:  "They wrote as " + strings.Join(identities, ", ") + ". Kept in your user settings, activity.people.",
		Fields: []form.Field{
			{Name: "is", Label: "Is", Kind: form.Choice, Choices: choices, Value: chosen,
				Description: "One of the people set, whose addresses theirs join; or a person of their own, named below."},
			{Name: "name", Label: "Named", Value: who.Name,
				Description: "The name a person of their own is shown by."},
		},
		Submit: "Save",
		Check: func(values form.Values) (string, string) {
			if field, problem := placePerson(list, identities, values.Text("is"), values.Text("name")); problem != "" {
				return field, problem
			}
			return "", ""
		},
	}, func(form.Values) { app.savePeopleFromActivity(user, list) })
}

// personIdentities are what a person of the activity is known by: their
// addresses, as shown and as their commits wrote them; a GitHub account
// no commit matched, by its login.
func personIdentities(who activity.Person, commits []activity.Commit) []string {
	if who.Email == "" {
		return []string{"@" + strings.TrimSuffix(who.Name, "[bot]")}
	}
	identities := []string{who.Email}
	for _, commit := range commits {
		written := commit.Written
		if commit.Author != who || written == "" {
			continue
		}
		if !slices.ContainsFunc(identities, func(other string) bool { return strings.EqualFold(other, written) }) {
			identities = append(identities, written)
		}
	}
	return identities
}

// placePerson puts identities with a person of the list, taking them from
// whoever had them; or makes a person of their own. It says which field is
// wrong and why, or "" when done.
func placePerson(original *peopleList, identities []string, is string, name string) (string, string) {
	// Worked on a copy, so a refusal leaves the list as it was.
	list := original.clone()
	target := is
	if is == ownPerson {
		named := strings.TrimSpace(name)
		if named == "" {
			return "name", "A person of their own needs a name"
		}
		target = named
	}
	for _, identity := range identities {
		for index := range list.people {
			list.people[index].addresses = slices.DeleteFunc(list.people[index].addresses, func(other string) bool { return strings.EqualFold(other, identity) })
		}
	}
	// One left with no address was this person under another name.
	list.people = slices.DeleteFunc(list.people, func(entry person) bool { return len(entry.addresses) == 0 && entry.name != target })
	if list.index(target) < 0 {
		if _, err := list.addPerson(target); err != nil {
			return "name", err.Error()
		}
	}
	for _, identity := range identities {
		if _, err := list.addAddress(target, identity); err != nil {
			return "is", err.Error()
		}
	}
	*original = *list
	return "", ""
}

// layerPeople is the people a settings file sets, or, when it sets none,
// those in force.
func (app *app) layerPeople(index int) (*peopleList, error) {
	value := app.settings.Activity.People
	if set, ok := app.layers[index].Read().Values[peopleKey]; ok {
		value = map[string][]string{}
		if err := yaml.Unmarshal([]byte(set), &value); err != nil {
			return nil, fmt.Errorf("reading %s: %w", peopleKey, err)
		}
	}
	return newPeopleList(value), nil
}

// savePeopleFromActivity writes the people to a settings file, puts them
// in use, and reads the history again with them.
func (app *app) savePeopleFromActivity(index int, list *peopleList) {
	view := app.activity
	text, err := list.text()
	if err == nil {
		err = config.Set(app.layers, index, peopleKey, text)
	}
	if err == nil {
		err = app.reloadSettings()
	}
	if err != nil {
		view.status.Label = "Saving the people failed: " + err.Error()
		return
	}
	if app.settingsPage != nil {
		app.readSettingsFiles()
	}
	// The commits carry the people as they were read: read them again.
	view.aliases, _ = activity.ParseAliases(app.settings.Activity.People)
	view.generation++
	view.read = map[string]*activityRead{}
	view.reading = map[string]bool{}
	app.showActivity()
	for over := index + 1; over < len(app.layers); over++ {
		if _, ok := app.layers[over].Read().Values[peopleKey]; ok {
			view.status.Label += " · " + app.layers[over].Name + " sets its own people, over yours: remove them on the settings page"
		}
	}
}
