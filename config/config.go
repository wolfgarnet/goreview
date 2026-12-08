// Package config reads the optional configuration files: one per user, one
// per reviewed repository shared with its team, and one per repository for
// its reviewer alone. All are YAML and may be missing; a setting in a later
// file wins over an earlier one, which wins over the built-in default.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wolfgarnet/goreview/groups"
	"github.com/wolfgarnet/goreview/scope"
)

// Config is every setting. Field comments say what each does; the YAML keys
// are the ones written in a file.
type Config struct {
	Fold struct {
		// Minimum is the shortest run of unchanged lines worth folding.
		Minimum int `yaml:"minimum"`
	} `yaml:"fold"`

	Context struct {
		// Lines stay either side of a change outside any code unit, or in a
		// unit too long to show whole.
		Lines int `yaml:"lines"`
		// Always stay either side of every change, even inside a unit.
		Always int `yaml:"always"`
		Go     struct {
			// MaxLines caps a Go declaration shown whole.
			MaxLines int `yaml:"maxLines"`
		} `yaml:"go"`
		JSON struct {
			// MaxLines caps the JSON object or array shown around a change.
			MaxLines int `yaml:"maxLines"`
		} `yaml:"json"`
		Indentation struct {
			// MaxLines caps an indentation block shown whole.
			MaxLines int `yaml:"maxLines"`
		} `yaml:"indentation"`
	} `yaml:"context"`

	Display struct {
		TabWidth int     `yaml:"tabWidth"`
		FontSize float64 `yaml:"fontSize"`
		// Layout is how a file starts out: unified, or split side by side.
		Layout string `yaml:"layout"`
		// Theme colours the window: dark, light or retro.
		Theme string `yaml:"theme"`
	} `yaml:"display"`

	AI struct {
		// Agent names the built-in agent to ask: claude, codex or gemini.
		// Empty picks the first of them found on PATH.
		Agent string `yaml:"agent"`
		// Command runs any other agent: the program and its arguments. It
		// gets the prompt on standard input and prints the answer; it wins
		// over Agent.
		Command []string `yaml:"command"`
		// Environment are variables set for the agent, such as
		// CLAUDE_CONFIG_DIR to pick the account it signs in with.
		Environment map[string]string `yaml:"environment"`
		// Quick are questions asked in one click from the context menu,
		// besides the built-in Explain.
		Quick []Quick `yaml:"quick"`
		// Explain is what the context menu's Explain entries ask.
		Explain Explain `yaml:"explain"`
		// Groups is how changes are grouped by what they do.
		Groups struct {
			// Prompt says how to group; the answer's format is fixed.
			Prompt string `yaml:"prompt"`
			// MaxDiffLines is how much of each change's diff is sent.
			MaxDiffLines int `yaml:"maxDiffLines"`
			// MaxPrompt is the longest prompt sent, in bytes; a larger
			// review is described file by file in batches first.
			MaxPrompt int `yaml:"maxPrompt"`
			// ByCommit tells the agent which commit each change came from.
			ByCommit bool `yaml:"byCommit"`
		} `yaml:"groups"`
	} `yaml:"ai"`

	GitHub struct {
		// Detect looks up the pull request of the branch reviewed with plain
		// goreview, to show its header, threads and checks.
		Detect bool `yaml:"detect"`
		// MarkViewed marks a file viewed on GitHub when every change in it
		// is checked, and unmarks it when one is unchecked.
		MarkViewed bool `yaml:"markViewed"`
	} `yaml:"github"`

	// Generated are file-name patterns of files a tool makes, marked as
	// generated besides those that say so in their first lines or in
	// .gitattributes (linguist-generated).
	Generated []string `yaml:"generated"`

	// FileTypes maps a file-name pattern to how its code units are found:
	// go, json, indentation or lines. A pattern with a slash matches the
	// path from the repository root, otherwise just the file name.
	FileTypes map[string]string `yaml:"fileTypes"`
}

