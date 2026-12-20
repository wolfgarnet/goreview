package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"gopkg.in/yaml.v3"

	"github.com/wolfgarnet/pixframe/form"

	"github.com/wolfgarnet/goreview/activity"
	"github.com/wolfgarnet/goreview/config"
)

// peopleKey is the setting edited as people and their addresses rather
// than as YAML.
const peopleKey = "activity.people"

// person is one person of the setting: their name, and their addresses,
// the first shown, with any other names and GitHub logins.
type person struct {
	name      string
	addresses []string
}

// peopleList is the setting as the modal edits it, people by name.
type peopleList struct {
	people []person
}

// newPeopleList reads the setting's value; a person written as
// "Name <address>" becomes the name, their address first.
func newPeopleList(value map[string][]string) *peopleList {
	list := &peopleList{}
	for written, others := range value {
		entry := person{name: strings.TrimSpace(written)}
		if parsed, err := activity.ParsePerson(written); err == nil {
			entry = person{name: parsed.Name, addresses: []string{parsed.Email}}
		}
		for _, other := range others {
			if other = strings.TrimSpace(other); other != "" && !entry.has(other) {
				entry.addresses = append(entry.addresses, other)
			}
		}
		list.people = append(list.people, entry)
	}
	list.sort()
	return list
}

// clone is a copy to change without changing the list.
func (list *peopleList) clone() *peopleList {
	copied := &peopleList{}
	for _, entry := range list.people {
		copied.people = append(copied.people, person{name: entry.name, addresses: slices.Clone(entry.addresses)})
	}
	return copied
}

func (list *peopleList) sort() {
	slices.SortFunc(list.people, func(first person, second person) int {
		return strings.Compare(strings.ToLower(first.name), strings.ToLower(second.name))
	})
}

// has says whether the person goes by an address already, case aside.
func (entry person) has(address string) bool {
	return slices.ContainsFunc(entry.addresses, func(other string) bool { return strings.EqualFold(other, address) })
}

// index is the person of a name, -1 for none.
func (list *peopleList) index(name string) int {
	return slices.IndexFunc(list.people, func(entry person) bool { return entry.name == name })
}

// addPerson adds a person by name, with no address yet.
func (list *peopleList) addPerson(typed string) (string, error) {
	name, err := list.checkName(typed, "")
	if err != nil {
		return "", err
	}
	list.people = append(list.people, person{name: name})
	list.sort()
	return name, nil
}

// renamePerson gives a person another name, their addresses kept.
func (list *peopleList) renamePerson(old string, typed string) (string, error) {
	at := list.index(old)
	if at < 0 {
		return "", fmt.Errorf("%s is gone", old)
	}
	name, err := list.checkName(typed, old)
	if err != nil {
		return "", err
	}
	list.people[at].name = name
	list.sort()
	return name, nil
}

// checkName is a name typed, trimmed, when it can be a person's: not
// empty, without an address, and no one else's; kept may keep its own.
func (list *peopleList) checkName(typed string, kept string) (string, error) {
	name := strings.TrimSpace(typed)
	switch {
	case name == "":
		return "", errors.New("type the person's name first")
	case strings.ContainsAny(name, "<>"):
		return "", fmt.Errorf("%q: type the name alone; add addresses after", name)
	case name != kept && list.index(name) >= 0:
		return "", fmt.Errorf("%s is there already", name)
	}
	return name, nil
}

// addAddress adds an address, another name or a GitHub login to a person.
func (list *peopleList) addAddress(name string, typed string) (string, error) {
	at := list.index(name)
	if at < 0 {
		return "", fmt.Errorf("%s is gone", name)
	}
	address, err := list.checkAddress(typed, "")
	if err != nil {
		return "", err
	}
	list.people[at].addresses = append(list.people[at].addresses, address)
	return address, nil
}

// changeAddress puts another address in one's place.
func (list *peopleList) changeAddress(name string, old string, typed string) (string, error) {
	at := list.index(name)
	if at < 0 {
		return "", fmt.Errorf("%s is gone", name)
	}
	place := slices.Index(list.people[at].addresses, old)
	if place < 0 {
		return "", fmt.Errorf("%s has no %s", name, old)
	}
	address, err := list.checkAddress(typed, old)
	if err != nil {
		return "", err
	}
	list.people[at].addresses[place] = address
	return address, nil
}

// checkAddress is an address typed, trimmed, when no one has it yet; kept
// may be typed again, differently cased.
func (list *peopleList) checkAddress(typed string, kept string) (string, error) {
	address := strings.TrimSpace(typed)
	if address == "" || address == "@" {
		return "", errors.New("type an address first")
	}
	if strings.EqualFold(address, kept) {
		return address, nil
	}
	for _, entry := range list.people {
		if entry.has(address) {
			return "", fmt.Errorf("%s has %s already", entry.name, address)
		}
	}
	return address, nil
}

func (list *peopleList) removePerson(name string) {
	if at := list.index(name); at >= 0 {
		list.people = slices.Delete(list.people, at, at+1)
	}
}

