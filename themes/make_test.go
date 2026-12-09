package themes

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/syntax"
)

func TestExpressions(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		want       color.NRGBA
	}{
		{"hex", "#102030", color.NRGBA{0x10, 0x20, 0x30, 0xff}},
		{"hex with alpha", "#10203040", color.NRGBA{0x10, 0x20, 0x30, 0x40}},
		{"a colour of the base", "background", nrgba(Dark.Background)},
		{"a code colour of the base", "syntax.keyword", nrgba(Dark.Syntax[syntax.Keyword])},
		{"a palette entry", "ink", color.NRGBA{0x20, 0x20, 0x20, 0xff}},
		{"alpha", "alpha(ink, 40%)", color.NRGBA{0x20, 0x20, 0x20, 0x66}},
		{"mix none of the way", "mix(ink, #ffffff, 0%)", color.NRGBA{0x20, 0x20, 0x20, 0xff}},
		{"mix all the way", `mix(ink, "#ffffff", 100%)`, color.NRGBA{0xff, 0xff, 0xff, 0xff}},
		{"mix black and white halfway, in OKLab", "mix(#000000, #ffffff, 50%)", color.NRGBA{0x63, 0x63, 0x63, 0xff}},
		{"mix alpha straight", "mix(#00000000, #000000ff, 50%)", color.NRGBA{0, 0, 0, 0x80}},
		{"lighten nothing", "lighten(ink, 0%)", color.NRGBA{0x20, 0x20, 0x20, 0xff}},
		{"lighten to the top", "lighten(ink, 100%)", color.NRGBA{0xff, 0xff, 0xff, 0xff}},
		{"darken to the bottom", "darken(ink, 100%)", color.NRGBA{0, 0, 0, 0xff}},
		{"lighten keeps alpha", "lighten(#20202080, 100%)", color.NRGBA{0xff, 0xff, 0xff, 0x80}},
		{"nested, with spaces", " alpha( mix( ink , ink , 30% ) , 50% ) ", color.NRGBA{0x20, 0x20, 0x20, 0x80}},
		{"a fraction", "alpha(ink, 50.5%)", color.NRGBA{0x20, 0x20, 0x20, 0x81}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			made, err := Make(Dark, Source{
				Palette: map[string]any{"ink": "#202020", "probe": test.expression},
			})
			require.NoError(t, err)
			assert.Equal(t, test.want, made.Palette["probe"])
		})
	}
}

func TestOklabRoundTrip(t *testing.T) {
	for _, colour := range []color.NRGBA{{0, 0, 0, 0xff}, {0xff, 0xff, 0xff, 0xff}, {0x0d, 0x11, 0x17, 0xff}, {0xff, 0x2a, 0x9d, 0x55}, {0x3f, 0xb9, 0x50, 0xff}} {
		assert.Equal(t, colour, fromOklab(toOklab(colour), colour.A))
	}
}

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
	ember := lightenColour(color.NRGBA{0xff, 0x8a, 0x3d, 0xff}, -0.2)
	assert.Equal(t, ember, made.Accent, "a palette entry built on another")
	assert.Equal(t, color.NRGBA{ember.R, ember.G, ember.B, 0x80}, made.Selection, "a colour built on another, whatever the order")
	assert.Equal(t, ember, made.Syntax[syntax.String], "code colours by their names")
	assert.Equal(t, []color.Color{color.NRGBA{0xff, 0x8a, 0x3d, 0xff}, nrgba(Dark.Text)}, made.Groups)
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

