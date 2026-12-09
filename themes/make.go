package themes

import (
	"errors"
	"fmt"
	"image/color"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/wolfgarnet/goreview/syntax"
)

// Source is a theme as a settings file writes it over its base: palette
// entries, colours by their names in ColourNames, and fade. Every colour
// is an expression (see expression.go). Code colours are named in a
// syntax map of their own, and GroupsName is a list, which replaces the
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
	Effect *EffectSource
}

// Make is base with source laid over it. Expressions are worked out in
// the order they need each other, a loop refused. A name the source
// doesn't set is the base's colour, or its palette's. base itself is left
// as it is. Errors start with the section and name, as colours.accent.
func Make(base Theme, source Source) (Theme, error) {
	made := base
	made.Syntax = maps.Clone(base.Syntax)
	made.Groups = slices.Clone(base.Groups)
	made.Palette = maps.Clone(base.Palette)
	made.Styles = maps.Clone(base.Styles)
	if made.Palette == nil {
		made.Palette = map[string]color.Color{}
	}
	known := ColourNames()
	work := &resolver{base: base, sources: map[string]any{}, done: map[string]color.NRGBA{}}

	for _, name := range slices.Sorted(maps.Keys(source.Palette)) {
		if err := checkPaletteName(name, known); err != nil {
			return Theme{}, fmt.Errorf("palette.%s: %w", name, err)
		}
		work.sources[name] = source.Palette[name]
	}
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
				work.sources[syntaxPrefix+kind] = kindValue
			}
		default:
			work.sources[name] = value
		}
	}
	for _, name := range slices.Sorted(maps.Keys(work.sources)) {
		_, isPalette := source.Palette[name]
		if !isPalette && !slices.Contains(known, name) {
			return Theme{}, fmt.Errorf("colours.%s: no such colour; goreview.sample.yaml lists them", name)
		}
		colour, err := work.colour(name)
		if err != nil {
			return Theme{}, err
		}
		if isPalette {
			made.Palette[name] = colour
		} else {
			made.set(name, colour)
		}
	}
	if groups != nil {
		made.Groups = nil
		for index, item := range groups {
			colour, err := work.evaluate(item)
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
		style, err := ParseStyle(source.Styles[name])
		if err != nil {
			return Theme{}, fmt.Errorf("styles.%s: %w", name, err)
		}
		if made.Styles == nil {
			made.Styles = map[syntax.Kind]Style{}
		}
		made.Styles[kind] = style
	}
	if source.Effect != nil {
		effect, err := makeEffect(base.Effect, *source.Effect, work.evaluate)
		if err != nil {
			return Theme{}, err
		}
		made.Effect = effect
	}
	if source.Fade != "" {
		fade, err := Percent(source.Fade)
		if err != nil {
			return Theme{}, fmt.Errorf("fade: %w", err)
		}
		made.Fade = fade
	}
	return made, nil
}

// checkPaletteName refuses a palette name an expression couldn't tell
// from a colour's, or couldn't read.
func checkPaletteName(name string, known []string) error {
	if slices.Contains(known, name) || name == GroupsName || name == strings.TrimSuffix(syntaxPrefix, ".") {
		return errors.New("a colour of the theme has that name; pick another")
	}
	if name == "" || !isLetter(name[0]) || strings.Contains(name, ".") {
		return errors.New("a palette name starts with a letter and has no dots")
	}
	for index := range len(name) {
		if !isNameCharacter(name[index]) {
			return errors.New("a palette name has letters, digits, - and _ only")
		}
	}
	return nil
}

func isLetter(character byte) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}

// ParseStyle reads a style as a settings file writes it.
func ParseStyle(value any) (Style, error) {
	text, _ := value.(string)
	switch strings.Join(strings.Fields(text), " ") {
	case "plain":
		return 0, nil
	case "bold":
		return Bold, nil
	case "italic":
		return Italic, nil
	case "bold italic", "italic bold":
		return Bold | Italic, nil
	}
	return 0, fmt.Errorf("%v is not a style; use bold, italic, bold italic or plain", value)
}

// FormatStyle writes a style as ParseStyle reads it.
func FormatStyle(style Style) string {
	switch style {
	case Bold:
		return "bold"
	case Italic:
		return "italic"
	case Bold | Italic:
		return "bold italic"
	}
	return "plain"
}

// set sets the colour a name from ColourNames gives.
func (theme *Theme) set(name string, colour color.Color) {
	if code, ok := CodeKind(name); ok {
		theme.Syntax[code] = colour
		return
	}
	target := reflect.ValueOf(theme).Elem()
	for index := range target.NumField() {
		if field := target.Type().Field(index); field.Type == colourType && fieldName(field.Name) == name {
			target.Field(index).Set(reflect.ValueOf(colour))
		}
	}
}

// resolver works out a source's colours, each once, following the names
// they use.
type resolver struct {
	base Theme
	// sources are the expressions by name, palette entries and colours
	// together: their names can't clash.
	sources map[string]any
	done    map[string]color.NRGBA
	// working are the names being worked out, outermost first, to find a
	// loop.
	working []string
}

// colour is the colour a source's name gives. Its error names the name.
func (work *resolver) colour(name string) (color.NRGBA, error) {
	if colour, ok := work.done[name]; ok {
		return colour, nil
	}
	if at := slices.Index(work.working, name); at >= 0 {
		loop := append(slices.Clone(work.working[at:]), name)
		return color.NRGBA{}, &resolveError{fmt.Errorf("%s: a loop: %s", work.key(work.working[at]), strings.Join(loop, " → "))}
	}
	work.working = append(work.working, name)
	defer func() { work.working = work.working[:len(work.working)-1] }()
	colour, err := work.evaluate(work.sources[name])
	if err != nil {
		var named *resolveError
		if errors.As(err, &named) {
			return color.NRGBA{}, err
		}
		return color.NRGBA{}, &resolveError{fmt.Errorf("%s: %w", work.key(name), err)}
	}
	work.done[name] = colour
	return colour, nil
}

// key is where a source's name sits in the file.
func (work *resolver) key(name string) string {
	if slices.Contains(ColourNames(), name) {
		return "colours." + name
	}
	return "palette." + name
}

// evaluate works out one expression as a file holds it.
func (work *resolver) evaluate(value any) (color.NRGBA, error) {
	text, ok := value.(string)
	if !ok {
		return color.NRGBA{}, fmt.Errorf("%v is not a colour; write it as \"#rrggbb\", quoted, or %s", value, expressionHelp)
	}
	return evaluate(text, work.find)
}

// find is the colour a name in an expression stands for: the source's own,
// then the base's palette, then the base's colour. A colour naming itself
// means the base's, so text: lighten(text, 5%) lightens the base's text.
func (work *resolver) find(name string) (color.NRGBA, error) {
	itself := len(work.working) > 0 && work.working[len(work.working)-1] == name
	if _, ok := work.sources[name]; ok && !itself {
		return work.colour(name)
	}
	if colour, ok := work.base.Palette[name]; ok {
		return nrgba(colour), nil
	}
	if colour, ok := work.base.Colour(name); ok {
		return nrgba(colour), nil
	}
	return color.NRGBA{}, fmt.Errorf("%q is not a colour, nor the name of one; %s", name, expressionHelp)
}

func nrgba(colour color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(colour).(color.NRGBA)
}

// resolveError is an error that already says which name it is about.
type resolveError struct{ err error }

func (named *resolveError) Error() string { return named.err.Error() }
func (named *resolveError) Unwrap() error { return named.err }
