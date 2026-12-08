package codeview

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/goreview/syntax"
)

func TestLiveThemeFollows(t *testing.T) {
	inUse := DarkTheme
	live := inUse.Live()
	same := func(want color.Color, got color.Color) bool {
		return color.NRGBAModel.Convert(want) == color.NRGBAModel.Convert(got)
	}
	assert.True(t, same(DarkTheme.Background, live.Background))
	assert.True(t, same(DarkTheme.Syntax[syntax.Keyword], live.Syntax[syntax.Keyword]))
	assert.Len(t, live.Groups, len(DarkTheme.Groups))

	inUse = LightTheme
	assert.True(t, same(LightTheme.Background, live.Background), "a field")
	assert.True(t, same(LightTheme.Syntax[syntax.Keyword], live.Syntax[syntax.Keyword]), "code colours")
	assert.True(t, same(LightTheme.Groups[1], live.Groups[1]), "group colours")

	inUse.Groups = LightTheme.Groups[:2]
	assert.True(t, same(LightTheme.Groups[0], live.Groups[2]), "a theme with fewer groups wraps round")
}
