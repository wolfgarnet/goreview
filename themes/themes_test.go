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
				assert.False(t, value.Field(index).IsZero(), "%s has no %s", name, value.Type().Field(index).Name)
			}
			assert.Len(t, theme.Syntax, len(kindNames), "every kind of code")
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
	assert.Len(t, names, 49+len(kindNames), "every colour, and every kind of code")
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
