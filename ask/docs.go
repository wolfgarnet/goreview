package ask

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/wolfgarnet/goreview/scope"
)

// DefaultDocPatterns are the files taken for documentation: text formats
// by name, the files under a docs folder, and Go's package comments.
var DefaultDocPatterns = []string{"*.md", "*.rst", "*.adoc", "docs/", "doc/", "doc.go"}

// DefaultMostDocs is how many documents a question names at most: enough
// for the spec, the package's own and the readme, not the whole folder.
const DefaultMostDocs = 6

// Doc is a document a question names for the agent to read, and why it
// was picked.
type Doc struct {
	Path string
	Why  string
}

// DocSources is what the documents are picked from.
type DocSources struct {
	// Files are the repository's files, from its top.
	Files []string
	// Patterns say which files are documentation: a pattern ending in a
	// slash takes every file under that folder, from the top; others match
	// as the generated setting's do.
	Patterns []string
	// Changed are the files changed under review.
	Changed []string
	// Account is the author's account: the pull request and the commit
	// messages.
	Account string
	// Subject is the file asked about, "" for the whole review.
	Subject string
	// Most caps the documents picked; 0 picks none.
	Most int
}

// Why a document was picked, the likeliest first.
const (
	whyChanged = "changed under review"
	whyNamed   = "named by the author"
	whyBeside  = "beside the code asked about"
	whyTopic   = "on the same topic"
	whyNear    = "beside the changes"
)

// Docs picks the documents likeliest to say what is under review and why:
// those changed with it, those the author names, those beside the code
// asked about, those on its topic, then those beside the other changes.
// Each kind, nearest first, until Most are picked.
func Docs(sources DocSources) []Doc {
	if sources.Most <= 0 {
		return nil
	}
	var docs []string
	for _, file := range sources.Files {
		if isDoc(file, sources.Patterns) {
			docs = append(docs, file)
		}
	}
	if len(docs) == 0 {
		return nil
	}
	var picked []Doc
	add := func(candidates []string, why string) {
		for _, candidate := range candidates {
			if len(picked) == sources.Most {
				return
			}
			if !slices.ContainsFunc(picked, func(doc Doc) bool { return doc.Path == candidate }) {
				picked = append(picked, Doc{Path: candidate, Why: why})
			}
		}
	}

	var changed []string
	for _, file := range sources.Changed {
		if slices.Contains(docs, file) {
			changed = append(changed, file)
		}
	}
	// The one asked about first, when it is a document itself.
	slices.SortStableFunc(changed, func(first string, second string) int {
		return boolOrder(first == sources.Subject, second == sources.Subject)
	})
	add(changed, whyChanged)

	account := strings.ToLower(sources.Account)
	var named []string
	for _, doc := range docs {
		folder := strings.ToLower(path.Dir(doc))
		// A folder names a topic only below the top: docs/browse, not docs.
		if account != "" && (strings.Contains(account, strings.ToLower(doc)) || strings.Contains(folder, "/") && strings.Contains(account, folder)) {
			named = append(named, doc)
		}
	}
	add(named, whyNamed)

	if sources.Subject != "" {
		add(beside(docs, sources.Subject), whyBeside)
	}
	add(onTopic(docs, sources.Subject, sources.Account), whyTopic)
	for _, file := range sources.Changed {
		if !slices.Contains(docs, file) {
			add(beside(docs, file), whyNear)
		}
	}
	return picked
}

// isDoc says whether a file is documentation by the patterns.
func isDoc(file string, patterns []string) bool {
	for _, pattern := range patterns {
		if folder, ok := strings.CutSuffix(pattern, "/"); ok {
			if strings.HasPrefix(file, folder+"/") {
				return true
			}
			continue
		}
		if scope.Matches(pattern, file) {
			return true
		}
	}
	return false
}

// beside are the documents in a file's folder and those above it, the
// nearest first: a package's own, then its parents', the top's last. In a
// folder its readme comes first, the overview of the rest.
func beside(docs []string, file string) []string {
	var found []string
	for folder := path.Dir(file); ; folder = path.Dir(folder) {
		var here []string
		for _, doc := range docs {
			if path.Dir(doc) == folder && doc != file {
				here = append(here, doc)
			}
		}
		slices.SortFunc(here, func(first string, second string) int {
			if order := boolOrder(isReadme(first), isReadme(second)); order != 0 {
				return order
			}
			return strings.Compare(first, second)
		})
		found = append(found, here...)
		if folder == "." || folder == "/" {
			return found
		}
	}
}

// onTopic are the documents whose folders or names are words of the code
// asked about (its folders and name) or of the author's account: the
// folder browse, or a word browse, finds docs/browse/spec.md.
func onTopic(docs []string, subject string, account string) []string {
	words := map[string]bool{}
	for _, part := range strings.Split(strings.TrimSuffix(subject, path.Ext(subject)), "/") {
		addWord(words, part)
	}
	for _, word := range strings.FieldsFunc(account, func(character rune) bool {
		return !unicode.IsLetter(character) && !unicode.IsDigit(character)
	}) {
		addWord(words, word)
	}
	var found []string
	for _, doc := range docs {
		parts := strings.Split(strings.TrimSuffix(doc, path.Ext(doc)), "/")
		for _, part := range parts {
			if words[strings.ToLower(part)] && !generic[strings.ToLower(part)] {
				found = append(found, doc)
				break
			}
		}
	}
	return found
}

// isReadme says whether a document is its folder's readme.
func isReadme(doc string) bool {
	return strings.HasPrefix(strings.ToLower(path.Base(doc)), "readme")
}

// addWord keeps a word long enough to name a topic.
func addWord(words map[string]bool, word string) {
	if len([]rune(word)) >= 4 {
		words[strings.ToLower(word)] = true
	}
}

// generic are names every topic shares, which name none.
var generic = map[string]bool{
	"docs": true, "readme": true, "spec": true, "index": true, "guide": true, "notes": true,
	"changelog": true, "license": true, "contributing": true, "main": true, "test": true,
}

func boolOrder(first bool, second bool) int {
	switch {
	case first == second:
		return 0
	case first:
		return -1
	}
	return 1
}

// DocsText lists documents for a prompt, "" for none.
func DocsText(docs []Doc) string {
	if len(docs) == 0 {
		return ""
	}
	var builder strings.Builder
	builder.WriteString("The repository's documentation that may say what this is for, the likeliest first. " +
		"Before answering, read those that bear on the question, and skip those that turn out unrelated. " +
		"They say what was meant; the code says what was done: point out where the two disagree.\n")
	for _, doc := range docs {
		fmt.Fprintf(&builder, "- %s (%s)\n", doc.Path, doc.Why)
	}
	return builder.String()
}
