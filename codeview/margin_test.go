package codeview

import (
	"image"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/review"
)

func TestMargin(t *testing.T) {
	view := newTestView(t, "+")
	view.SetLocation(image.Rect(0, 0, 800, 400))
	source := review.Source("a.go", strings.Repeat("line\n", 10))
	view.ShowSource(source)
	before := view.layout().codeX

	margin := &Margin{Width: 20, Lines: map[int]MarginLine{}}
	for number := 1; number <= 10; number++ {
		key := map[bool]string{true: "old", false: "new"}[number <= 4]
		margin.Lines[number] = MarginLine{Text: key + " commit", Key: key}
	}
	view.SetMargin(source, margin)
	geometry := view.layout()
	assert.Greater(t, geometry.codeX, before+19*view.characterWidth, "the code moves right of the margin")
	assert.Same(t, source, view.MarginFile())

	var hovered []string
	var clicked []int
	view.OnMarginHover = func(key string) { hovered = append(hovered, key) }
	view.OnMarginClick = func(key string, line int) { clicked = append(clicked, line) }
	row := func(index int) image.Point {
		return image.Pt(int(geometry.marginX)+5, geometry.body.Min.Y+int((float64(index)+0.5)*view.lineHeight))
	}
	view.handleMarginMouse(row(1), geometry, false)
	view.handleMarginMouse(row(2), geometry, false)
	view.handleMarginMouse(row(6), geometry, false)
	assert.Equal(t, []string{"old", "new"}, hovered, "told once per run")
	view.handleMarginMouse(image.Pt(int(geometry.codeX)+5, row(6).Y), geometry, false)
	assert.Equal(t, "", hovered[len(hovered)-1], "and told when the mouse leaves")
	hovered = nil
	require.True(t, view.handleMarginMouse(row(6), geometry, true), "a click on the margin is its own")
	assert.Equal(t, []string{"new"}, hovered)
	assert.Equal(t, []int{7}, clicked, "with the line's number")
	assert.False(t, view.handleMarginMouse(image.Pt(int(geometry.codeX)+5, row(6).Y), geometry, true), "a click on the code is not")

	view.ShowSource(review.Source("b.go", "other\n"))
	assert.False(t, view.marginShown(), "another file: no margin")
	assert.InDelta(t, before, view.layout().codeX, 0.01)
}
