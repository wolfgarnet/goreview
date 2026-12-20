package activity

import (
	"fmt"
	"regexp"
	"strings"
)

// Aliases make one person of several names, addresses and GitHub logins,
// as a .mailmap does, for a reviewer who would rather not change the
// repository's. They are applied after mailmap.
type Aliases struct {
	byEmail map[string]Person
	byName  map[string]Person
	byLogin map[string]Person
}

// personPattern reads a person as "Name <address>".
var personPattern = regexp.MustCompile(`^\s*(.*?)\s*<([^<>\s]+)>\s*$`)

// settingPerson is the person a setting names: by "Name <address>", or by
// a name alone and the first address among what else they go by.
func settingPerson(written string, others []string) (Person, error) {
	if personPattern.MatchString(written) {
		return ParsePerson(written)
	}
	name := strings.TrimSpace(written)
	if name == "" || strings.ContainsAny(name, "<>") {
		return Person{}, fmt.Errorf("%q is no name; write the name, then their addresses", written)
	}
	for _, other := range others {
		other = strings.TrimSpace(other)
		if strings.Contains(other, "@") && !strings.HasPrefix(other, "@") {
			return Person{Name: name, Email: other}, nil
		}
	}
	// Without an address, they would be one with every author without one.
	return Person{}, fmt.Errorf("%s has no address; list at least one", name)
}

// ParsePerson reads a person written as "Name <address>".
func ParsePerson(text string) (Person, error) {
	match := personPattern.FindStringSubmatch(text)
	if match == nil || match[1] == "" {
		return Person{}, fmt.Errorf("%q is no name; write the name, then their addresses", text)
	}
	return Person{Name: match[1], Email: match[2]}, nil
}

// ParseAliases reads people as the settings write them: each person's
// name, and the addresses, other names and GitHub logins ("@login") that
// are theirs. Their first address is the one shown. A name written as
// "Name <address>" gives the address shown itself.
func ParseAliases(people map[string][]string) (Aliases, error) {
	aliases := Aliases{byEmail: map[string]Person{}, byName: map[string]Person{}, byLogin: map[string]Person{}}
	claim := func(into map[string]Person, key string, person Person, alias string) error {
		if earlier, ok := into[key]; ok && earlier != person {
			return fmt.Errorf("%q is both %s and %s", alias, earlier.Name, person.Name)
		}
		into[key] = person
		return nil
	}
	for written, others := range people {
		person, err := settingPerson(written, others)
		if err != nil {
			return Aliases{}, err
		}
		if err := claim(aliases.byEmail, strings.ToLower(person.Email), person, person.Email); err != nil {
			return Aliases{}, err
		}
		if err := claim(aliases.byName, person.Name, person, person.Name); err != nil {
			return Aliases{}, err
		}
		for _, alias := range others {
			alias = strings.TrimSpace(alias)
			switch {
			case alias == "" || alias == "@":
				return Aliases{}, fmt.Errorf("%s has an empty alias", person.Name)
			case strings.HasPrefix(alias, "@"):
				err = claim(aliases.byLogin, strings.ToLower(alias[1:]), person, alias)
			case strings.Contains(alias, "@"):
				err = claim(aliases.byEmail, strings.ToLower(alias), person, alias)
			default:
				err = claim(aliases.byName, alias, person, alias)
			}
			if err != nil {
				return Aliases{}, err
			}
		}
	}
	return aliases, nil
}

// Person is who a person is under the aliases: by the addresses given,
// as a commit's address as written, then by their own, then by name; as
// they are when none is an alias.
func (aliases Aliases) Person(person Person, emails ...string) Person {
	for _, email := range append(emails, person.Email) {
		if found, ok := aliases.byEmail[strings.ToLower(email)]; ok {
			return found
		}
	}
	if found, ok := aliases.byName[person.Name]; ok {
		return found
	}
	return person
}

// Login is the person a GitHub login is an alias of.
func (aliases Aliases) Login(login string) (Person, bool) {
	found, ok := aliases.byLogin[strings.ToLower(login)]
	return found, ok
}
