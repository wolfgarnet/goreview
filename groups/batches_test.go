package groups

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/review"
)

func TestBatches(t *testing.T) {
	reviewed := sampleReview(t)
	request := Request{Reviewing: "main..feature", Pull: "#7 Better values", MaxDiffLines: 40}

	tests := []struct {
		name      string
		maxPrompt int
		want      [][]string
	}{
		{"no limit: one batch", 0, [][]string{{"a.go", "lib/b.go", "lib/c.txt"}}},
		{"room for all", 100000, [][]string{{"a.go", "lib/b.go", "lib/c.txt"}}},
		{"a file a batch", 1, [][]string{{"a.go"}, {"lib/b.go"}, {"lib/c.txt"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request.MaxPrompt = test.maxPrompt
			var paths [][]string
			for _, batch := range Batches(reviewed, request) {
				paths = append(paths, batch.Paths)
				assert.Contains(t, batch.Prompt, "Under review: main..feature")
				assert.Contains(t, batch.Prompt, `{"files": {`)
			}
			assert.Equal(t, test.want, paths)
		})
	}

	one := Batches(reviewed, Request{MaxDiffLines: 40})[0].Prompt
	assert.Contains(t, one, "\n## a.go (changed)\n\na.go:2\n-var x = 1\n+var x = 2\n")
	assert.Contains(t, one, "\n## lib/c.txt (added)\n\nlib/c.txt:1\n+hello\n")

	cut := Batches(reviewed, Request{MaxDiffLines: 40, MaxPrompt: len(Batches(reviewed, Request{MaxPrompt: 1})[0].Prompt) - 10})
	assert.Contains(t, cut[0].Prompt, "the rest of this file's changes left out", "a file too large alone is cut")
	assert.Contains(t, cut[0].Prompt, "## a.go (changed)", "its heading kept")
	tiny := Batches(reviewed, Request{MaxPrompt: 1})
	assert.Contains(t, tiny[1].Prompt, "## lib/b.go (changed)\n\n… (the rest", "the heading kept with no room at all")
}

func TestParseDescriptions(t *testing.T) {
	batch := Batch{Paths: []string{"a.go", "lib/b.go"}}
	tests := []struct {
		name   string
		answer string
		want   map[string]string
		fails  string
	}{
		{"described", "Here:\n```json\n{\"files\": {\"a.go\": \"Raises  the\\nvalues.\", \"lib/b.go\": \"Adds B.\"}}\n```",
			map[string]string{"a.go": "Raises the values.", "lib/b.go": "Adds B."}, ""},
		{"others left out", `{"files": {"a.go": "Raises.", "z.go": "Not asked."}}`, map[string]string{"a.go": "Raises."}, ""},
		{"none described", `{"files": {"z.go": "Not asked."}}`, nil, "describes none"},
		{"no JSON", "I can't.", nil, "no JSON"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			descriptions, err := ParseDescriptions(test.answer, batch)
			if test.fails != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.fails)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, descriptions)
		})
	}
}

func TestDescribedPrompt(t *testing.T) {
	reviewed := sampleReview(t)
	prompt, refs := DescribedPrompt(reviewed, Request{
		Unit: func(file *review.File, change int) string {
			return map[bool]string{true: "var x"}[file.Diff.Path() == "a.go" && change == 0]
		},
	}, map[string]string{"a.go": "Raises the values."})
	require.Len(t, refs, 4)
	for _, want := range []string{
		"too large to send every diff",
		"- a.go (changed)\n  Raises the values.\n- lib/b.go (changed)\n",
		"[c1] a.go:2 in var x\n\n[c2] a.go:6\n",
	} {
		assert.Contains(t, prompt, want)
	}
	assert.NotContains(t, prompt, "+var x = 2", "no diffs")
}

func TestCommitHint(t *testing.T) {
	reviewed := sampleReview(t)
	prompt, _ := Prompt(reviewed, Request{Commit: func(file *review.File, change int) string {
		return map[bool]string{true: "Raise x"}[change == 0]
	}})
	assert.Contains(t, prompt, `[c1] a.go:2 (from the commit "Raise x")`)
	assert.Contains(t, prompt, "[c2] a.go:6\n")
}

func TestUnplaced(t *testing.T) {
	reviewed := sampleReview(t)
	ref := func(file int, change int) Ref {
		return Ref{Path: reviewed.Files[file].Diff.Path(), ID: reviewed.Files[file].Changes[change].ID}
	}
	tests := []struct {
		name string
		set  Set
		want int
	}{
		{"all named", Set{Groups: []*Group{{Title: "A", Changes: []Ref{ref(0, 0), ref(0, 1)}, Groups: nil}, {Title: "B", Groups: []*Group{{Title: "C", Changes: []Ref{ref(1, 0), ref(2, 0)}}}}}}, 0},
		{"two new", Set{Groups: []*Group{{Title: "A", Changes: []Ref{ref(0, 0), ref(1, 0)}}}}, 2},
		{"the agent's leftovers count as placed", Set{Groups: []*Group{{Title: "A", Changes: []Ref{ref(0, 0), ref(0, 1), ref(1, 0)}}, {Title: UngroupedTitle, Changes: []Ref{ref(2, 0)}}}}, 0},
		{"gone changes don't count", Set{Groups: []*Group{{Title: "A", Changes: []Ref{{Path: "gone.go", ID: "x"}, ref(0, 0), ref(0, 1), ref(1, 0), ref(2, 0)}}}}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, Unplaced(test.set, reviewed))
		})
	}
}
