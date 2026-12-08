package themes

import (
	"fmt"
	"image/color"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/wolfgarnet/goreview/syntax"
)

// GroupsName is the name of the group colours in the settings files: a
// list, where every other name is one colour.
const GroupsName = "groups"

// syntaxPrefix starts the names of the code's colours, one per kind.
const syntaxPrefix = "syntax."

// kindNames are the code's kinds as the settings files name them.
var kindNames = map[syntax.Kind]string{
	syntax.Plain:    "plain",
	syntax.Keyword:  "keyword",
	syntax.String:   "string",
	syntax.Number:   "number",
	syntax.Comment:  "comment",
	syntax.Builtin:  "builtin",
	syntax.Function: "function",
}

// ColourNames are the names a theme's single colours go by in the settings
// files, in the type's order: each colour field's name, lower case first,
// then syntax.<kind> for the code's colours. GroupsName is the list.
func ColourNames() []string {
	var names []string
	kind := reflect.TypeFor[Theme]()
	for index := range kind.NumField() {
		if field := kind.Field(index); field.Type == colourType {
			names = append(names, fieldName(field.Name))
		}
	}
	for code := syntax.Plain; code <= syntax.Function; code++ {
		names = append(names, syntaxPrefix+kindNames[code])
	}
	return names
}

// Colour is the colour a name gives in theme; false for a name that isn't
// one, the group colours' included.
func (theme Theme) Colour(name string) (color.Color, bool) {
	if kind, ok := strings.CutPrefix(name, syntaxPrefix); ok {
		for code, known := range kindNames {
			if known == kind {
				colour, found := theme.Syntax[code]
				return colour, found
			}
		}
		return nil, false
	}
	value := reflect.ValueOf(theme)
	for index := range value.NumField() {
		field := value.Type().Field(index)
		if field.Type == colourType && fieldName(field.Name) == name {
			return value.Field(index).Interface().(color.Color), true
		}
	}
	return nil, false
}

var colourType = reflect.TypeFor[color.Color]()

// fieldName is a field's name as the settings files write it.
func fieldName(field string) string {
	return strings.ToLower(field[:1]) + field[1:]
}

// Make is base with colours changed, as a settings file names them: a name
// from ColourNames to "#rrggbb" or "#rrggbbaa", syntax's colours by name in
// a map of their own, and GroupsName to a list of them, which replaces the
// base's list whole. base itself is left as it is.
func Make(base Theme, colours map[string]any) (Theme, error) {
	made := base
	made.Syntax = maps.Clone(base.Syntax)
	made.Groups = slices.Clone(base.Groups)
	known := ColourNames()
	for _, name := range slices.Sorted(maps.Keys(colours)) {
		value := colours[name]
		switch {
		case name == GroupsName:
			list, ok := value.([]any)
			if !ok || len(list) == 0 {
				return Theme{}, fmt.Errorf("%s is a list of colours, as [\"#58a6ff\", \"#bc8cff\"]", name)
			}
			made.Groups = nil
			for index, item := range list {
				colour, err := colourOf(item)
				if err != nil {
					return Theme{}, fmt.Errorf("%s, colour %d: %w", name, index+1, err)
				}
				made.Groups = append(made.Groups, colour)
			}
		case name+"." == syntaxPrefix:
			kinds, ok := value.(map[string]any)
			if !ok {
				return Theme{}, fmt.Errorf("%s maps kinds of code to colours, as {keyword: \"#ff7b72\"}", name)
			}
			for _, kind := range slices.Sorted(maps.Keys(kinds)) {
				if err := made.setColour(syntaxPrefix+kind, kinds[kind], known); err != nil {
					return Theme{}, err
				}
			}
		default:
			if err := made.setColour(name, value, known); err != nil {
				return Theme{}, err
			}
		}
	}
	return made, nil
}

// setColour sets the colour a name gives.
func (theme *Theme) setColour(name string, value any, known []string) error {
	if !slices.Contains(known, name) {
		return fmt.Errorf("%s: no such colour; goreview.sample.yaml lists them", name)
	}
	colour, err := colourOf(value)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if kind, ok := strings.CutPrefix(name, syntaxPrefix); ok {
		for code, kindName := range kindNames {
			if kindName == kind {
				theme.Syntax[code] = colour
			}
		}
		return nil
	}
	target := reflect.ValueOf(theme).Elem()
	for index := range target.NumField() {
		if field := target.Type().Field(index); field.Type == colourType && fieldName(field.Name) == name {
			target.Field(index).Set(reflect.ValueOf(colour))
		}
	}
	return nil
}

// colourOf reads a colour written as text in a settings file.
func colourOf(value any) (color.Color, error) {
	text, ok := value.(string)
	if !ok {
		return nil, fmt.Errorf("%v is not a colour; write it as \"#rrggbb\" or \"#rrggbbaa\", quoted", value)
	}
	return ParseColour(text)
}

// ParseColour reads "#rrggbb", or "#rrggbbaa" with how opaque it is.
func ParseColour(text string) (color.NRGBA, error) {
	digits, ok := strings.CutPrefix(strings.TrimSpace(text), "#")
	if ok && (len(digits) == 6 || len(digits) == 8) {
		if value, err := strconv.ParseUint(digits, 16, 32); err == nil {
			if len(digits) == 6 {
				value = value<<8 | 0xff
			}
			return color.NRGBA{uint8(value >> 24), uint8(value >> 16), uint8(value >> 8), uint8(value)}, nil
		}
	}
	return color.NRGBA{}, fmt.Errorf("%q is not a colour; write it as \"#rrggbb\" or \"#rrggbbaa\"", text)
}

// Format writes a colour as a settings file does: "#rrggbb", or with how
// opaque it is when it isn't wholly.
func Format(colour color.Color) string {
	value := color.NRGBAModel.Convert(colour).(color.NRGBA)
	if value.A == 0xff {
		return fmt.Sprintf("#%02x%02x%02x", value.R, value.G, value.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", value.R, value.G, value.B, value.A)
}
