package groups

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An agent's answer may say more around its JSON, braces and all: the
// object with the key is the one read.
func TestDecodeAnswer(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		want   []string
		fails  string
	}{
		{name: "the JSON alone", answer: `{"files": {"a.go": "x"}}`, want: []string{"a.go"}},
		{name: "in a fence", answer: "Here:\n```json\n{\"files\": {\"a.go\": \"x\"}}\n```\n", want: []string{"a.go"}},
		{name: "braces before", answer: "It uses map{string} and {x}.\n{\"files\": {\"a.go\": \"x\"}}", want: []string{"a.go"}},
		{name: "braces after", answer: "{\"files\": {\"a.go\": \"x\"}}\nNote: see {b.go}.", want: []string{"a.go"}},
		{name: "another object first", answer: `{"note": "hi"} {"files": {"b.go": "y"}}`, want: []string{"b.go"}},
		{name: "no JSON", answer: "I could not do it.", fails: "the answer holds no JSON"},
		{name: "JSON without the key", answer: `{"groups": []}`, fails: `the answer's JSON has no "files"`},
		{name: "broken JSON", answer: `{"files": {"a.go": }`, fails: "reading the answer"},
		{name: "the key's value is wrong", answer: `{"files": ["a.go"]}`, fails: "reading the answer"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var document struct {
				Files map[string]string `json:"files"`
			}
			err := decodeAnswer(test.answer, "files", &document)
			if test.fails != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.fails)
				return
			}
			require.NoError(t, err)
			var paths []string
			for path := range document.Files {
				paths = append(paths, path)
			}
			assert.Equal(t, test.want, paths)
		})
	}
}
