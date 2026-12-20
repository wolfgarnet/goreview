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
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wolfgarnet/pixframe/look"

	"github.com/wolfgarnet/goreview/activity"
	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/groups"
	"github.com/wolfgarnet/goreview/scope"
	"github.com/wolfgarnet/goreview/themes"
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
		Brackets struct {
			// MaxLines caps a TypeScript, JavaScript or CSS unit shown
			// around a change.
			MaxLines int `yaml:"maxLines"`
		} `yaml:"brackets"`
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
		// Theme colours the window: dark, light, retro, salary, or one of Themes.
		Theme string `yaml:"theme"`
		// ColourMaxKB is the size, in kilobytes, over which a file is shown
		// without colours; 0 colours none.
		ColourMaxKB int `yaml:"colourMaxKB"`
		// Effects draws themes' effects, as Retro's scanlines; false
		// turns every one off.
		Effects bool `yaml:"effects"`
		// FilesByPackage lists the files under their packages: a heading
		// per folder.
		FilesByPackage bool `yaml:"filesByPackage"`
	} `yaml:"display"`

	// Themes are the reviewer's own themes by name.
	Themes map[string]Theme `yaml:"themes"`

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
		// Docs are the repository's documents named with each question,
		// for the agent to read first.
		Docs struct {
			// Patterns say which files are documentation: "docs/" takes a
			// folder from the top, others match as Generated does.
			Patterns []string `yaml:"patterns"`
			// Most is how many are named at most; 0 names none.
			Most int `yaml:"most"`
		} `yaml:"docs"`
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

	Activity struct {
		// People make one person of several in the activity, after
		// .mailmap: by name, the addresses that are theirs, the first
		// shown, and other names and GitHub logins ("@login") too.
		People map[string][]string `yaml:"people"`
		// ByAddress makes one person of the names one address goes by,
		// named as in their newest commit.
		ByAddress bool `yaml:"byAddress"`
	} `yaml:"activity"`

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
	// .gitattributes (linguist-generated), and lock files.
	Generated []string `yaml:"generated"`

	// FileTypes maps a file-name pattern to how its code units are found,
	// go, json, indentation or lines, or to a language, which sets its
	// colours and its units: typescript, yaml, bash. A pattern with a slash
	// matches the path from the repository root, otherwise just the file
	// name; a bare extension, .pxlvl, is *.pxlvl.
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
	// Mechanics is asked by Explain the selection's mechanics: how the
	// selected code works inside its function, apart from the product.
	Mechanics string `yaml:"mechanics"`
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

// Theme is one of the reviewer's own themes: another theme, Base, with
// some colours changed, by their names in themes.ColourNames. Colours and
// palette entries are expressions, as themes.Source says.
type Theme struct {
	// Base is the theme it starts from, built-in or another of the
	// reviewer's own; dark when left out.
	Base    string         `yaml:"base,omitempty" json:"base,omitempty"`
	Palette map[string]any `yaml:"palette,omitempty" json:"palette,omitempty"`
	Colours map[string]any `yaml:"colours,omitempty" json:"colours,omitempty"`
	// Fade is how far checked code fades, as "45%"; the base's when "".
	Fade string `yaml:"fade,omitempty" json:"fade,omitempty"`
	// Styles draw kinds of code bold or italic, by their colours' names.
	Styles map[string]any `yaml:"styles,omitempty" json:"styles,omitempty"`
	// Effect is a finish over the window; the base's when left out.
	Effect *Effect `yaml:"effect,omitempty" json:"effect,omitempty"`
}

// Effect is a theme's effect as the file writes it: a name from
// look.EffectNames or none, a strength as "30%", a tint as a colour.
type Effect struct {
	Name     string `yaml:"name,omitempty" json:"name,omitempty"`
	Strength string `yaml:"strength,omitempty" json:"strength,omitempty"`
	Tint     any    `yaml:"tint,omitempty" json:"tint,omitempty"`
}