// Explain is what the context menu's Explain entries ask, so the wording
// can be changed while the entry's label stays short.
type Explain struct {
	// Change is asked by Explain this change.
	Change string `yaml:"change"`
	// Unit is asked by Explain on a function, type or block.
	Unit string `yaml:"unit"`
	// Identifier is asked by Explain on a name, such as a function called.
	Identifier string `yaml:"identifier"`
	// Selection is asked by Explain the selection.
	Selection string `yaml:"selection"`
	// Thread is asked by Explain this thread, on a review thread.
	Thread string `yaml:"thread"`
	// Group is asked by Explain this group, on a group of changes.
	Group string `yaml:"group"`
}

// Quick is a question asked from the context menu: Label is the entry,
// Question what is asked.
type Quick struct {
	Label    string `yaml:"label"`
	Question string `yaml:"question"`
}

// Themes are the values display.theme takes. The view holds the colours;
// a test keeps the two lists the same.
var Themes = []string{"dark", "light", "retro"}

// Default is the configuration with no files.
func Default() Config {
	var config Config
	config.Fold.Minimum = 4
	config.Context.Lines = scope.DefaultSettings.Lines
	config.Context.Always = scope.DefaultSettings.Always
	config.Context.Go.MaxLines = scope.DefaultSettings.GoMaxLines
	config.Context.JSON.MaxLines = scope.DefaultSettings.JSONMaxLines
	config.Context.Indentation.MaxLines = scope.DefaultSettings.IndentationMaxLines
	config.Display.TabWidth = scope.DefaultSettings.TabWidth
	config.Display.FontSize = 14
	config.Display.Layout = "unified"
	config.Display.Theme = "dark"
	config.AI.Explain.Change = "Explain what this change does and why it might have been made. Point out anything that looks wrong."
	config.AI.Explain.Unit = "Explain what this code does: its purpose, how it works, and what uses it. Point out anything surprising."
	config.AI.Explain.Identifier = "Explain what this is and does, and what it does where it is used here."
	config.AI.Explain.Selection = "Explain what the selected code does, in the context of the code around it."
	config.AI.Explain.Group = "Explain what this group of changes does as a whole and how its changes fit together. Say whether the summary matches the code, and point out anything that looks wrong or missing."
	config.AI.Explain.Thread = "Explain this review thread: what the reviewers ask or point out, whether the code addresses it, and what a good reply or fix would be."
	config.AI.Groups.Prompt = groups.DefaultInstructions
	config.AI.Groups.MaxDiffLines = groups.DefaultMaxDiffLines
	config.AI.Groups.MaxPrompt = groups.DefaultMaxPrompt
	config.FileTypes = map[string]string{}
	config.AI.Environment = map[string]string{}
	return config
}

// Scope is the context settings the configuration describes.
func (config Config) Scope() scope.Settings {
	settings := scope.Settings{
		Lines:               config.Context.Lines,
		Always:              config.Context.Always,
		GoMaxLines:          config.Context.Go.MaxLines,
		JSONMaxLines:        config.Context.JSON.MaxLines,
		IndentationMaxLines: config.Context.Indentation.MaxLines,
		TabWidth:            config.Display.TabWidth,
		FileTypes:           map[string]scope.Kind{},
	}
	for pattern, kind := range config.FileTypes {
		settings.FileTypes[pattern] = scope.Kind(kind)
	}
	return settings
}

// Files lists the configuration files that apply to the repository at
// directory, lowest precedence first, without extensions. None need exist.
func Files(directory string) ([]string, error) {
	layers, err := Layers(directory)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, layer := range layers {
		files = append(files, layer.Base)
	}
	return files, nil
}

// Load reads the files in order over the defaults. Each name is given
// without its extension; name.yaml and name.yml are both looked for, and
// having both is an error, since only one could win.
func Load(names []string) (Config, []string, error) {
	config := Default()
	var read []string
	for _, name := range names {
		file, err := pick(name)
		if err != nil {
			return Config{}, nil, err
		}
		if file == "" {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return Config{}, nil, fmt.Errorf("reading %s: %w", file, err)
		}
		if err := decode(data, &config); err != nil {
			return Config{}, nil, fmt.Errorf("%s: %w", file, err)
		}
		read = append(read, file)
	}
	if err := config.validate(); err != nil {
		return Config{}, nil, fmt.Errorf("configuration (%s): %w", strings.Join(read, ", "), err)
	}
	return config, read, nil
}