func TestReferencesAndRename(t *testing.T) {
	tests := []struct {
		expression string
		references []string
		renamed    string
	}{
		{"ink", []string{"ink"}, "paper"},
		{`mix(ink, "#ink000", 20%)`, []string{"ink"}, `mix(paper, "#ink000", 20%)`},
		{"mix(inky, ink , 2%)", []string{"inky", "ink"}, "mix(inky, paper , 2%)"},
		{"alpha (ink, 5%)", []string{"ink"}, "alpha (paper, 5%)"},
		{"lighten(syntax.keyword, 5%)", []string{"syntax.keyword"}, "lighten(syntax.keyword, 5%)"},
		{"#abcdef", nil, "#abcdef"},
		{"mix(ink, ", []string{"ink"}, "mix(paper, "},
	}
	for _, test := range tests {
		t.Run(test.expression, func(t *testing.T) {
			assert.Equal(t, test.references, References(test.expression))
			assert.Equal(t, test.renamed, Rename(test.expression, "ink", "paper"))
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

func TestOver(t *testing.T) {
	assert.Equal(t, color.NRGBA{0x80, 0x80, 0x80, 0xff}, Over(color.NRGBA{0xff, 0xff, 0xff, 0x80}, color.NRGBA{0, 0, 0, 0xff}))
	assert.Equal(t, color.NRGBA{0x12, 0x34, 0x56, 0xff}, Over(color.NRGBA{0x12, 0x34, 0x56, 0xff}, color.NRGBA{0, 0, 0, 0xff}))
}

func TestPick(t *testing.T) {
	for _, colour := range []color.NRGBA{{0, 0, 0, 0xff}, {0xff, 0xff, 0xff, 0x80}, {0xff, 0x2a, 0x9d, 0xff}, {0x3f, 0xb9, 0x50, 0x55}, {0x0d, 0x11, 0x17, 0xff}} {
		pick := PickOf(colour)
		assert.Equal(t, colour, pick.Colour(), "round trip %v", colour)
		assert.True(t, pick.Shows())
	}
	grey := PickOf(color.NRGBA{0x80, 0x80, 0x80, 0xff})
	assert.InDelta(t, 0, grey.Chroma, 1e-4)
	assert.Zero(t, grey.Hue, "a grey has no hue")
	assert.False(t, Pick{Lightness: 0.5, Chroma: MaxChroma, Hue: 200, Alpha: 1}.Shows(), "too colourful to show")
	assert.InDelta(t, 120, PickOf(color.NRGBA{0, 0xff, 0, 0xff}).Hue, 30, "green's hue")
}

func TestPickExpression(t *testing.T) {
	ink := PickOf(color.NRGBA{0x40, 0x60, 0x80, 0xff})
	lighter, darker, faint := ink, ink, ink
	lighter.Lightness += 0.08
	darker.Lightness -= 0.125
	faint.Alpha = 0.4
	both := lighter
	both.Alpha = 0.4
	hued := ink
	hued.Hue += 10
	tests := []struct {
		name string
		pick Pick
		from string
		want string
	}{
		{"untouched", ink, "ink", "ink"},
		{"lighter", lighter, "ink", "lighten(ink, 8%)"},
		{"darker", darker, "ink", "darken(ink, 12.5%)"},
		{"fainter", faint, "ink", "alpha(ink, 40%)"},
		{"both", both, "ink", "alpha(lighten(ink, 8%), 40%)"},
		{"hue moved", hued, "ink", Format(hued.Colour())},
		{"from no entry", lighter, "", Format(lighter.Colour())},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, test.pick.Expression(test.from, ink))
		})
	}
	made, err := Make(Dark, Source{Palette: map[string]any{"ink": Format(ink.Colour()), "probe": lighter.Expression("ink", ink)}})
	require.NoError(t, err)
	assert.Equal(t, lighter.Colour(), made.Palette["probe"], "the expression gives the colour picked")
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
	assert.Equal(t, Bold, made.CodeStyle(syntax.Keyword, syntax.Keyword))
	assert.Equal(t, Bold|Italic, made.CodeStyle(syntax.Constant, syntax.Builtin), "a style falls back as a colour does")
	assert.Equal(t, Style(0), made.CodeStyle(syntax.Type, syntax.Builtin), "plain drops the fallback's")
	assert.Nil(t, Dark.Styles, "the base untouched")

	child, err := Make(made, Source{})
	require.NoError(t, err)
	assert.Equal(t, Bold, child.CodeStyle(syntax.Keyword, syntax.Keyword), "styles carry to a theme made from it")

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
	for _, style := range []Style{0, Bold, Italic, Bold | Italic} {
		parsed, err := ParseStyle(FormatStyle(style))
		require.NoError(t, err)
		assert.Equal(t, style, parsed)
	}
}

func TestEffect(t *testing.T) {
	palette := map[string]any{"flame": "#ff8a3d"}
	testCases := []struct {
		name   string
		base   Theme
		effect EffectSource
		want   Effect
	}{
		{"named, at its own strength", Dark, EffectSource{Name: "glow"}, Effect{Name: "glow", Strength: 0.35}},
		{"a strength and a tint from the palette", Dark, EffectSource{Name: "vignette", Strength: "60%", Tint: "darken(flame, 20%)"},
			Effect{Name: "vignette", Strength: 0.6, Tint: color.NRGBA{}}},
		{"the base's, stronger", Retro, EffectSource{Strength: "50%"}, Effect{Name: "scanlines", Strength: 0.5}},
		{"another effect starts afresh", Retro, EffectSource{Name: "grain"}, Effect{Name: "grain", Strength: 0.2}},
		{"none drops the base's", Retro, EffectSource{Name: NoEffect}, Effect{}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			made, err := Make(testCase.base, Source{Palette: palette, Effect: &testCase.effect})
			require.NoError(t, err)
			if testCase.want.Tint != nil {
				// The tint is the colour its expression gives anywhere.
				same, err := Make(Dark, Source{Palette: palette, Colours: map[string]any{"accent": testCase.effect.Tint}})
				require.NoError(t, err)
				assert.Equal(t, same.Accent, made.Effect.Tint)
				testCase.want.Tint, made.Effect.Tint = nil, nil
			}
			assert.Equal(t, testCase.want, made.Effect)
		})
	}
	kept, err := Make(Retro, Source{})
	require.NoError(t, err)
	assert.Equal(t, Retro.Effect, kept.Effect, "a theme made from Retro keeps its scanlines")

	for _, test := range []struct {
		effect  EffectSource
		problem string
	}{
		{EffectSource{Name: "warp"}, "effect.name: warp is not an effect"},
		{EffectSource{Strength: "30%"}, "effect.name: name an effect"},
		{EffectSource{Name: "glow", Strength: "lots"}, "effect.strength:"},
		{EffectSource{Name: "glow", Tint: "smoke"}, "effect.tint:"},
	} {
		_, err := Make(Dark, Source{Effect: &test.effect})
		assert.ErrorContains(t, err, test.problem)
	}
	assert.Equal(t, color.Black, Effect{Name: "vignette"}.Colour())
	assert.Equal(t, color.White, Effect{Name: "glow"}.Colour(), "glow keeps each colour's own light")
}