// ThemeNames are the themes display.theme takes: the built-in ones, then
// the reviewer's own, by name.
func (config Config) ThemeNames() []string {
	names := slices.Clone(themes.Names)
	for _, name := range slices.Sorted(maps.Keys(config.Themes)) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// Theme is the theme display.theme picks, made from its base when it is
// one of the reviewer's own.
func (config Config) Theme() (themes.Theme, error) {
	name := config.Display.Theme
	if theme, ok := themes.Builtin[name]; ok {
		return theme, nil
	}
	if _, ok := config.Themes[name]; !ok {
		return themes.Theme{}, fmt.Errorf("display.theme is %q; use %s", name, orList(config.ThemeNames()))
	}
	return config.makeTheme(name, nil)
}

// ThemeNamed is a theme by name, built-in or one of the reviewer's own.
func (config Config) ThemeNamed(name string) (themes.Theme, error) {
	if theme, ok := themes.Builtin[name]; ok {
		return theme, nil
	}
	if _, ok := config.Themes[name]; !ok {
		return themes.Theme{}, fmt.Errorf("there is no theme %q", name)
	}
	return config.makeTheme(name, nil)
}

// makeTheme is one of the reviewer's own themes, made from its base and
// source. made are the themes being made, those built on it, to refuse a
// loop of bases.
func (config Config) makeTheme(name string, made []string) (themes.Theme, error) {
	own := config.Themes[name]
	made = append(made, name)
	base := own.Base
	if base == "" {
		base = themes.Names[0]
	}
	var start themes.Theme
	if builtin, ok := themes.Builtin[base]; ok {
		start = builtin
	} else if _, ok := config.Themes[base]; ok {
		if slices.Contains(made, base) {
			loop := append(made[slices.Index(made, base):], base)
			return themes.Theme{}, fmt.Errorf("themes.%s.base: a loop of bases: %s", name, strings.Join(loop, " → "))
		}
		var err error
		if start, err = config.makeTheme(base, made); err != nil {
			return themes.Theme{}, err
		}
	} else {
		others := slices.DeleteFunc(config.ThemeNames(), func(other string) bool { return other == name })
		return themes.Theme{}, fmt.Errorf("themes.%s.base is %q; use %s", name, base, orList(others))
	}
	source := themes.Source{Palette: own.Palette, Colours: own.Colours, Fade: own.Fade, Styles: own.Styles}
	if own.Effect != nil {
		source.Effect = &look.EffectSource{Name: own.Effect.Name, Strength: own.Effect.Strength, Tint: own.Effect.Tint}
	}
	theme, err := themes.Make(start, source)
	if err != nil {
		return themes.Theme{}, fmt.Errorf("themes.%s.%w", name, err)
	}
	return theme, nil
}

// validateThemes checks every theme of the reviewer's own, not only the
// one in use, so a mistake shows when it is made, and the theme picked.
func (config Config) validateThemes() error {
	for _, name := range slices.Sorted(maps.Keys(config.Themes)) {
		if _, ok := themes.Builtin[name]; ok {
			return fmt.Errorf("themes.%s: a built-in theme has that name; pick another", name)
		}
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, ". ") {
			return fmt.Errorf("themes: %q can't name a theme; use a word", name)
		}
		if _, err := config.makeTheme(name, nil); err != nil {
			return err
		}
	}
	_, err := config.Theme()
	return err
}

