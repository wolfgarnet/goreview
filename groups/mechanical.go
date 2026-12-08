package groups

import (
	"regexp"
	"strings"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// Mechanics tells whether a change is mechanical, without an agent: it
// only moves code, only changes whitespace, or only renames one name.
type Mechanics struct {
	// removed and added are every line the review removes and adds,
	// trimmed, for finding code moved from one place to another.
	removed map[string]int
	added   map[string]int
}

// NewMechanics reads the review's lines once, for Mechanical.
func NewMechanics(reviewed *review.Review) *Mechanics {
	mechanics := &Mechanics{removed: map[string]int{}, added: map[string]int{}}
	for _, file := range reviewed.Files {
		for _, line := range file.Diff.Lines {
			text := strings.TrimSpace(line.Text)
			switch {
			case text == "":
			case line.Kind == diff.Removed:
				mechanics.removed[text]++
			case line.Kind == diff.Added:
				mechanics.added[text]++
			}
		}
	}
	return mechanics
}

// Mechanical says whether a change is whitespace only, a rename of one name,
// or code moved: every line it adds is removed elsewhere in the review, or
// every line it removes is added elsewhere.
func (mechanics *Mechanics) Mechanical(change Change) bool {
	var removed, added []string
	for _, line := range change.File.Diff.Lines[change.File.Changes[change.Index].First : change.File.Changes[change.Index].Last+1] {
		switch line.Kind {
		case diff.Removed:
			removed = append(removed, line.Text)
		case diff.Added:
			added = append(added, line.Text)
		}
	}
	return whitespaceOnly(removed, added) || renameOnly(removed, added) ||
		mechanics.moved(added, mechanics.removed, removed) || mechanics.moved(removed, mechanics.added, added)
}

// whitespaceOnly says the lines are the same but for whitespace and how
// they break.
func whitespaceOnly(removed []string, added []string) bool {
	squeeze := func(lines []string) string { return strings.Join(strings.Fields(strings.Join(lines, " ")), "") }
	return len(removed)+len(added) > 0 && squeeze(removed) == squeeze(added)
}

// token is a name, or any other character that isn't space.
var token = regexp.MustCompile(`[\pL_][\pL\pN_]*|\S`)

// renameOnly says the lines are the same tokens but for one name, renamed
// the same way everywhere.
func renameOnly(removed []string, added []string) bool {
	before := token.FindAllString(strings.Join(removed, "\n"), -1)
	after := token.FindAllString(strings.Join(added, "\n"), -1)
	if len(before) == 0 || len(before) != len(after) {
		return false
	}
	from, to := "", ""
	for index := range before {
		if before[index] == after[index] {
			continue
		}
		if !isName(before[index]) || !isName(after[index]) {
			return false
		}
		if from == "" {
			from, to = before[index], after[index]
		} else if before[index] != from || after[index] != to {
			return false
		}
	}
	return from != ""
}

// name is a whole name.
var name = regexp.MustCompile(`^[\pL_][\pL\pN_]*$`)

func isName(text string) bool { return name.MatchString(text) }

// moved says every non-blank line of lines appears on the other side
// elsewhere in the review: in other, less own, the change's own lines on
// that side.
func (mechanics *Mechanics) moved(lines []string, other map[string]int, own []string) bool {
	available := map[string]int{}
	for _, line := range own {
		available[strings.TrimSpace(line)]--
	}
	found := 0
	for _, line := range lines {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		available[text]++
		if available[text] > other[text] {
			return false
		}
		found++
	}
	return found > 0
}
