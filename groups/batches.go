package groups

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/review"
)

// describeFormat is the answer asked of a batch; ParseDescriptions reads
// it.
const describeFormat = `Answer with JSON only, in this shape:
{"files": {"path/of/file.go": "One or two sentences on what its changes do."}}
Describe every file listed, by what the changes do, not by how. Do not change any files.`

// Batch is a prompt describing some of the review's files.
type Batch struct {
	Prompt string
	Paths  []string
}

// Batches asks for the review's files to be described, in prompts of at
// most request.MaxPrompt bytes each, files whole where they fit. Each
// file's changes come with their diffs, cut to request.MaxDiffLines.
func Batches(reviewed *review.Review, request Request) []Batch {
	var head strings.Builder
	head.WriteString("Describe the changes to each file below, so that they can be grouped by what they do afterwards.\n\n" + describeFormat + "\n")
	writeAccount(&head, request)
	head.WriteString("\nThe files and their changes:\n")

	var batches []Batch
	var body strings.Builder
	var paths []string
	flush := func() {
		if len(paths) > 0 {
			batches = append(batches, Batch{Prompt: head.String() + body.String(), Paths: paths})
		}
		body.Reset()
		paths = nil
	}
	for _, file := range reviewed.Files {
		if len(file.Changes) == 0 {
			continue
		}
		heading := fmt.Sprintf("\n## %s (%s)\n", file.Diff.Path(), fileStatus(file))
		var part strings.Builder
		for index, change := range file.Changes {
			part.WriteString("\n" + changeHeading(file, index, request))
			part.WriteString(changeDiff(file, change, request.MaxDiffLines))
		}
		changes := part.String()
		const cutNote = "\n… (the rest of this file's changes left out)\n"
		if room := request.MaxPrompt - head.Len() - len(heading); request.MaxPrompt > 0 && len(changes) > room {
			// Even alone it doesn't fit: its start says enough.
			changes = strings.ToValidUTF8(changes[:max(0, room-len(cutNote))], "") + cutNote
		}
		text := heading + changes
		if request.MaxPrompt > 0 && head.Len()+body.Len()+len(text) > request.MaxPrompt {
			flush()
		}
		body.WriteString(text)
		paths = append(paths, file.Diff.Path())
	}
	flush()
	return batches
}

// ParseDescriptions reads a batch's answer: what each of its files does,
// by path. Paths the batch didn't ask about are left out; an answer with
// no file described fails.
func ParseDescriptions(answer string, batch Batch) (map[string]string, error) {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		return nil, errors.New("the answer holds no JSON")
	}
	var document struct {
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal([]byte(answer[start:end+1]), &document); err != nil {
		return nil, fmt.Errorf("reading the answer: %w", err)
	}
	descriptions := map[string]string{}
	for _, path := range batch.Paths {
		if description := strings.Join(strings.Fields(document.Files[path]), " "); description != "" {
			descriptions[path] = description
		}
	}
	if len(descriptions) == 0 {
		return nil, errors.New("the answer describes none of the files")
	}
	return descriptions, nil
}

// Unplaced counts the review's changes a set's groups don't name, as
// after a push: they show under Ungrouped until grouped again.
func Unplaced(set Set, reviewed *review.Review) int {
	named := map[Ref]int{}
	var count func(groups []*Group)
	count = func(groups []*Group) {
		for _, group := range groups {
			// The agent's own Ungrouped counts: it saw those changes.
			for _, ref := range group.Changes {
				named[ref]++
			}
			count(group.Groups)
		}
	}
	count(set.Groups)
	unplaced := 0
	for _, file := range reviewed.Files {
		for _, change := range file.Changes {
			ref := Ref{Path: file.Diff.Path(), ID: change.ID}
			if named[ref] > 0 {
				named[ref]--
			} else {
				unplaced++
			}
		}
	}
	return unplaced
}
