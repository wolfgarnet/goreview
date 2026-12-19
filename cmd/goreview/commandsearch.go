package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/wolfgarnet/pixframe/palette"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/navigate"
	"github.com/wolfgarnet/goreview/store"
)

const (
	// minTextQuery is the shortest query searched for as text: shorter
	// matches nearly every line.
	minTextQuery = 3
	// maxTextMatches caps the text matches, the review's and the
	// repository's together.
	maxTextMatches = 200
	// grepDelay is the ticks a query must stay unchanged before the
	// repository is searched, so typing doesn't start a search a key.
	grepDelay = 9
)

// textMatch is a line whose text holds the query.
type textMatch struct {
	path string
	// line is the line's number in the file as it is now.
	line int
	text string
}

// commandSearch is what the command line reads in the background: the
// repository's files, once, and its lines matching the query.
type commandSearch struct {
	files        []string
	filesLoaded  bool
	filesLoading bool
	filesResult  chan []string

	// grepPending is a query waiting to be searched, since grepAt.
	grepPending string
	grepAt      int
	grepCancel  context.CancelFunc
	grepResult  chan grepResult
	// grepQuery is the query grepMatches are for.
	grepQuery   string
	grepMatches []textMatch
}

type grepResult struct {
	query   string
	matches []textMatch
}

// repositoryRoot is the folder files and text are read from: the one
// navigation reads, at the head under review. "" when there is none.
func (app *app) repositoryRoot() string {
	if app.navigator == nil {
		return ""
	}
	return app.navigator.root
}

// loadRepositoryFiles lists the repository's files in the background,
// once it succeeds; a pull request's worktree may not be ready the first
// time.
func (app *app) loadRepositoryFiles() {
	search := &app.commands.search
	root := app.repositoryRoot()
	if root == "" || search.filesLoaded || search.filesLoading {
		return
	}
	search.filesLoading = true
	results := make(chan []string, 1)
	search.filesResult = results
	go func() {
		output, err := exec.Command("git", "-C", root, "ls-files", "-z").Output()
		if err != nil {
			results <- nil
			return
		}
		var files []string
		for _, path := range strings.Split(strings.TrimRight(string(output), "\x00"), "\x00") {
			if path != "" {
				files = append(files, path)
			}
		}
		results <- files
	}()
}

// scheduleGrep searches the repository for query a little later, dropping
// a search under way for an older one.
func (app *app) scheduleGrep(query string) {
	search := &app.commands.search
	if search.grepCancel != nil {
		search.grepCancel()
		search.grepCancel = nil
	}
	search.grepPending, search.grepAt = "", app.commands.tick
	if utf8.RuneCountInString(query) >= minTextQuery && app.repositoryRoot() != "" {
		search.grepPending = query
	}
}

// pollCommandSearch starts a search whose query has settled, and takes
// what the background reads finished. It reports whether the list should
// be built again.
func (app *app) pollCommandSearch() bool {
	line := app.commands
	search := &line.search
	changed := false
	if search.grepPending != "" && line.tick-search.grepAt >= grepDelay {
		app.startGrep(search.grepPending)
		search.grepPending = ""
	}
	select {
	case files := <-search.filesResult:
		search.filesLoading = false
		if files != nil {
			search.files, search.filesLoaded = files, true
			changed = true
		}
	default:
	}
	select {
	case result := <-search.grepResult:
		if result.query == line.query {
			search.grepQuery, search.grepMatches = result.query, result.matches
			changed = true
		}
	default:
	}
	return changed
}

// startGrep searches the repository's files for query, plain and ignoring
// case, in the background.
func (app *app) startGrep(query string) {
	search := &app.commands.search
	ctx, cancel := context.WithCancel(context.Background())
	search.grepCancel = cancel
	results := make(chan grepResult, 1)
	search.grepResult = results
	root := app.repositoryRoot()
	go func() {
		matches, err := grep(ctx, root, query, maxTextMatches)
		if err != nil || ctx.Err() != nil {
			return
		}
		results <- grepResult{query: query, matches: matches}
	}()
}