// orList is names as "a, b or c".
func orList(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// Default is the configuration with no files.
// DefaultMechanics is what Explain the selection's mechanics asks.
const DefaultMechanics = "Explain mechanically how the selected code works, step by step, inside the function or block around it: " +
	"what it reads and changes, how its loops and conditions run, what holds at each step, when it stops, and its edge cases. " +
	"Stay inside this code: don't explain the product or guess at why it was written. " +
	"Read another file only to learn what a function it calls does."

func Default() Config {
	var config Config
	config.Fold.Minimum = 4
	config.Context.Lines = scope.DefaultSettings.Lines
	config.Context.Always = scope.DefaultSettings.Always
	config.Context.Go.MaxLines = scope.DefaultSettings.GoMaxLines
	config.Context.JSON.MaxLines = scope.DefaultSettings.JSONMaxLines
	config.Context.Brackets.MaxLines = scope.DefaultSettings.BracketsMaxLines
	config.Context.Indentation.MaxLines = scope.DefaultSettings.IndentationMaxLines
	config.Display.TabWidth = scope.DefaultSettings.TabWidth
	config.Display.FontSize = 14
	config.Display.Layout = "unified"
	config.Display.Theme = "dark"
	config.Display.ColourMaxKB = scope.DefaultSettings.ColourMaxBytes >> 10
	config.Display.Effects = true
	config.Themes = map[string]Theme{}
	config.AI.Explain.Change = "Explain what this change does and why it might have been made. Point out anything that looks wrong."
	config.AI.Explain.Unit = "Explain what this code does: its purpose, how it works, and what uses it. Point out anything surprising."
	config.AI.Explain.Identifier = "Explain what this is and does, and what it does where it is used here."
	config.AI.Explain.Selection = "Explain what the selected code does, in the context of the code around it."
	config.AI.Explain.Mechanics = DefaultMechanics
	config.AI.Explain.Group = "Explain what this group of changes does as a whole and how its changes fit together. Say whether the summary matches the code, and point out anything that looks wrong or missing."
	config.AI.Explain.Thread = "Explain this review thread: what the reviewers ask or point out, whether the code addresses it, and what a good reply or fix would be."
	config.AI.Docs.Patterns = slices.Clone(ask.DefaultDocPatterns)
	config.AI.Docs.Most = ask.DefaultMostDocs
	config.AI.Groups.Prompt = groups.DefaultInstructions
	config.AI.Groups.MaxDiffLines = groups.DefaultMaxDiffLines
	config.AI.Groups.MaxPrompt = groups.DefaultMaxPrompt
	config.FileTypes = map[string]string{}
	config.AI.Environment = map[string]string{}
	config.Activity.People = map[string][]string{}
	config.Activity.ByAddress = true
	return config
}

// Scope is the context settings the configuration describes.
func (config Config) Scope() scope.Settings {
	settings := scope.Settings{
		Lines:               config.Context.Lines,
		Always:              config.Context.Always,
		GoMaxLines:          config.Context.Go.MaxLines,
		JSONMaxLines:        config.Context.JSON.MaxLines,
		BracketsMaxLines:    config.Context.Brackets.MaxLines,
		IndentationMaxLines: config.Context.Indentation.MaxLines,
		TabWidth:            config.Display.TabWidth,
		FileTypes:           map[string]scope.Kind{},
		ColourMaxBytes:      config.Display.ColourMaxKB << 10,
	}
	for pattern, kind := range config.FileTypes {
		settings.FileTypes[pattern] = scope.Kind(kind)
	}
	return settings
}

// Report says what Load read: the files, and the warnings about them, each
// naming its file.
type Report struct {
	Read     []string
	Warnings []string
}

// Load reads the layers' files in order over the defaults. A layer's Base
// is its file without the extension; Base.yaml and Base.yml are both
// looked for, and having both is an error, since only one could win.
func Load(layers []Layer) (Config, Report, error) {
	config := Default()
	var report Report
	for _, layer := range layers {
		file, err := pick(layer.Base)
		if err != nil {
			return Config{}, Report{}, err
		}
		if file == "" {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return Config{}, Report{}, fmt.Errorf("reading %s: %w", file, err)
		}
		warnings, err := decodeLayer(layer, data, &config)
		if err != nil {
			return Config{}, Report{}, fmt.Errorf("%s: %w", file, err)
		}
		for _, warning := range warnings {
			report.Warnings = append(report.Warnings, file+": "+warning)
		}
		report.Read = append(report.Read, file)
	}
	if err := config.validate(); err != nil {
		return Config{}, Report{}, fmt.Errorf("configuration (%s): %w", strings.Join(report.Read, ", "), err)
	}
	return config, report, nil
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
// error when strict, so a misspelt setting is never silently ignored.
func decode(data []byte, config *Config, strict bool) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(strict)
	if err := decoder.Decode(config); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// Shared is the name of the layer committed with the repository: anyone
// with a branch can change it.
const Shared = "repository"

// unknownPattern is how the YAML decoder reports a key the configuration
// does not have.
var unknownPattern = regexp.MustCompile(`^line (\d+): field (\S+) not found in type `)

// unknownKeys are the keys err reports unknown, as "line 3: key"; nil when
// it reports anything else as well.
func unknownKeys(err error) []string {
	var typeError *yaml.TypeError
	if !errors.As(err, &typeError) {
		return nil
	}
	var keys []string
	for _, message := range typeError.Errors {
		match := unknownPattern.FindStringSubmatch(message)
		if match == nil {
			return nil
		}
		keys = append(keys, "line "+match[1]+": "+match[2])
	}
	return keys
}

// decodeLayer is decode for a layer's file, with what goes wrong in it as
// warnings.
//
// The shared file may not set what runs a program or changes what it runs
// with: there it would run whatever a branch says for everyone who reviews
// it. Nor may it turn on what writes to GitHub in the reviewer's name. And
// a key it has that this goreview doesn't know is a warning, not an error:
// a teammate's newer goreview may have written it, and an older one
// shouldn't refuse to start.
func decodeLayer(layer Layer, data []byte, config *Config) ([]string, error) {
	replacePeople(data, config)
	if layer.Name != Shared {
		return nil, decode(data, config, true)
	}
	// What the file sets once decoded, not the keys it spells, so an
	// anchor or a merge key can't slip one past.
	var alone Config
	err := decode(data, &alone, true)
	unknown := unknownKeys(err)
	if err != nil && unknown == nil {
		return nil, err
	}
	if unknown != nil {
		alone = Config{}
		if err := decode(data, &alone, false); err != nil {
			return nil, err
		}
	}
	for _, setting := range []struct {
		key string
		set bool
	}{
		{"ai.agent", alone.AI.Agent != ""},
		{"ai.command", len(alone.AI.Command) > 0},
		{"ai.environment", len(alone.AI.Environment) > 0},
		{"github.markViewed", alone.GitHub.MarkViewed},
	} {
		if setting.set {
			return nil, fmt.Errorf("%s can't be set in the repository's shared file, which any branch can change; set it in your own settings or the repository's private ones", setting.key)
		}
	}
	var warnings []string
	for _, key := range unknown {
		warnings = append(warnings, key+" is not a setting this goreview knows (from a newer one?): ignored")
	}
	return warnings, decode(data, config, unknown == nil)
}

// replacePeople empties the people when a file sets them, so its list
// replaces those of the files under it rather than adding to them: the
// list edited is then the list in force, and a person renamed in one file
// isn't also their old self from another, with the same addresses.
func replacePeople(data []byte, config *Config) {
	var probe struct {
		Activity struct {
			People map[string][]string `yaml:"people"`
		} `yaml:"activity"`
	}
	// A file that doesn't read fails in the decoding that follows.
	if yaml.Unmarshal(data, &probe) == nil && probe.Activity.People != nil {
		config.Activity.People = map[string][]string{}
	}
}

func (config Config) validate() error {
	if _, err := activity.ParseAliases(config.Activity.People); err != nil {
		return fmt.Errorf("activity.people: %w", err)
	}
	positive := []struct {
		key   string
		value int
	}{
		{"context.go.maxLines", config.Context.Go.MaxLines},
		{"context.brackets.maxLines", config.Context.Brackets.MaxLines},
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
		"mechanics":  config.AI.Explain.Mechanics,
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
	if config.Display.ColourMaxKB < 0 {
		return fmt.Errorf("display.colourMaxKB is %d; use 0 or more", config.Display.ColourMaxKB)
	}
	if !slices.Contains([]string{"unified", "split"}, config.Display.Layout) {
		return fmt.Errorf("display.layout is %q; use unified or split", config.Display.Layout)
	}
	if err := config.validateThemes(); err != nil {
		return err
	}
	for _, pattern := range config.Generated {
		if _, err := path.Match(pattern, ""); err != nil || pattern == "" {
			return fmt.Errorf("generated: %q is not a valid pattern", pattern)
		}
	}
	for _, pattern := range config.AI.Docs.Patterns {
		if _, err := path.Match(strings.TrimSuffix(pattern, "/"), ""); err != nil || strings.Trim(pattern, "/") == "" {
			return fmt.Errorf("ai.docs.patterns: %q is not a valid pattern", pattern)
		}
	}
	if config.AI.Docs.Most < 0 {
		return fmt.Errorf("ai.docs.most is %d; use 0 or more", config.AI.Docs.Most)
	}
	for _, pattern := range config.AI.Docs.Patterns {
		if _, err := path.Match(strings.TrimSuffix(pattern, "/"), ""); err != nil || strings.Trim(pattern, "/") == "" {
			return fmt.Errorf("ai.docs.patterns: %q is not a valid pattern", pattern)
		}
	}
	if config.AI.Docs.Most < 0 {
		return fmt.Errorf("ai.docs.most is %d; use 0 or more", config.AI.Docs.Most)
	}
	for pattern, kind := range config.FileTypes {
		if _, err := path.Match(pattern, ""); err != nil {
			return fmt.Errorf("fileTypes: %q is not a valid pattern", pattern)
		}
		if !scope.Valid(scope.Kind(kind)) {
			return fmt.Errorf("fileTypes: %q maps to %q; use go, json, indentation, lines, or a language such as typescript, yaml or bash", pattern, kind)
		}
	}
	return nil
}