func (list *peopleList) removeAddress(name string, address string) {
	if at := list.index(name); at >= 0 {
		list.people[at].addresses = slices.DeleteFunc(list.people[at].addresses, func(other string) bool { return other == address })
	}
}

// makeShown puts an address first, the one the activity shows.
func (list *peopleList) makeShown(name string, address string) {
	at := list.index(name)
	if at < 0 {
		return
	}
	addresses := slices.DeleteFunc(slices.Clone(list.people[at].addresses), func(other string) bool { return other == address })
	list.people[at].addresses = append([]string{address}, addresses...)
}

// shown is the address a person is shown with: their first email address.
func (entry person) shown() string {
	for _, address := range entry.addresses {
		if strings.Contains(address, "@") && !strings.HasPrefix(address, "@") {
			return address
		}
	}
	return ""
}

// text is the setting as YAML, for saving.
func (list *peopleList) text() (string, error) {
	value := map[string][]string{}
	for _, entry := range list.people {
		value[entry.name] = append([]string{}, entry.addresses...)
	}
	data, err := yaml.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("writing %s: %w", peopleKey, err)
	}
	return string(data), nil
}

// peopleEditor is the modal's rows for the people: each person with their
// addresses. A name or an address is added or changed in a small form
// over the modal.
type peopleEditor struct {
	list *peopleList
	// container holds the rows, made again on every change.
	container *widget.Container
}

// newPeopleEditor makes the editor for the setting as the target file
// sets it, else as in force.
func (app *app) newPeopleEditor() (*peopleEditor, error) {
	value := app.settings.Activity.People
	page := app.settingsPage
	if page.target < len(page.read) {
		if set, ok := page.read[page.target].Values[peopleKey]; ok {
			value = map[string][]string{}
			if err := yaml.Unmarshal([]byte(set), &value); err != nil {
				return nil, fmt.Errorf("reading %s: %w", peopleKey, err)
			}
		}
	}
	people := &peopleEditor{list: newPeopleList(value)}
	people.container = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		widget.RowLayoutOpts.Spacing(int(4*app.scale)),
	)))
	return people, nil
}

// buildPeople makes the rows again from the setting as edited.
func (app *app) buildPeople() {
	modal := app.settingModal
	people := modal.people
	face := app.settingsPage.face
	theme := app.theme
	scale := app.scale
	row := func(indent int) *widget.Container {
		return widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Spacing(int(4*scale)),
			widget.RowLayoutOpts.Padding(&widget.Insets{Left: indent}),
		)))
	}
	dim := func(value string) *widget.Text {
		return widget.NewText(
			widget.TextOpts.Text(value, face, theme.Dim),
			widget.TextOpts.Padding(&widget.Insets{Top: int(3 * scale), Left: int(6 * scale), Right: int(6 * scale)}),
		)
	}
	addressWidth := int(220 * scale)
	for _, entry := range people.list.people {
		for _, address := range entry.addresses {
			width, _ := text.Measure(address+"    ", *face, 0)
			addressWidth = max(addressWidth, int(width))
		}
	}
	indent := int(24 * scale)

	people.container.RemoveChildren()
	if note := app.peopleSourceNote(); note != "" {
		people.container.AddChild(dim(note))
	}
	if over := app.overridingPeople(); over >= 0 {
		name := app.layers[over].Name
		line := row(0)
		line.AddChild(app.newButton(face, "Remove "+name+"'s list", "Take the people out of "+name+"'s settings, so the list here is the one in force there too.", func() {
			app.removeOverridingPeople(over)
		}))
		people.container.AddChild(line)
	}
	if len(people.list.people) == 0 {
		people.container.AddChild(dim("No people yet."))
	}
	for _, entry := range people.list.people {
		name := entry.name
		heading := row(0)
		heading.AddChild(app.peopleValue(name, "Rename "+name, 0, func() { app.askPeopleValue(name, "") }))
		heading.AddChild(app.newButton(face, "Add address", "Add an email address of "+name+", another name of theirs, or a GitHub login as @login.", func() {
			app.askNewAddress(name)
		}))
		heading.AddChild(app.newButton(face, "Remove person", "Take "+name+" out; their commits count under the names they wrote again.", func() {
			people.list.removePerson(name)
			app.buildPeople()
		}))
		people.container.AddChild(heading)
		if len(entry.addresses) == 0 {
			line := row(indent)
			line.AddChild(dim("No address yet: one is needed."))
			people.container.AddChild(line)
		}
		shown := entry.shown()
		for _, address := range entry.addresses {
			line := row(indent)
			line.AddChild(app.peopleValue(address, "Change this address of "+name, addressWidth, func() { app.askPeopleValue(name, address) }))
			switch {
			case address == shown:
				line.AddChild(dim("shown"))
			case strings.Contains(address, "@") && !strings.HasPrefix(address, "@"):
				line.AddChild(app.newButton(face, "Show this", "Show "+name+" with this address.", func() {
					people.list.makeShown(name, address)
					app.buildPeople()
				}))
			}
			line.AddChild(app.newButton(face, "Remove", "Take "+address+" from "+name+".", func() {
				people.list.removeAddress(name, address)
				app.buildPeople()
			}))
			people.container.AddChild(line)
		}
	}
	adding := row(0)
	adding.AddChild(app.newButton(face, "Add person", "Add a person by name; then their addresses.", app.askNewPerson))
	people.container.AddChild(adding)
	modal.panel.RequestRelayout()
}

