package themes

import (
	"image/color"
	"reflect"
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
