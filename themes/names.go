package themes

import (
	"image/color"
	"strings"

	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/syntax"
)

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
// files, in the type's order: the window's colours, then goreview's, each
// field's name lower case first, then syntax.<kind> for the code's
// colours. GroupsName is the list.
func ColourNames() []string {
	return look.ColourNames[Theme]()
}

// Colour is the colour a name gives in theme; false for a name that isn't
// one, the group colours' included. A later code kind the theme doesn't
// colour gives its fallback's colour.
func (theme Theme) Colour(name string) (color.Color, bool) {
	return look.ColourOf(theme, name)
}

// ExtraColourNames are the code's colours' names, syntax.<kind>; see
// look.Extended.
func (Theme) ExtraColourNames() []string {
	var names []string
	for code := syntax.Plain; code <= syntax.LastKind; code++ {
		names = append(names, syntaxPrefix+kindNames[code])
	}
	return names
}

// ExtraColour is a code colour by its name. A later kind the theme doesn't
// colour gives its fallback's colour.
func (theme Theme) ExtraColour(name string) (color.Color, bool) {
	code, ok := CodeKind(name)
	if !ok {
		return nil, false
	}
	return theme.Code(code, syntax.Fallback[code]), true
}

// SetExtraColour sets a code colour by its name.
func (theme *Theme) SetExtraColour(name string, colour color.Color) bool {
	code, ok := CodeKind(name)
	if !ok {
		return false
	}
	if theme.Syntax == nil {
		theme.Syntax = map[syntax.Kind]color.Color{}
	}
	theme.Syntax[code] = colour
	return true
}
