package activity

import (
	"slices"
	"strings"
	"time"
)

// Pull is a pull request as the activity counts it: who opened it and
// when, when it was merged, and the reviews given on it.
type Pull struct {
	Number int
	Title  string
	URL    string
	State  string
	Author Person
	Opened time.Time
	// Merged is zero for a pull request not merged.
	Merged  time.Time
	Reviews []Review
}

// Review is a review given on a pull request.
type Review struct {
	Reviewer Person
	When     time.Time
}

// Account is a GitHub account and what is known of it besides its login:
// the names and addresses on the commits it wrote.
type Account struct {
	Login string
	Bot   bool
	// Names and Emails are those of the account's commits, as written.
	Names  []string
	Emails []string
}

// Identities join GitHub accounts to the people of the history, so a
// person's pull requests and commits are one series.
type Identities struct {
	aliases Aliases
	byEmail map[string]Person
	byName  map[string]Person
	byLogin map[string]Person
}

// NewIdentities learns who is who from the commits read: their addresses
// as written and after mailmap, their names, and the login in a GitHub
// noreply address; and from the aliases, which come first.
func NewIdentities(commits []Commit, aliases Aliases) Identities {
	identities := Identities{aliases: aliases, byEmail: map[string]Person{}, byName: map[string]Person{}, byLogin: map[string]Person{}}
	for _, commit := range commits {
		for _, email := range []string{commit.Written, commit.Author.Email} {
			email = strings.ToLower(email)
			identities.byEmail[email] = commit.Author
			if login := noreplyLogin(email); login != "" {
				identities.byLogin[login] = commit.Author
			}
		}
		identities.byName[commit.Author.Name] = commit.Author
		if commit.Named != "" {
			// The name as written too: GitHub has that one.
			identities.byName[commit.Named] = commit.Author
		}
	}
	return identities
}

// Person is the person of the history an account is, found by its login
// among the aliases, its commits' addresses, its login in a noreply
// address, its commits' names or its login as a commit's name, in that
// order. An account found by none
// is a person of its own, named by its login, unless the aliases name it.
func (identities Identities) Person(account Account) Person {
	if person, ok := identities.aliases.Login(account.Login); ok {
		return person
	}
	for _, email := range account.Emails {
		if person, ok := identities.byEmail[strings.ToLower(email)]; ok {
			return person
		}
	}
	if person, ok := identities.byLogin[strings.ToLower(account.Login)]; ok {
		return person
	}
	for _, name := range append(slices.Clone(account.Names), account.Login) {
		if person, ok := identities.byName[name]; ok {
			return person
		}
	}
	for _, name := range account.Names {
		// A name the aliases give, among commits not read.
		if person := identities.aliases.Person(Person{Name: name}); person.Email != "" {
			return person
		}
	}
	person := identities.aliases.Person(Person{Name: account.Login}, account.Emails...)
	if person.Name != account.Login {
		return person
	}
	if account.Bot && !person.Bot() {
		person.Name += "[bot]"
	}
	return person
}

// noreplyLogin is the login in a GitHub noreply address,
// 123+login@users.noreply.github.com or login@users.noreply.github.com;
// "" for any other address.
func noreplyLogin(email string) string {
	local, found := strings.CutSuffix(email, "@users.noreply.github.com")
	if !found {
		return ""
	}
	if _, login, numbered := strings.Cut(local, "+"); numbered {
		return login
	}
	return local
}
