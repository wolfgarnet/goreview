package themes

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/syntax"
)

func TestMakeInOrder(t *testing.T) {
	made, err := Make(Dark, Source{
		Palette: map[string]any{"flame": "#ff8a3d", "ember": "darken(flame, 20%)"},
		Colours: map[string]any{
			"accent":    "ember",
			"selection": "alpha(accent, 50%)",
			"syntax":    map[string]any{"keyword": "accent", "string": "syntax.keyword"},
			"groups":    []any{"flame", "text"},
		},
		Fade: "30%",
	})
	require.NoError(t, err)
	ember := expression(t, "darken(#ff8a3d, 20%)")
	assert.Equal(t, ember, made.Accent, "a palette entry built on another")
	assert.Equal(t, color.NRGBA{ember.R, ember.G, ember.B, 0x80}, made.Selection, "a colour built on another, whatever the order")
	assert.Equal(t, ember, made.Syntax[syntax.String], "code colours by their names")
	assert.Equal(t, []color.Color{color.NRGBA{0xff, 0x8a, 0x3d, 0xff}, color.NRGBAModel.Convert(Dark.Text)}, made.Groups)
	assert.InDelta(t, 0.3, made.Fade, 1e-9)
	assert.Equal(t, ember, made.Palette["ember"], "the palette kept, for themes made from this one")

	child, err := Make(made, Source{Colours: map[string]any{"text": "ember", "accent": "lighten(accent, 0%)"}})
	require.NoError(t, err)
	assert.Equal(t, ember, child.Text, "the base's palette names a colour")
	assert.Equal(t, ember, child.Accent, "a colour naming itself is the base's")
	assert.InDelta(t, 0.3, child.Fade, 1e-9, "the base's fade where left out")
}

func TestMakeRefused(t *testing.T) {
	tests := []struct {
		name    string
		source  Source
		problem string
	}{
		{"a loop", Source{Colours: map[string]any{"accent": "selection", "selection": "alpha(accent, 50%)"}},
			"colours.accent: a loop: accent → selection → accent"},
		{"a loop through the palette", Source{Palette: map[string]any{"ink": "text"}, Colours: map[string]any{"text": "ink"}},
			"a loop: "},
		{"an unknown name", Source{Colours: map[string]any{"accent": "mix(flme, text, 50%)"}}, `colours.accent: "flme" is not a colour, nor the name of one`},
		{"an unknown name deep down", Source{Palette: map[string]any{"ink": "flme"}, Colours: map[string]any{"text": "ink"}}, `palette.ink: "flme" is not a colour`},
		{"an unknown call", Source{Colours: map[string]any{"text": "blend(text, dim, 50%)"}}, "there is no blend(…)"},
		{"too few arguments", Source{Colours: map[string]any{"text": "mix(dim, dim)"}}, "mix takes 3 arguments"},
		{"no percent", Source{Colours: map[string]any{"text": "alpha(dim, 0.5)"}}, "as a percentage"},
		{"over 100%", Source{Colours: map[string]any{"text": "alpha(dim, 120%)"}}, "as a percentage"},
		{"left over", Source{Colours: map[string]any{"text": "dim dim"}}, `"dim dim": "dim" after the colour is not understood`},
		{"bad hex", Source{Colours: map[string]any{"text": "#12345"}}, `"#12345" is not a colour`},
		{"an open quote", Source{Colours: map[string]any{"text": `mix("#000000, text, 5%)`}}, "a quote is not closed"},
		{"a palette name of a colour", Source{Palette: map[string]any{"accent": "#000000"}}, "palette.accent: a colour of the theme has that name"},
		{"a palette name with a dot", Source{Palette: map[string]any{"my.ink": "#000000"}}, "palette.my.ink: a palette name starts with a letter and has no dots"},
		{"a palette name with a space", Source{Palette: map[string]any{"my ink": "#000000"}}, "letters, digits, - and _ only"},
		{"a fade not a percentage", Source{Fade: "0.4"}, "fade: write an amount as a percentage"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Make(Dark, test.source)
			assert.ErrorContains(t, err, test.problem)
		})
	}
}

func TestColourGroupsPlaceEveryColourOnce(t *testing.T) {
	placed := map[string]int{}
	for _, group := range ColourGroups {
		assert.NotEmpty(t, group.Name)
		for _, colour := range group.Colours {
			placed[colour.Name]++
			assert.NotEmpty(t, colour.Does, colour.Name)
		}
	}
	for _, name := range ColourNames() {
		assert.Equal(t, 1, placed[name], "%s placed once", name)
	}
	assert.Len(t, placed, len(ColourNames()), "no name that isn't a colour")
}

func TestLaterKindsFallBack(t *testing.T) {
	assert.Equal(t, Dark.Syntax[syntax.Builtin], Dark.Code(syntax.Type, syntax.Builtin), "a type keyword as before")
	assert.Equal(t, Dark.Syntax[syntax.Plain], Dark.Code(syntax.Type, syntax.Plain), "a class name as before")
	colour, ok := Dark.Colour("syntax.tag")
	assert.True(t, ok)
	assert.Equal(t, Dark.Syntax[syntax.Function], colour, "a later kind's name gives its fallback's colour")

	made, err := Make(Dark, Source{
		Colours: map[string]any{"syntax": map[string]any{"type": "#123456"}},
		Styles:  map[string]any{"syntax.keyword": "bold", "syntax.builtin": "bold italic", "syntax.type": "plain"},
	})
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0x12, 0x34, 0x56, 0xff}, made.Code(syntax.Type, syntax.Plain), "once coloured, every type span takes it")
	assert.Equal(t, look.Bold, made.CodeStyle(syntax.Keyword, syntax.Keyword))
	assert.Equal(t, look.Bold|look.Italic, made.CodeStyle(syntax.Constant, syntax.Builtin), "a style falls back as a colour does")
	assert.Equal(t, look.Style(0), made.CodeStyle(syntax.Type, syntax.Builtin), "plain drops the fallback's")
	assert.Nil(t, Dark.Styles, "the base untouched")

	child, err := Make(made, Source{})
	require.NoError(t, err)
	assert.Equal(t, look.Bold, child.CodeStyle(syntax.Keyword, syntax.Keyword), "styles carry to a theme made from it")

	for _, test := range []struct {
		styles  map[string]any
		problem string
	}{
		{map[string]any{"keyword": "bold"}, "styles.keyword: no such kind of code"},
		{map[string]any{"syntax.keyword": "heavy"}, `styles.syntax.keyword: heavy is not a style`},
	} {
		_, err := Make(Dark, Source{Styles: test.styles})
		assert.ErrorContains(t, err, test.problem)
	}
	for _, style := range []look.Style{0, look.Bold, look.Italic, look.Bold | look.Italic} {
		parsed, err := look.ParseStyle(look.FormatStyle(style))
		require.NoError(t, err)
		assert.Equal(t, style, parsed)
	}
}

// expression is the colour an expression gives on its own.
func expression(t *testing.T, text string) color.NRGBA {
	t.Helper()
	made, _, err := look.Make(look.Dark, look.Source{Palette: map[string]any{"probe": text}})
	require.NoError(t, err)
	return made.Palette["probe"].(color.NRGBA)
}
