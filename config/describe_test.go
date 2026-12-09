package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetAndKind(t *testing.T) {
	config := Default()
	testCases := []struct {
		key   string
		kind  string
		value string
	}{
		{"fold.minimum", "int", "4"},
		{"display.layout", "string", "unified"},
		{"display.fontSize", "float", "14"},
		{"github.markViewed", "bool", "false"},
		{"ai.command", "list", "[]"},
		{"fileTypes", "map", "{}"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.key, func(t *testing.T) {
			kind, err := config.Kind(testCase.key)
			require.NoError(t, err)
			assert.Equal(t, testCase.kind, kind)
			value, err := config.Get(testCase.key)
			require.NoError(t, err)
			assert.Equal(t, testCase.value, value)
		})
	}
	_, err := config.Get("ai.explain")
	assert.Error(t, err, "a section")
	_, err = config.Get("no.such")
	assert.Error(t, err)
}

func TestWith(t *testing.T) {
	config := Default()
	testCases := []struct {
		name    string
		key     string
		text    string
		wantErr string
	}{
		{"a number", "display.tabWidth", "8", ""},
		{"not a number", "display.tabWidth", "eight", "display.tabWidth is a whole number"},
		{"out of range", "display.tabWidth", "0", "at least 1"},
		{"a choice", "display.layout", "split", ""},
		{"not a choice", "display.layout", "sideways", "display.layout"},
		{"a switch", "github.markViewed", "true", ""},
		{"text as written", "ai.explain.change", "What: and # why?", ""},
		{"a list", "generated", "[a, b]", ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			changed, err := config.With(testCase.key, testCase.text)
			if testCase.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), testCase.wantErr)
				assert.Equal(t, config, changed, "nothing changed")
				return
			}
			require.NoError(t, err)
			value, err := changed.Get(testCase.key)
			require.NoError(t, err)
			if testCase.key == "generated" {
				assert.Equal(t, `["a","b"]`, value)
			} else {
				assert.Equal(t, testCase.text, value)
			}
		})
	}
	assert.Equal(t, 4, config.Display.TabWidth, "the original stays as it was")
}

func TestComments(t *testing.T) {
	sample, err := os.ReadFile("../goreview.sample.yaml")
	require.NoError(t, err)
	comments := Comments(sample)
	assert.Equal(t, "shortest run of unchanged lines worth folding", comments["fold.minimum"])
	assert.Equal(t, "lines either side of a change outside any unit, or in a unit too long to show whole", comments["context.lines"], "lines under it joined")
	assert.Equal(t, "longest Go declaration shown whole", comments["context.go.maxLines"], "nested")
	assert.Equal(t, "what each Explain entry in the right-click menu asks", comments["ai.explain"])
	assert.NotContains(t, comments, "ai.explain.change", "a quoted value has no comment")
	assert.Contains(t, comments["display.layout"], "unified, or split")
	for _, key := range Keys() {
		if _, ok := comments[key]; !ok {
			t.Logf("no comment: %s", key)
		}
	}
}

func TestCommentsKeepExamples(t *testing.T) {
	sample := []byte(`themes: {}   # your own themes,
             # each a base. For example:
             #   dusk:
             #     base: dark   # a built-in theme
             # The colours: background
             # text
display: {}  # how it looks
`)
	comments := Comments(sample)
	assert.Equal(t, "your own themes, each a base. For example:\n  dusk:\n    base: dark   # a built-in theme\nThe colours: background text", comments["themes"])
	assert.Equal(t, "how it looks", comments["display"])
}

func TestBlock(t *testing.T) {
	config := Default()
	config.AI.Quick = []Quick{{Label: "Risks", Question: "What could break?"}}
	config.AI.Environment = map[string]string{"B": "2", "A": "1"}
	tests := []struct {
		key  string
		want string
	}{
		{"ai.command", "[]"},
		{"fileTypes", "{}"},
		{"ai.environment", "A: \"1\"\nB: \"2\""},
		{"ai.quick", "- label: Risks\n  question: What could break?"},
		{"context.lines", "6"},
	}
	for _, test := range tests {
		t.Run(test.key, func(t *testing.T) {
			block, err := config.Block(test.key)
			require.NoError(t, err)
			assert.Equal(t, test.want, block)
			_, err = config.With(test.key, block)
			assert.NoError(t, err, "reads back")
		})
	}
}

func TestWithRefusesUnknownFields(t *testing.T) {
	_, err := Default().With("ai.quick", "- label: A\n  question: B\n  wrong: C\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "wrong")
	empty, err := Default().With("ai.command", "")
	require.NoError(t, err, "empty text is an empty list")
	assert.Empty(t, empty.AI.Command)
}
