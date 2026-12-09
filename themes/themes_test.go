package themes

import (
	"image/color"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/syntax"
)

func TestLiveThemeFollows(t *testing.T) {
	inUse := Dark
	live := inUse.Live()
	same := func(want color.Color, got color.Color) bool {
		return color.NRGBAModel.Convert(want) == color.NRGBAModel.Convert(got)
	}
	assert.True(t, same(Dark.Background, live.Background))
	assert.True(t, same(Dark.Syntax[syntax.Keyword], live.Syntax[syntax.Keyword]))
	assert.Len(t, live.Groups, len(Dark.Groups))

	inUse = Light
	assert.True(t, same(Light.Background, live.Background), "a field")
	assert.True(t, same(Light.Syntax[syntax.Keyword], live.Syntax[syntax.Keyword]), "code colours")
	assert.True(t, same(Light.Groups[1], live.Groups[1]), "group colours")

	assert.True(t, same(Light.Syntax[syntax.Plain], live.Code(syntax.Type, syntax.Plain)), "a span's own fallback")
	inUse.Styles = map[syntax.Kind]Style{syntax.Keyword: Bold}
	assert.Equal(t, Bold, live.CodeStyle(syntax.Keyword, syntax.Keyword), "styles")

	inUse.Groups = Light.Groups[:2]
	assert.True(t, same(Light.Groups[0], live.Groups[2]), "a theme with fewer groups wraps round")
}

// TestBuiltinThemesAreWhole keeps every built-in theme whole: no colour
// left unset.
func TestBuiltinThemesAreWhole(t *testing.T) {
	assert.Len(t, Builtin, len(Names))
	assert.Equal(t, "dark", Names[0], "the default first")
	for _, name := range Names {
		t.Run(name, func(t *testing.T) {
			theme, ok := Builtin[name]
			require.True(t, ok)
			value := reflect.ValueOf(theme)
			for index := range value.NumField() {
				field := value.Type().Field(index).Name
				if field == "Palette" || field == "Styles" || field == "follows" || field == "Effect" {
					continue // own names, bold or italic code, a live theme's link: none built in
				}
				assert.False(t, value.Field(index).IsZero(), "%s has no %s", name, field)
			}
			for kind := syntax.Plain; kind <= syntax.Function; kind++ {
				assert.Contains(t, theme.Syntax, kind, "every first kind of code; later ones fall back")
			}
			assert.NotEmpty(t, theme.Groups)
		})
	}
}

func TestColourNames(t *testing.T) {
	names := ColourNames()
	assert.Equal(t, "background", names[0])
	assert.Contains(t, names, "addedMarker")
	assert.Contains(t, names, "scrollHandlePressed")
	assert.Contains(t, names, "syntax.keyword")
	assert.NotContains(t, names, GroupsName, "a list, not one colour")
	assert.Len(t, names, 51+len(kindNames), "every colour, and every kind of code")
	assert.Contains(t, names, "syntax.punctuation", "the later kinds too")
	assert.Len(t, slices.Compact(slices.Sorted(slices.Values(names))), len(names), "no name twice")

	for _, name := range names {
		colour, ok := Dark.Colour(name)
		assert.True(t, ok, name)
		assert.NotNil(t, colour, name)
	}
	tests := []struct {
		name string
		want color.Color
		ok   bool
	}{
		{"background", Dark.Background, true},
		{"addedMarker", Dark.AddedMarker, true},
		{"syntax.keyword", Dark.Syntax[syntax.Keyword], true},
		{"Background", nil, false},
		{"syntax.nothing", nil, false},
		{"groups", nil, false},
		{"nothing", nil, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			colour, ok := Dark.Colour(test.name)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, colour)
		})
	}
}

func TestParseColour(t *testing.T) {
	tests := []struct {
		text  string
		want  color.NRGBA
		fails bool
	}{
		{"#101418", color.NRGBA{0x10, 0x14, 0x18, 0xff}, false},
		{"#FF8080", color.NRGBA{0xff, 0x80, 0x80, 0xff}, false},
		{"#2f81f766", color.NRGBA{0x2f, 0x81, 0xf7, 0x66}, false},
		{" #000000 ", color.NRGBA{0, 0, 0, 0xff}, false},
		{"101418", color.NRGBA{}, true},
		{"#1014", color.NRGBA{}, true},
		{"#10141g", color.NRGBA{}, true},
		{"red", color.NRGBA{}, true},
	}
	for _, test := range tests {
		t.Run(test.text, func(t *testing.T) {
			colour, err := ParseColour(test.text)
			if test.fails {
				assert.ErrorContains(t, err, "write it as")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, colour)
			assert.Equal(t, colour, mustParse(t, Format(colour)), "written back the same")
		})
	}
	assert.Equal(t, "#101418", Format(color.NRGBA{0x10, 0x14, 0x18, 0xff}))
	assert.Equal(t, "#2f81f766", Format(color.NRGBA{0x2f, 0x81, 0xf7, 0x66}))
}

func mustParse(t *testing.T, text string) color.NRGBA {
	t.Helper()
	colour, err := ParseColour(text)
	require.NoError(t, err)
	return colour
}

func TestMake(t *testing.T) {
	made, err := Make(Dark, Source{Colours: map[string]any{
		"background": "#101418",
		"accent":     "#e0a04080",
		"syntax":     map[string]any{"keyword": "#ff8080"},
		"groups":     []any{"#e0a040", "#80c0ff"},
	}})
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0x10, 0x14, 0x18, 0xff}, made.Background)
	assert.Equal(t, color.NRGBA{0xe0, 0xa0, 0x40, 0x80}, made.Accent)
	assert.Equal(t, color.NRGBA{0xff, 0x80, 0x80, 0xff}, made.Syntax[syntax.Keyword])
	assert.Equal(t, Dark.Syntax[syntax.String], made.Syntax[syntax.String], "the base's where left out")
	assert.Equal(t, Dark.Text, made.Text)
	assert.Equal(t, []color.Color{color.NRGBA{0xe0, 0xa0, 0x40, 0xff}, color.NRGBA{0x80, 0xc0, 0xff, 0xff}}, made.Groups, "the list replaced whole")
	assert.Equal(t, hex(0x0d1117), Dark.Background, "the base untouched")
	assert.Equal(t, hex(0xff7b72), Dark.Syntax[syntax.Keyword], "its code colours too")
	assert.Len(t, Dark.Groups, 6)

	same, err := Make(Light, Source{})
	require.NoError(t, err)
	assert.Equal(t, Light.Background, same.Background, "no colours: the base")

	tests := []struct {
		name    string
		colours map[string]any
		problem string
	}{
		{"misspelt", map[string]any{"backgound": "#000000"}, "backgound: no such colour"},
		{"capital", map[string]any{"Background": "#000000"}, "Background: no such colour"},
		{"not hex", map[string]any{"text": "white"}, `text: "white" is not a colour`},
		{"unquoted number", map[string]any{"text": 101418}, "text: 101418 is not a colour"},
		{"unknown kind", map[string]any{"syntax": map[string]any{"keywords": "#000000"}}, "syntax.keywords: no such colour"},
		{"syntax not a map", map[string]any{"syntax": "#000000"}, "syntax maps kinds of code"},
		{"groups not a list", map[string]any{"groups": "#000000"}, "groups is a list"},
		{"groups empty", map[string]any{"groups": []any{}}, "groups is a list"},
		{"a group colour wrong", map[string]any{"groups": []any{"#000000", "blue"}}, "groups, colour 2:"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Make(Dark, Source{Colours: test.colours})
			assert.ErrorContains(t, err, test.problem)
		})
	}
}
