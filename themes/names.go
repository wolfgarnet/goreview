package themes

import (
	"fmt"
	"image/color"
	"reflect"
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

	syntax.Type:        "type",
	syntax.Constant:    "constant",
	syntax.Operator:    "operator",
	syntax.Punctuation: "punctuation",
	syntax.Tag:         "tag",
	syntax.Attribute:   "attribute",
	syntax.Decorator:   "decorator",
}

// CodeKind is the kind a code colour's name, as syntax.keyword, names.
func CodeKind(name string) (syntax.Kind, bool) {
	kind, ok := strings.CutPrefix(name, syntaxPrefix)
	if !ok {
		return 0, false
	}
	for code, known := range kindNames {
		if known == kind {
			return code, true
		}
	}
	return 0, false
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
	for code := syntax.Plain; code <= syntax.LastKind; code++ {
		names = append(names, syntaxPrefix+kindNames[code])
	}
	return names
}

// Colour is the colour a name gives in theme; false for a name that isn't
// one, the group colours' included. A later code kind the theme doesn't
// colour gives its fallback's colour.
func (theme Theme) Colour(name string) (color.Color, bool) {
	if strings.HasPrefix(name, syntaxPrefix) {
		code, ok := CodeKind(name)
		if !ok {
			return nil, false
		}
		return theme.Code(code, syntax.Fallback[code]), true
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
