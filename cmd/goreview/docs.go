package main

import (
	"os/exec"
	"strings"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/diff"
)

// repositoryDocs are the repository's files, listed once per root, for
// picking the documents a question names.
type repositoryDocs struct {
	root  string
	files []string
}

// relevantDocs are the documents an AI question names for the agent to
// read first: subject is the file asked about, "" for the whole review.
func (app *app) relevantDocs(subject string) []ask.Doc {
	settings := app.settings.AI.Docs
	root := app.repositoryRoot()
	if settings.Most == 0 || root == "" {
		return nil
	}
	if app.docs.root != root {
		output, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
		if err != nil {
			return nil // no documents named: the question goes on without
		}
		app.docs = repositoryDocs{root: root}
		for _, file := range strings.Split(string(output), "\x00") {
			if file != "" {
				app.docs.files = append(app.docs.files, file)
			}
		}
	}
	var changed []string
	for _, file := range app.view.Review().Files {
		if file.Diff.Status != diff.DeletedFile {
			changed = append(changed, file.Diff.Path())
		}
	}
	return ask.Docs(ask.DocSources{
		Files:    app.docs.files,
		Patterns: settings.Patterns,
		Changed:  changed,
		Account:  app.pullBackground() + "\n" + app.commitMessages(),
		Subject:  subject,
		Most:     settings.Most,
	})
}
