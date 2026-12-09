package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/wolfgarnet/goreview/coreframe/palette"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/store"
)

// maxGoTo is how many files "path:line" offers.
const maxGoTo = 5

// lineQuery is a query naming a line: ":40" in the file on show,
// "path:40" in a file.
var lineQuery = regexp.MustCompile(`^\s*(.*?):(\d+)\s*$`)

// goToEntries are the places a query like ":40" or "rows.go:40" names:
// the line in the file on show, or in the files whose path is the one
// typed, ends with it, or else matches it best.
func (app *app) goToEntries(query string) []*commandEntry {
	parts := lineQuery.FindStringSubmatch(query)
	if parts == nil {
		return nil
	}
	number, err := strconv.Atoi(parts[2])
	if err != nil || number < 1 {
		return nil
	}
	typed := strings.TrimSpace(parts[1])
	if typed == "" {
		file := app.view.File()
		if file == nil {
			return nil
		}
		path := file.Diff.Path()
		return []*commandEntry{app.goToEntry(fmt.Sprintf("Go to line %d in %s", number, path), path, number)}
	}
	var entries []*commandEntry
	for _, path := range app.filesFor(typed) {
		entries = append(entries, app.goToEntry(fmt.Sprintf("Go to %s:%d", path, number), path, number))
	}
	return entries
}

func (app *app) goToEntry(label string, path string, number int) *commandEntry {
	location := navigate.Location{Path: path, Line: number, Column: 1}
	return &commandEntry{
		section: sectionGoTo, label: label, fit: fitStart,
		run:    func() { app.jump(location) },
		recent: store.Recent{Kind: "line", ID: fmt.Sprintf("%s:%d", path, number)},
	}
}

// filesFor are the files a typed path names, at most maxGoTo: the one with
// that path, else those whose path ends with it, else the best fuzzy
// matches. The review's files come first among equals.
func (app *app) filesFor(typed string) []string {
	seen := map[string]bool{}
	var known []string
	for _, file := range app.view.Review().Files {
		if path := file.Diff.Path(); !seen[path] {
			seen[path] = true
			known = append(known, path)
		}
	}
	for _, path := range app.commands.search.files {
		if !seen[path] {
			seen[path] = true
			known = append(known, path)
		}
	}
	if seen[typed] {
		return []string{typed}
	}
	var ending []string
	for _, path := range known {
		if strings.HasSuffix(path, "/"+typed) {
			ending = append(ending, path)
		}
	}
	if len(ending) > 0 {
		return ending[:min(len(ending), maxGoTo)]
	}
	type scored struct {
		path  string
		score int
	}
	var found []scored
	for _, path := range known {
		if score, _, ok := palette.MatchPath(typed, path); ok {
			found = append(found, scored{path, score})
		}
	}
	sortScored(found, func(index int) int { return found[index].score })
	var paths []string
	for index, one := range found {
		if index == maxGoTo {
			break
		}
		paths = append(paths, one.path)
	}
	return paths
}
