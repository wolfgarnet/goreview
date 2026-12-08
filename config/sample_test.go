package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/wolfgarnet/goreview/themes"
)

const sample = "../goreview.sample"

// The sample lists every setting with its default, so it must load and
// equal the defaults: a setting changed without the sample fails here.
func TestSampleIsTheDefaults(t *testing.T) {
	loaded, used, err := Load([]string{sample})
	require.NoError(t, err)
	require.Len(t, used, 1, "the sample was read")
	// An empty list in the sample is no list in the defaults.
	if len(loaded.AI.Command) == 0 {
		loaded.AI.Command = nil
	}
	if len(loaded.AI.Quick) == 0 {
		loaded.AI.Quick = nil
	}
	if len(loaded.Generated) == 0 {
		loaded.Generated = nil
	}
	assert.Equal(t, Default(), loaded)
}

// Every setting is in the sample: a setting added without it fails here.
func TestSampleHasEverySetting(t *testing.T) {
	content, err := os.ReadFile(filepath.FromSlash(sample + ".yaml"))
	require.NoError(t, err)
	var written map[string]any
	require.NoError(t, yaml.Unmarshal(content, &written))

	for _, key := range Keys() {
		t.Run(key, func(t *testing.T) {
			var node any = written
			for _, part := range strings.Split(key, ".") {
				mapping, isMapping := node.(map[string]any)
				require.True(t, isMapping, "%s is not a section in the sample", key)
				value, found := mapping[part]
				require.True(t, found, "%s is missing from goreview.sample.yaml", key)
				node = value
			}
		})
	}
}

// The sample names every colour a theme can change, as an error about a
// misspelt one sends the reviewer there.
func TestSampleNamesEveryColour(t *testing.T) {
	content, err := os.ReadFile(filepath.FromSlash(sample + ".yaml"))
	require.NoError(t, err)
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(string(content), func(character rune) bool {
		return strings.ContainsRune(" \n#:;,", character)
	}) {
		words[word] = true
	}
	for _, name := range themes.ColourNames() {
		assert.True(t, words[strings.TrimPrefix(name, "syntax.")], "%s is missing from the sample's list of colours", name)
	}
}
