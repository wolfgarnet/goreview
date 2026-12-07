// Package session loads a review: it runs the diff, shapes each file's
// context and applies the saved checks, the same way on the first load and on
// every reload.
package session

import (
	"fmt"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/scope"
)

// Loader knows what to load and how.
type Loader struct {
	Directory string
	Arguments []string
	// Selected, when set, are the diff arguments loaded instead of
	// Arguments: one commit of the range, picked by the reviewer.
	Selected []string
	Scope    scope.Settings
	Checks   review.Checks
	Notes    review.Notes
	// Generated are file-name patterns of files a tool makes, marked as
	// such besides those that say so themselves.
	Generated []string
}

// Summary says what a reload changed.
type Summary struct {
	Fresh int
	Gone  int
}

// String is the summary as the reviewer reads it.
func (summary Summary) String() string {
	if summary.Fresh == 0 && summary.Gone == 0 {
		return "Reloaded: nothing changed"
	}
	return fmt.Sprintf("Reloaded: %d new %s, %d gone", summary.Fresh, plural(summary.Fresh, "change", "changes"), summary.Gone)
}

func plural(count int, one string, many string) string {
	if count == 1 {
		return one
	}
	return many
}

// Load runs the diff and builds a review. With a previous review it is a
// reload: changes the previous one lacked are marked fresh, and the summary
// counts them and the changes that went away.
func (loader *Loader) Load(previous *review.Review) (*review.Review, Summary, error) {
	arguments := loader.Arguments
	if loader.Selected != nil {
		arguments = loader.Selected
	}
	if len(arguments) == 0 {
		// Plain git diff compares the working tree with the index, so staged
		// work would vanish from the review; against HEAD it shows all of it.
		arguments = []string{"HEAD"}
	}
	files, err := diff.Load(loader.Directory, arguments)
	if err != nil {
		return nil, Summary{}, err
	}
	reviewed := review.New(files)
	for _, file := range reviewed.Files {
		scope.Apply(file, loader.Scope)
	}
	markGenerated(loader.Directory, reviewed.Files, loader.Generated)
	if loader.Checks != nil {
		reviewed.UseChecks(loader.Checks)
	}
	if loader.Notes != nil {
		reviewed.UseNotes(loader.Notes)
		if ranges, ok := loader.Notes.(review.RangeNotes); ok {
			reviewed.UseRangeNotes(ranges)
		}
	}
	var summary Summary
	if previous != nil {
		summary.Fresh, summary.Gone = reviewed.Compare(previous)
	}
	return reviewed, summary, nil
}