// overridingPeople is the file over the target that sets a list of its
// own, which hides the target's; -1 for none.
func (app *app) overridingPeople() int {
	page := app.settingsPage
	for index := len(page.read) - 1; index > page.target; index-- {
		if _, ok := page.read[index].Values[peopleKey]; ok {
			return index
		}
	}
	return -1
}

// removeOverridingPeople takes the list out of a file over the target.
func (app *app) removeOverridingPeople(index int) {
	name := app.layers[index].Name
	if err := config.Remove(app.layers, index, peopleKey); err != nil {
		app.setModalStatus(err.Error())
		return
	}
	app.setPageText(app.settingsPage.notice, app.afterSettingEdit(peopleKey, "Removed "+peopleKey+" from "+name))
	app.setModalStatus("Removed " + name + "'s list · the one here is in force wherever it applies")
	app.buildPeople()
}

// peopleSourceNote says how the list saved to the target file stands to
// the other files: each file's list replaces those of the files under it.
func (app *app) peopleSourceNote() string {
	page := app.settingsPage
	target := app.targetName()
	source := app.settingSource(peopleKey)
	sourceIndex := app.layerIndex(source)
	switch {
	case source == "default" || source == target:
		return ""
	case sourceIndex > page.target:
		return source + " sets its own list, which goes over this one here: remove it to use this one."
	}
	return "These are " + source + "'s. Saved to " + target + ", they replace " + source + "'s list wherever " + target + " applies."
}

// peopleValue is a name or an address as a button, its text to the left:
// a click changes it.
func (app *app) peopleValue(value string, tip string, width int, clicked func()) *widget.Button {
	theme := app.theme
	scale := app.scale
	return widget.NewButton(
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.ToolTip(app.kit.Tooltip(tip+".")),
			widget.WidgetOpts.MinSize(width, 0),
		),
		widget.ButtonOpts.Image(app.kit.ToggleImage(false)),
		widget.ButtonOpts.Text(value, app.settingsPage.face, &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
		widget.ButtonOpts.TextPosition(widget.TextPositionStart, widget.TextPositionCenter),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(3 * scale), Bottom: int(3 * scale)}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { clicked() }),
	)
}

// askPeople asks for one value in the form over the modal: put says what
// is wrong with it, or does it and says "".
func (app *app) askPeople(title string, label string, value string, hint string, put func(typed string) string) {
	app.valuePrompt.Open(form.Form{
		Title:  title,
		Submit: "OK",
		Fields: []form.Field{{Name: "value", Label: label, Value: value, Hint: hint, Required: true}},
		Check: func(values form.Values) (string, string) {
			if problem := put(values.Text("value")); problem != "" {
				return "value", problem
			}
			return "", ""
		},
	}, func(form.Values) { app.buildPeople() })
}

// problem is an error's message, "" for none.
func problem(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// askNewPerson is Add person; their first address is asked for next.
func (app *app) askNewPerson() {
	list := app.settingModal.people.list
	added := ""
	app.valuePrompt.Open(form.Form{
		Title:  "Add a person",
		Text:   "Their name as the activity shows it; their addresses come next.",
		Submit: "Add",
		Fields: []form.Field{{Name: "value", Label: "Name", Hint: "Ada Lovelace", Required: true}},
		Check: func(values form.Values) (string, string) {
			name, err := list.addPerson(values.Text("value"))
			if err != nil {
				return "value", err.Error()
			}
			added = name
			return "", ""
		},
	}, func(form.Values) {
		app.buildPeople()
		app.askNewAddress(added)
	})
}

// askNewAddress is a person's Add address.
func (app *app) askNewAddress(name string) {
	list := app.settingModal.people.list
	app.askPeople("Add an address of "+name, "Address", "", "ada@example.com, another name, or @login", func(typed string) string {
		_, err := list.addAddress(name, typed)
		return problem(err)
	})
}

// askPeopleValue changes a person's name, or one of their addresses.
func (app *app) askPeopleValue(name string, address string) {
	list := app.settingModal.people.list
	if address == "" {
		app.askPeople("Rename "+name, "Name", name, "", func(typed string) string {
			_, err := list.renamePerson(name, typed)
			return problem(err)
		})
		return
	}
	app.askPeople("Change an address of "+name, "Address", address, "", func(typed string) string {
		_, err := list.changeAddress(name, address, typed)
		return problem(err)
	})
}

// removePeople saves no people: the setting goes from the target file.
func (app *app) removePeople() (string, bool) {
	page := app.settingsPage
	if _, ok := page.read[page.target].Values[peopleKey]; !ok {
		return "No people to save in " + app.targetName(), false
	}
	return app.removeSetting(peopleKey)
}
