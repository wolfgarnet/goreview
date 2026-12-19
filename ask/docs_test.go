package ask

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

var repositoryFiles = []string{
	"README.md",
	"CHANGELOG.md",
	"browse/tree.go",
	"browse/doc.go",
	"cmd/tool/main.go",
	"cmd/tool/README.md",
	"docs/browse/spec.md",
	"docs/activity/spec.md",
	"docs/guide.txt",
	"store/store.go",
	"vendor/thing/notes.rst",
}

func paths(docs []Doc) []string {
	var found []string
	for _, doc := range docs {
		found = append(found, doc.Path+" ("+doc.Why+")")
	}
	return found
}

func TestDocs(t *testing.T) {
	tests := []struct {
		name    string
		sources DocSources
		want    []string
	}{
		{
			name:    "a change to a package: its own docs, then its topic's, the top's last",
			sources: DocSources{Changed: []string{"browse/tree.go"}, Subject: "browse/tree.go"},
			want: []string{
				"browse/doc.go (beside the code asked about)",
				"README.md (beside the code asked about)",
				"CHANGELOG.md (beside the code asked about)",
				"docs/browse/spec.md (on the same topic)",
			},
		},
		{
			name:    "a document changed with the code comes first",
			sources: DocSources{Changed: []string{"store/store.go", "docs/activity/spec.md"}, Subject: "store/store.go"},
			want: []string{
				"docs/activity/spec.md (changed under review)",
				"README.md (beside the code asked about)",
				"CHANGELOG.md (beside the code asked about)",
			},
		},
		{
			name:    "named by the author, by its path or its folder",
			sources: DocSources{Changed: []string{"store/store.go"}, Account: "Store: as docs/activity says", Most: 2},
			want:    []string{"docs/activity/spec.md (named by the author)", "README.md (beside the changes)"},
		},
		{
			name:    "a topic word in the account",
			sources: DocSources{Changed: []string{"cmd/tool/main.go"}, Account: "Activity: who did what"},
			want: []string{
				"docs/activity/spec.md (on the same topic)",
				"cmd/tool/README.md (beside the changes)",
				"README.md (beside the changes)",
				"CHANGELOG.md (beside the changes)",
			},
		},
		{
			name:    "none asked for",
			sources: DocSources{Changed: []string{"browse/tree.go"}, Most: -1},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sources := test.sources
			sources.Files = repositoryFiles
			sources.Patterns = DefaultDocPatterns
			switch sources.Most {
			case 0:
				sources.Most = DefaultMostDocs
			case -1:
				sources.Most = 0
			}
			assert.Equal(t, test.want, paths(Docs(sources)))
		})
	}
}

func TestIsDoc(t *testing.T) {
	for file, want := range map[string]bool{
		"README.md":          true,
		"deep/down/notes.md": true,
		"docs/guide.txt":     true,
		"pkg/docs/guide.txt": false,
		"browse/doc.go":      true,
		"browse/tree.go":     false,
	} {
		assert.Equal(t, want, isDoc(file, DefaultDocPatterns), file)
	}
}

func TestDocsInPrompt(t *testing.T) {
	prompt := FirstPrompt(Context{Change: "a change\n", Docs: []Doc{{Path: "docs/browse/spec.md", Why: whyChanged}}}, "Why?")
	assert.Contains(t, prompt, "Before answering, read those that bear on the question")
	assert.Contains(t, prompt, "- docs/browse/spec.md (changed under review)\n")
	assert.NotContains(t, FirstPrompt(Context{Change: "a change\n"}, "Why?"), "documentation", "none, no word of it")
}