// grep finds up to limit lines holding query in the repository's tracked
// files, plain text, ignoring case, binary files left out.
func grep(ctx context.Context, root string, query string, limit int) ([]textMatch, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // stops git once enough lines are read
	command := exec.CommandContext(ctx, "git", "-C", root, "grep", "-F", "-i", "-n", "-I", "-z", "--no-color", "-e", query)
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("searching the repository: %w", err)
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("searching the repository: %w", err)
	}
	var matches []textMatch
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() && len(matches) < limit {
		// path NUL line NUL text
		parts := bytes.SplitN(scanner.Bytes(), []byte{0}, 3)
		if len(parts) != 3 {
			continue
		}
		number, err := strconv.Atoi(string(parts[1]))
		if err != nil {
			continue
		}
		matches = append(matches, textMatch{path: string(parts[0]), line: number, text: string(parts[2])})
	}
	cancel()
	if err := command.Wait(); err != nil && len(matches) == 0 {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() == 1 {
			return nil, nil // no line matched
		}
		if ctx.Err() == nil {
			return nil, fmt.Errorf("searching the repository: %w", err)
		}
	}
	return matches, nil
}

// reviewMatches are the lines of the review's files, as they are now,
// holding query, ignoring case: up to limit.
func (app *app) reviewMatches(query string, limit int) []textMatch {
	wanted := strings.ToLower(query)
	var matches []textMatch
	for _, file := range app.view.Review().Files {
		if file.Diff.Status == diff.DeletedFile {
			continue
		}
		for _, line := range file.Diff.Lines {
			if line.Kind == diff.Removed || !strings.Contains(strings.ToLower(line.Text), wanted) {
				continue
			}
			matches = append(matches, textMatch{path: file.Diff.NewPath, line: line.New, text: line.Text})
			if len(matches) == limit {
				return matches
			}
		}
	}
	return matches
}

// textEntry is a line holding the query: "path:line  text", the query
// bright where it is in the text.
func (app *app) textEntry(section string, match textMatch, query string) *commandEntry {
	place := fmt.Sprintf("%s:%d", match.path, match.line)
	shown := strings.TrimSpace(strings.ReplaceAll(match.text, "\t", " "))
	label := place + "  " + shown
	var positions []int
	if at := strings.Index(strings.ToLower(shown), strings.ToLower(query)); at >= 0 && query != "" {
		start := utf8.RuneCountInString(place+"  ") + utf8.RuneCountInString(shown[:at])
		for index := range utf8.RuneCountInString(query) {
			positions = append(positions, start+index)
		}
	}
	location := navigate.Location{Path: match.path, Line: match.line, Column: 1}
	return &commandEntry{
		section: section, label: label, positions: positions,
		fit: fitMatch, prefix: utf8.RuneCountInString(place + "  "),
		run:    func() { app.jump(location) },
		recent: store.Recent{Kind: "line", ID: place},
	}
}

// fileEntry is a file: one of the review's, or the repository's.
func (app *app) fileEntry(section string, path string, inReview bool, positions []int) *commandEntry {
	entry := &commandEntry{section: section, label: path, positions: positions, recent: store.Recent{Kind: "file", ID: path}, fit: fitStart}
	if inReview {
		entry.hint = "in review"
	}
	entry.run = func() { app.openFile(path) }
	return entry
}

// openFile shows a file: the review's at its top, else as navigation opens
// one at the head.
func (app *app) openFile(path string) {
	if app.browsing() {
		app.browseFile(path, 0, true)
		return
	}
	for index, file := range app.view.Review().Files {
		if file.Diff.Path() == path {
			app.pushPlace(app.view.Place())
			app.view.ShowReviewIndex(index, -1)
			return
		}
	}
	app.jump(navigate.Location{Path: path, Line: 1, Column: 1})
}

