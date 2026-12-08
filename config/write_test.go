package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetAndRemove(t *testing.T) {
	tests := []struct {
		name   string
		before string // "" for no file
		change func(layers []Layer) error
		after  string
		fails  string
	}{
		{
			name:   "a new file",
			change: func(layers []Layer) error { return Set(layers, 1, "context.lines", "8") },
			after:  "# " + newFileComment + "\n\ncontext:\n  lines: 8\n",
		},
		{
			name:   "a value replaced, comments and order kept",
			before: "# mine\ndisplay:\n  layout: split # side by side\ncontext:\n  lines: 6 # more\n",
			change: func(layers []Layer) error { return Set(layers, 1, "context.lines", "9") },
			after:  "# mine\ndisplay:\n  layout: split # side by side\ncontext:\n  lines: 9 # more\n",
		},
		{
			name:   "a key added to its section",
			before: "context:\n  lines: 6\n",
			change: func(layers []Layer) error { return Set(layers, 1, "context.always", "3") },
			after:  "context:\n  lines: 6\n  always: 3\n",
		},
		{
			name:   "an empty section filled",
			before: "context:\n",
			change: func(layers []Layer) error { return Set(layers, 1, "context.lines", "3") },
			after:  "context:\n  lines: 3\n",
		},
		{
			name:   "text quoted as needed",
			before: "",
			change: func(layers []Layer) error { return Set(layers, 1, "ai.agent", "") },
			after:  "# " + newFileComment + "\n\nai:\n  agent: \"\"\n",
		},
		{
			name:   "removed, its empty section too",
			before: "display:\n  layout: split\ncontext:\n  lines: 6\n",
			change: func(layers []Layer) error { return Remove(layers, 1, "context.lines") },
			after:  "display:\n  layout: split\n",
		},
		{
			name:   "removing what isn't there",
			before: "display:\n  layout: split\n",
			change: func(layers []Layer) error { return Remove(layers, 1, "context.lines") },
			after:  "display:\n  layout: split\n",
		},
		{
			name:   "a wrong value writes nothing",
			before: "context:\n  lines: 6\n",
			change: func(layers []Layer) error { return Set(layers, 1, "context.lines", "many") },
			after:  "context:\n  lines: 6\n",
			fails:  "whole number",
		},
		{
			name:   "invalid with the other files writes nothing",
			before: "context:\n  lines: 6\n",
			change: func(layers []Layer) error { return Set(layers, 1, "display.layout", "sideways") },
			after:  "context:\n  lines: 6\n",
			fails:  "layout",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			layers := []Layer{
				{Name: "user", Base: filepath.Join(directory, "user", "config")},
				{Name: "private", Base: filepath.Join(directory, "git", "goreview", "config")},
			}
			file := layers[1].Base + ".yaml"
			if test.before != "" {
				require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
				require.NoError(t, os.WriteFile(file, []byte(test.before), 0o644))
			}
			err := test.change(layers)
			if test.fails != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.fails)
			} else {
				require.NoError(t, err)
			}
			data, err := os.ReadFile(file)
			if test.before == "" && test.fails != "" {
				assert.True(t, os.IsNotExist(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.after, string(data))
		})
	}
}

func TestSetKeepsTheYmlFile(t *testing.T) {
	directory := t.TempDir()
	layers := []Layer{{Name: "repository", Base: filepath.Join(directory, ".goreview")}}
	require.NoError(t, os.WriteFile(layers[0].Base+".yml", []byte("context:\n  lines: 6\n"), 0o644))
	require.NoError(t, Set(layers, 0, "context.lines", "7"))
	data, err := os.ReadFile(layers[0].Base + ".yml")
	require.NoError(t, err)
	assert.Equal(t, "context:\n  lines: 7\n", string(data))
	assert.NoFileExists(t, layers[0].Base+".yaml")
}

func TestSetChecksWithEveryFile(t *testing.T) {
	folder := t.TempDir()
	layers := []Layer{{Name: "user", Base: filepath.Join(folder, "user")}, {Name: "private", Base: filepath.Join(folder, "private")}}
	require.NoError(t, os.WriteFile(layers[0].Base+".yaml", []byte("themes:\n  dusk: {base: light}\n"), 0o644))

	require.NoError(t, Set(layers, 1, "display.theme", "dusk"), "a theme another file defines")
	assert.Contains(t, readFile(t, layers[1].Base+".yaml"), "theme: dusk")

	assert.ErrorContains(t, Set(layers, 1, "display.theme", "dawn"), `display.theme is "dawn"; use dark, light, retro, salary or dusk`)
	assert.ErrorContains(t, Set(layers, 1, "display.tabWidth", "0"), "display.tabWidth is 0", "out of range, as before")
	assert.ErrorContains(t, Set(layers, 1, "display.tabWidth", "wide"), "a whole number", "the wrong type, as before")
	assert.NotContains(t, readFile(t, layers[1].Base+".yaml"), "dawn", "nothing written when refused")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}
