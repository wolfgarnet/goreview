package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/scope"
)

// write puts each file (name → contents) in a fresh directory and returns
// the directory.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	directory := t.TempDir()
	for name, contents := range files {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644))
	}
	return directory
}

// own is the files as layers of the reviewer's own, none of them shared.
func own(bases ...string) []Layer {
	layers := make([]Layer, len(bases))
	for index, base := range bases {
		layers[index] = Layer{Name: "user", Base: base}
	}
	return layers
}

func TestLoadNoFilesIsTheDefault(t *testing.T) {
	directory := t.TempDir()
	config, read, err := Load(own(filepath.Join(directory, "user"), filepath.Join(directory, "repo")))
	require.NoError(t, err)
	assert.Empty(t, read.Read)
	assert.Equal(t, Default(), config)
}

func TestLoadLayers(t *testing.T) {
	directory := write(t, map[string]string{
		"user.yaml": `
context:
  lines: 10
  go:
    maxLines: 80
display:
  fontSize: 16
  layout: split
fileTypes:
  "*.data": json
  "*.txt": lines
`,
		"repo.yml": `
context:
  go:
    maxLines: 200
fileTypes:
  "*.txt": indentation
`,
	})
	config, read, err := Load(own(filepath.Join(directory, "user"), filepath.Join(directory, "repo")))
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(directory, "user.yaml"), filepath.Join(directory, "repo.yml")}, read.Read)

	assert.Equal(t, 10, config.Context.Lines, "user setting the repository leaves alone")
	assert.Equal(t, 200, config.Context.Go.MaxLines, "repository wins")
	assert.Equal(t, 16.0, config.Display.FontSize)
	assert.Equal(t, "split", config.Display.Layout)
	assert.Equal(t, 40, config.Context.JSON.MaxLines, "default where neither file says")
	assert.Equal(t, map[string]string{"*.data": "json", "*.txt": "indentation"}, config.FileTypes,
		"file types merge by pattern, the repository winning")
}

func TestLoadRefuses(t *testing.T) {
	testCases := []struct {
		name  string
		files map[string]string
	}{
		{name: "misspelt key", files: map[string]string{"repo.yaml": "context:\n  goo:\n    maxLines: 3\n"}},
		{name: "not yaml", files: map[string]string{"repo.yaml": "context: [\n"}},
		{name: "wrong type", files: map[string]string{"repo.yaml": "context:\n  lines: many\n"}},
		{name: "both extensions", files: map[string]string{"repo.yaml": "", "repo.yml": ""}},
		{name: "zero cap", files: map[string]string{"repo.yaml": "context:\n  json:\n    maxLines: 0\n"}},
		{name: "negative lines", files: map[string]string{"repo.yaml": "context:\n  lines: -1\n"}},
		{name: "tiny font", files: map[string]string{"repo.yaml": "display:\n  fontSize: 2\n"}},
		{name: "unknown layout", files: map[string]string{"repo.yaml": "display:\n  layout: sideways\n"}},
		{name: "unknown file type", files: map[string]string{"repo.yaml": "fileTypes:\n  \"*.x\": pythn\n"}},
		{name: "negative colour cap", files: map[string]string{"repo.yaml": "display:\n  colourMaxKB: -1\n"}},
		{name: "bad pattern", files: map[string]string{"repo.yaml": "fileTypes:\n  \"[\": json\n"}},
		{name: "bad generated pattern", files: map[string]string{"repo.yaml": "generated: [\"[\"]\n"}},
		{name: "empty generated pattern", files: map[string]string{"repo.yaml": "generated: [\"\"]\n"}},
		{name: "unknown agent", files: map[string]string{"repo.yaml": "ai:\n  agent: chatgpt\n"}},
		{name: "empty agent command", files: map[string]string{"repo.yaml": "ai:\n  command: [\"\"]\n"}},
		{name: "empty explain question", files: map[string]string{"repo.yaml": "ai:\n  explain:\n    change: \"\"\n"}},
		{name: "quick question without a question", files: map[string]string{"repo.yaml": "ai:\n  quick:\n    - label: Risks\n"}},
		{name: "quick question with an unknown key", files: map[string]string{"repo.yaml": "ai:\n  quick:\n    - label: Risks\n      prompt: x\n"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			directory := write(t, testCase.files)
			_, _, err := Load(own(filepath.Join(directory, "repo")))
			assert.Error(t, err)
		})
	}
}

func TestLoadAcceptsAnEmptyFile(t *testing.T) {
	directory := write(t, map[string]string{"repo.yaml": "# nothing yet\n"})
	config, read, err := Load(own(filepath.Join(directory, "repo")))
	require.NoError(t, err)
	assert.Len(t, read.Read, 1)
	assert.Equal(t, Default(), config)
}

func TestScope(t *testing.T) {
	config := Default()
	config.Context.Go.MaxLines = 99
	config.FileTypes["*.data"] = "json"
	config.FileTypes["*.mts"] = "typescript"
	config.Display.ColourMaxKB = 2
	require.NoError(t, config.validate(), "a language is a file type")

	settings := config.Scope()

	assert.Equal(t, 99, settings.GoMaxLines)
	assert.Equal(t, scope.DefaultSettings.JSONMaxLines, settings.JSONMaxLines)
	assert.Equal(t, map[string]scope.Kind{"*.data": scope.JSON, "*.mts": "typescript"}, settings.FileTypes)
	assert.Equal(t, 2048, settings.ColourMaxBytes)
}

