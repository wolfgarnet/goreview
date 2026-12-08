package groups

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// maxTitle cuts a title the agent made too long.
const maxTitle = 60

// answerGroup is a group as the agent writes it.
type answerGroup struct {
	Title      string        `json:"title"`
	Summary    string        `json:"summary"`
	Mechanical bool          `json:"mechanical"`
	Groups     []answerGroup `json:"groups"`
	Changes    []string      `json:"changes"`
}

// Parse reads an agent's answer to Prompt: refs are the changes it was
// given, c1 first. What is wrong is repaired where it can be and counted;
// an answer with no JSON, or that places no change it was given, fails.
func Parse(answer string, refs []Ref) (Set, error) {
	var document struct {
		Groups []answerGroup `json:"groups"`
	}
	if err := decodeAnswer(answer, "groups", &document); err != nil {
		return Set{}, err
	}
	reader := &answerReader{refs: refs, placed: make([]bool, len(refs))}
	var set Set
	for _, written := range document.Groups {
		if group := reader.group(written, 1); group != nil {
			set.Groups = append(set.Groups, group)
		}
	}
	if reader.count == 0 {
		return Set{}, errors.New("the answer groups none of the changes")
	}
	var missing []Ref
	for index, ref := range refs {
		if !reader.placed[index] {
			missing = append(missing, ref)
		}
	}
	if len(missing) > 0 {
		set.Groups = append(set.Groups, &Group{Title: UngroupedTitle, Changes: missing})
		reader.repairs.Ungrouped = len(missing)
	}
	set.Repairs = reader.repairs
	return set, nil
}

// decodeAnswer finds the JSON object with key in an agent's answer, and
// decodes it into document. The answer may say more around it, braces and
// all, so each object in it is tried in turn, rather than all from the
// first brace to the last.
func decodeAnswer(answer string, key string, document any) error {
	var first error
	decoded := false
	for start := strings.Index(answer, "{"); start >= 0; {
		var object map[string]json.RawMessage
		err := json.NewDecoder(strings.NewReader(answer[start:])).Decode(&object)
		if err == nil {
			decoded = true
			if _, ok := object[key]; ok {
				if err := json.NewDecoder(strings.NewReader(answer[start:])).Decode(document); err != nil {
					return fmt.Errorf("reading the answer: %w", err)
				}
				return nil
			}
		} else if first == nil {
			first = err
		}
		next := strings.Index(answer[start+1:], "{")
		if next < 0 {
			break
		}
		start += 1 + next
	}
	switch {
	case decoded:
		return fmt.Errorf("the answer's JSON has no %q", key)
	case first != nil:
		return fmt.Errorf("reading the answer: %w", first)
	}
	return errors.New("the answer holds no JSON")
}

type answerReader struct {
	refs    []Ref
	placed  []bool
	count   int
	repairs Repairs
}

// group turns a written group at depth into a Group, nil when nothing is
// left in it.
func (reader *answerReader) group(written answerGroup, depth int) *Group {
	group := &Group{
		Title:      cutTitle(written.Title),
		Summary:    strings.TrimSpace(written.Summary),
		Mechanical: written.Mechanical,
	}
	changes := reader.changes(written.Changes)
	if depth == MaxDepth && len(written.Groups) > 0 {
		reader.repairs.Deep++
		changes = append(changes, reader.flatten(written.Groups)...)
	} else {
		for _, child := range written.Groups {
			if made := reader.group(child, depth+1); made != nil {
				group.Groups = append(group.Groups, made)
			}
		}
	}
	switch {
	case len(group.Groups) > 0 && len(changes) > 0:
		// Its own changes become a group first in it, named after it.
		reader.repairs.Mixed++
		own := &Group{Title: group.Title, Changes: changes, Mechanical: group.Mechanical}
		group.Groups = append([]*Group{own}, group.Groups...)
	case len(group.Groups) == 0 && len(changes) == 0:
		reader.repairs.Empty++
		return nil
	default:
		group.Changes = changes
	}
	return group
}

// flatten is every change in groups nested past MaxDepth, in order.
func (reader *answerReader) flatten(written []answerGroup) []Ref {
	var changes []Ref
	for _, child := range written {
		changes = append(changes, reader.changes(child.Changes)...)
		changes = append(changes, reader.flatten(child.Groups)...)
	}
	return changes
}

// changes places the IDs written, dropping unknown ones and any already
// placed.
func (reader *answerReader) changes(written []string) []Ref {
	var changes []Ref
	for _, name := range written {
		index, ok := changeIndex(name, len(reader.refs))
		switch {
		case !ok:
			reader.repairs.Unknown++
		case reader.placed[index]:
			reader.repairs.Duplicates++
		default:
			reader.placed[index] = true
			reader.count++
			changes = append(changes, reader.refs[index])
		}
	}
	return changes
}

// changeIndex reads "c3" as index 2, when there are that many.
func changeIndex(name string, count int) (int, bool) {
	name = strings.TrimSpace(name)
	if !strings.HasPrefix(name, "c") {
		return 0, false
	}
	number, err := strconv.Atoi(name[1:])
	if err != nil || number < 1 || number > count {
		return 0, false
	}
	return number - 1, true
}

func cutTitle(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return "Untitled"
	}
	if runes := []rune(title); len(runes) > maxTitle {
		return string(runes[:maxTitle-1]) + "…"
	}
	return title
}