// pick is the existing file for a name, or "" when there is none.
func pick(name string) (string, error) {
	var found []string
	for _, extension := range []string{".yaml", ".yml"} {
		if _, err := os.Stat(name + extension); err == nil {
			found = append(found, name+extension)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("reading %s: %w", name+extension, err)
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("both %s and %s exist; keep one", found[0], found[1])
}

// decode lays a file over config: keys it sets replace what is there, keys
// it leaves out keep their value. A key the configuration does not have is an
// error, so a misspelt setting is never silently ignored.
func decode(data []byte, config *Config) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(config); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func (config Config) validate() error {
	positive := []struct {
		key   string
		value int
	}{
		{"context.go.maxLines", config.Context.Go.MaxLines},
		{"context.json.maxLines", config.Context.JSON.MaxLines},
		{"context.indentation.maxLines", config.Context.Indentation.MaxLines},
		{"display.tabWidth", config.Display.TabWidth},
		{"ai.groups.maxDiffLines", config.AI.Groups.MaxDiffLines},
		{"ai.groups.maxPrompt", config.AI.Groups.MaxPrompt},
	}
	for _, setting := range positive {
		if setting.value < 1 {
			return fmt.Errorf("%s is %d; it must be at least 1", setting.key, setting.value)
		}
	}
	notNegative := []struct {
		key   string
		value int
	}{
		{"fold.minimum", config.Fold.Minimum},
		{"context.lines", config.Context.Lines},
		{"context.always", config.Context.Always},
	}
	for _, setting := range notNegative {
		if setting.value < 0 {
			return fmt.Errorf("%s is %d; it cannot be negative", setting.key, setting.value)
		}
	}
	if config.AI.Agent != "" && !slices.Contains([]string{"claude", "codex", "gemini"}, config.AI.Agent) {
		return fmt.Errorf("ai.agent is %q; use claude, codex or gemini, or set ai.command", config.AI.Agent)
	}
	if len(config.AI.Command) > 0 && config.AI.Command[0] == "" {
		return errors.New("ai.command starts with an empty program name")
	}
	for key, question := range map[string]string{
		"change":     config.AI.Explain.Change,
		"unit":       config.AI.Explain.Unit,
		"identifier": config.AI.Explain.Identifier,
		"selection":  config.AI.Explain.Selection,
		"thread":     config.AI.Explain.Thread,
		"group":      config.AI.Explain.Group,
	} {
		if strings.TrimSpace(question) == "" {
			return fmt.Errorf("ai.explain.%s is empty; leave it out for the built-in question", key)
		}
	}
	for index, quick := range config.AI.Quick {
		if strings.TrimSpace(quick.Label) == "" || strings.TrimSpace(quick.Question) == "" {
			return fmt.Errorf("ai.quick entry %d needs both a label and a question", index+1)
		}
	}
	if config.Display.FontSize < 6 {
		return fmt.Errorf("display.fontSize is %g; it must be at least 6", config.Display.FontSize)
	}
	if !slices.Contains([]string{"unified", "split"}, config.Display.Layout) {
		return fmt.Errorf("display.layout is %q; use unified or split", config.Display.Layout)
	}
	if !slices.Contains(Themes, config.Display.Theme) {
		return fmt.Errorf("display.theme is %q; use %s", config.Display.Theme, strings.Join(Themes[:len(Themes)-1], ", ")+" or "+Themes[len(Themes)-1])
	}
	for _, pattern := range config.Generated {
		if _, err := path.Match(pattern, ""); err != nil || pattern == "" {
			return fmt.Errorf("generated: %q is not a valid pattern", pattern)
		}
	}
	for pattern, kind := range config.FileTypes {
		if _, err := path.Match(pattern, ""); err != nil {
			return fmt.Errorf("fileTypes: %q is not a valid pattern", pattern)
		}
		if !slices.Contains(scope.Kinds, scope.Kind(kind)) {
			return fmt.Errorf("fileTypes: %q maps to %q; use one of go, json, indentation, lines", pattern, kind)
		}
	}
	return nil
}