func TestDefaultsMatchScope(t *testing.T) {
	settings := Default().Scope()
	settings.FileTypes = nil
	assert.Equal(t, scope.DefaultSettings, settings, "one set of defaults, not two drifting apart")
}

func TestLayersFindTheRepositoryRoot(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	output, err := exec.Command("git", "-C", repository, "init", "-q").CombinedOutput()
	require.NoError(t, err, string(output))
	nested := filepath.Join(repository, "a", "b")
	require.NoError(t, os.MkdirAll(nested, 0o755))

	layers, err := Layers(nested)
	require.NoError(t, err)

	root, err := filepath.EvalSymlinks(repository)
	require.NoError(t, err)
	assert.Contains(t, layers, Layer{Name: Shared, Base: filepath.Join(root, ".goreview")})
}

func TestLoadAI(t *testing.T) {
	directory := write(t, map[string]string{
		"user.yaml": "ai:\n  agent: codex\n  command: [llm, -m, big]\n",
		"repo.yaml": "ai:\n  command: [ollama, run, small]\n",
	})
	config, _, err := Load(own(filepath.Join(directory, "user"), filepath.Join(directory, "repo")))
	require.NoError(t, err)
	assert.Equal(t, "codex", config.AI.Agent)
	assert.Equal(t, []string{"ollama", "run", "small"}, config.AI.Command, "the repository's command replaces the user's whole")
}

func TestLoadQuickQuestions(t *testing.T) {
	directory := write(t, map[string]string{
		"user.yaml": "ai:\n  quick:\n    - label: Risks\n      question: What could this break?\n",
		"repo.yaml": "ai:\n  quick:\n    - label: Tests\n      question: Which tests cover this?\n",
	})
	config, _, err := Load(own(filepath.Join(directory, "user"), filepath.Join(directory, "repo")))
	require.NoError(t, err)
	assert.Equal(t, []Quick{{Label: "Tests", Question: "Which tests cover this?"}}, config.AI.Quick, "the repository's list replaces the user's whole")
}

func TestLoadExplain(t *testing.T) {
	assert.Contains(t, Default().AI.Explain.Change, "Explain what this change does", "built in")
	assert.Contains(t, Default().AI.Explain.Unit, "Explain what this code does")
	assert.NotEmpty(t, Default().AI.Explain.Identifier)
	assert.NotEmpty(t, Default().AI.Explain.Selection)

	directory := write(t, map[string]string{
		"repo.yaml": "ai:\n  explain:\n    change: |\n      Explain this change for a newcomer.\n      Mention the tests that cover it.\n",
	})
	config, _, err := Load(own(filepath.Join(directory, "repo")))
	require.NoError(t, err)
	assert.Equal(t, "Explain this change for a newcomer.\nMention the tests that cover it.\n", config.AI.Explain.Change, "several lines with |")
	assert.Equal(t, Default().AI.Explain.Unit, config.AI.Explain.Unit, "a key left out keeps its default")
}

func TestActivityPeople(t *testing.T) {
	changed, err := Default().With("activity.people", `{"Ada <ada@example.com>": [ada@home.example.com, "@ada-l"]}`)
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"Ada <ada@example.com>": {"ada@home.example.com", "@ada-l"}}, changed.Activity.People)

	changed, err = Default().With("activity.people", "Ada Lovelace:\n  - ada@example.com\n  - ada@work.example.com\n")
	require.NoError(t, err, "a name and their addresses")
	assert.Equal(t, map[string][]string{"Ada Lovelace": {"ada@example.com", "ada@work.example.com"}}, changed.Activity.People)

	_, err = Default().With("activity.people", `{"Ada": ["@ada-l"]}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "activity.people: Ada has no address; list at least one")
}

func TestActivityPeopleReplaced(t *testing.T) {
	folder := t.TempDir()
	layers := []Layer{{Name: "user", Base: filepath.Join(folder, "user")}, {Name: "private", Base: filepath.Join(folder, "private")}}
	tests := []struct {
		name    string
		private string
		want    map[string][]string
	}{
		{name: "a file without people keeps those under it", private: "fold:\n  minimum: 5\n", want: map[string][]string{"wolfgarnet": {"w@example.com"}}},
		{name: "a renamed person isn't their old self too", private: "activity:\n  people:\n    Christian:\n      - w@example.com\n", want: map[string][]string{"Christian": {"w@example.com"}}},
		{name: "none at all", private: "activity:\n  people: {}\n", want: map[string][]string{}},
	}
	require.NoError(t, os.WriteFile(layers[0].Base+".yaml", []byte("activity:\n  people:\n    wolfgarnet:\n      - w@example.com\n"), 0o644))
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(layers[1].Base+".yaml", []byte(test.private), 0o644))
			config, _, err := Load(layers)
			require.NoError(t, err)
			assert.Equal(t, test.want, config.Activity.People)
		})
	}
}