// fileEntries are the files matching query, best first: the review's,
// then the repository's not in the review.
func (app *app) fileEntries(query string, skip map[store.Recent]bool) []*commandEntry {
	type scored struct {
		entry *commandEntry
		score int
	}
	var review, rest []scored
	inReview := map[string]bool{}
	for _, file := range app.view.Review().Files {
		path := file.Diff.Path()
		inReview[path] = true
		if score, positions, ok := palette.MatchPath(query, path); ok && !skip[store.Recent{Kind: "file", ID: path}] {
			review = append(review, scored{app.fileEntry(sectionFiles, path, true, positions), score})
		}
	}
	if query != "" {
		for _, path := range app.commands.search.files {
			if inReview[path] || skip[store.Recent{Kind: "file", ID: path}] {
				continue
			}
			if score, positions, ok := palette.MatchPath(query, path); ok {
				rest = append(rest, scored{app.fileEntry(sectionFiles, path, false, positions), score})
			}
		}
	}
	var entries []*commandEntry
	for _, group := range [][]scored{review, rest} {
		if query != "" {
			sortScored(group, func(index int) int { return group[index].score })
		}
		for _, one := range group {
			entries = append(entries, one.entry)
		}
	}
	return entries
}

// textEntries are the lines holding query: the review's, then the
// repository's from the last search, outside the review's files.
func (app *app) textEntries(query string, skip map[store.Recent]bool) []*commandEntry {
	if utf8.RuneCountInString(query) < minTextQuery {
		return nil
	}
	inReview := map[string]bool{}
	for _, file := range app.view.Review().Files {
		inReview[file.Diff.Path()] = true
	}
	matches := app.reviewMatches(query, maxTextMatches)
	if search := app.commands.search; search.grepQuery == query {
		for _, match := range search.grepMatches {
			if len(matches) == maxTextMatches {
				break
			}
			if !inReview[match.path] {
				matches = append(matches, match)
			}
		}
	}
	var entries []*commandEntry
	for _, match := range matches {
		entry := app.textEntry(sectionText, match, query)
		if !skip[entry.recent] {
			entries = append(entries, entry)
		}
	}
	return entries
}

// recentEntry is a recent file or line as an entry, if it still exists:
// a file in the review or the repository (any, before they are read), a
// line in such a file.
func (app *app) recentEntry(remembered store.Recent) (*commandEntry, bool) {
	exists := func(path string) bool {
		for _, file := range app.view.Review().Files {
			if file.Diff.Path() == path {
				return true
			}
		}
		search := app.commands.search
		if !search.filesLoaded {
			return app.repositoryRoot() != ""
		}
		for _, known := range search.files {
			if known == path {
				return true
			}
		}
		return false
	}
	switch remembered.Kind {
	case "file":
		if !exists(remembered.ID) {
			return nil, false
		}
		inReview := false
		for _, file := range app.view.Review().Files {
			inReview = inReview || file.Diff.Path() == remembered.ID
		}
		return app.fileEntry(sectionRecent, remembered.ID, inReview, nil), true
	case "line":
		colon := strings.LastIndex(remembered.ID, ":")
		if colon < 0 {
			return nil, false
		}
		path := remembered.ID[:colon]
		number, err := strconv.Atoi(remembered.ID[colon+1:])
		if err != nil || !exists(path) {
			return nil, false
		}
		match := textMatch{path: path, line: number}
		for _, file := range app.view.Review().Files {
			if file.Diff.Path() != path {
				continue
			}
			for _, line := range file.Diff.Lines {
				if line.Kind != diff.Removed && line.New == number {
					match.text = line.Text
				}
			}
		}
		entry := app.textEntry(sectionRecent, match, "")
		if match.text == "" {
			entry.label = remembered.ID
		}
		return entry, true
	}
	return nil, false
}
