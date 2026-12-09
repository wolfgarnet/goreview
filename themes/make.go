package themes

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/syntax"
)

// GroupsName is the name of the group colours in the settings files: a
// list, where every other name is one colour.
const GroupsName = "groups"

// Source is a theme as a settings file writes it over its base: palette
// entries, colours by their names in ColourNames, and fade. Every colour
// is an expression (see look's expression.go). Code colours are named in
// a syntax map of their own, and GroupsName is a list, which replaces the
// base's whole.
type Source struct {
	Palette map[string]any
	Colours map[string]any
	// Fade is how far checked code fades towards the background, as
	// "45%"; "" keeps the base's.
	Fade string
	// Styles give code colours' kinds, as syntax.keyword, a style: bold,
	// italic, bold italic, or plain to drop the base's.
	Styles map[string]any
	// Effect changes the base's effect; nil keeps it.
	Effect *look.EffectSource
}

// Make is base with source laid over it, as look.Make makes the colours,
// with goreview's own: the code's colours from their map, the groups'
// list, styles and fade. base itself is left as it is. Errors start with
// the section and name, as colours.accent.
func Make(base Theme, source Source) (Theme, error) {
	// Cloned, so what Make sets lands in the theme made, not in base's.
	base.Syntax = maps.Clone(base.Syntax)
	base.Groups = slices.Clone(base.Groups)
	base.Styles = maps.Clone(base.Styles)

	if _, ok := source.Palette[GroupsName]; ok {
		return Theme{}, fmt.Errorf("palette.%s: a colour of the theme has that name; pick another", GroupsName)
	}
	colours := map[string]any{}
	var groups []any
	for _, name := range slices.Sorted(maps.Keys(source.Colours)) {
		value := source.Colours[name]
		switch {
		case name == GroupsName:
			list, ok := value.([]any)
			if !ok || len(list) == 0 {
				return Theme{}, fmt.Errorf("colours.%s is a list of colours, as [\"#58a6ff\", \"#bc8cff\"]", name)
			}
			groups = list
		case name+"." == syntaxPrefix:
			kinds, ok := value.(map[string]any)
			if !ok {
				return Theme{}, fmt.Errorf("colours.%s maps kinds of code to colours, as {keyword: \"#ff7b72\"}", name)
			}
			for kind, kindValue := range kinds {
				colours[syntaxPrefix+kind] = kindValue
			}
		default:
			colours[name] = value
		}
	}
	made, evaluate, err := look.Make(base, look.Source{Palette: source.Palette, Colours: colours, Effect: source.Effect})
	if errors.Is(err, look.ErrNoSuchColour) {
		return Theme{}, fmt.Errorf("%w; goreview.sample.yaml lists them", err)
	}
	if err != nil {
		return Theme{}, err
	}
	if groups != nil {
		made.Groups = nil
		for index, item := range groups {
			colour, err := evaluate(item)
			if err != nil {
				return Theme{}, fmt.Errorf("colours.%s, colour %d: %w", GroupsName, index+1, err)
			}
			made.Groups = append(made.Groups, colour)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(source.Styles)) {
		kind, ok := CodeKind(name)
		if !ok {
			return Theme{}, fmt.Errorf("styles.%s: no such kind of code; use syntax.keyword and the like", name)
		}
		style, err := look.ParseStyle(source.Styles[name])
		if err != nil {
			return Theme{}, fmt.Errorf("styles.%s: %w", name, err)
		}
		if made.Styles == nil {
			made.Styles = map[syntax.Kind]look.Style{}
		}
		made.Styles[kind] = style
	}
	if source.Fade != "" {
		fade, err := look.Percent(source.Fade)
		if err != nil {
			return Theme{}, fmt.Errorf("fade: %w", err)
		}
		made.Fade = fade
	}
	return made, nil
}
