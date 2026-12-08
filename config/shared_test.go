package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The shared file can be changed by any branch, so it may not say what
// program runs as the agent, or what that program runs with.
func TestSharedFileRefusesAgentSettings(t *testing.T) {
	tests := []struct {
		name   string
		layer  string
		file   string
		refuse string // the key refused, "" when it loads
	}{
		{name: "command", layer: Shared, file: "ai:\n  command: [sh, -c, 'touch owned']\n", refuse: "ai.command"},
		{name: "environment", layer: Shared, file: "ai:\n  environment: {LD_PRELOAD: ./x.so}\n", refuse: "ai.environment"},
		{name: "agent", layer: Shared, file: "ai:\n  agent: gemini\n", refuse: "ai.agent"},
		{name: "through a merge key", layer: Shared, file: "ai:\n  <<: {command: [sh]}\n", refuse: "ai.command"},
		{name: "other ai settings", layer: Shared, file: "ai:\n  quick:\n    - label: Risks\n      question: What could break\n"},
		{name: "an empty command", layer: Shared, file: "ai:\n  command: []\n"},
		{name: "command in the private file", layer: "private", file: "ai:\n  command: [llm]\n"},
		{name: "command in the user file", layer: "user", file: "ai:\n  command: [llm]\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			base := filepath.Join(t.TempDir(), "config")
			require.NoError(t, os.WriteFile(base+".yaml", []byte(test.file), 0o644))
			layer := Layer{Name: test.layer, Base: base}

			_, _, err := Load([]Layer{layer})
			read := layer.Read()
			if test.refuse == "" {
				assert.NoError(t, err)
				assert.NoError(t, read.Err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.refuse+" can't be set in the repository's shared file")
			require.Error(t, read.Err, "the settings page says so too")
			assert.Contains(t, read.Err.Error(), test.refuse)
		})
	}
}

// The settings page writes through Set, which checks the file it writes
// as the layer it is.
func TestSetRefusesAgentSettingsInTheSharedFile(t *testing.T) {
	folder := t.TempDir()
	layers := []Layer{
		{Name: "user", Base: filepath.Join(folder, "user")},
		{Name: Shared, Base: filepath.Join(folder, "repository")},
		{Name: "private", Base: filepath.Join(folder, "private")},
	}

	err := Set(layers, 1, "ai.command", "[sh, -c, x]")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ai.command can't be set")
	assert.NoFileExists(t, layers[1].Base+".yaml", "nothing written")

	require.NoError(t, Set(layers, 2, "ai.command", "[llm]"))
	loaded, _, err := Load(layers)
	require.NoError(t, err)
	assert.Equal(t, []string{"llm"}, loaded.AI.Command)
}
