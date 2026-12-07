package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMenuNextSkipsSeparators(t *testing.T) {
	open := &menu{items: []MenuItem{{Label: "a"}, {Separator: true}, {Label: "b"}, {Label: "c"}}}
	tests := []struct {
		from      int
		direction int
		want      int
	}{
		{-1, 1, 0},
		{0, 1, 2},
		{2, -1, 0},
		{3, 1, 0},
		{0, -1, 3},
	}
	for _, test := range tests {
		assert.Equal(t, test.want, open.next(test.from, test.direction), "from %d by %d", test.from, test.direction)
	}
}

// pointOnLine is a screen point over a diff line's code.
func pointOnLine(view *CodeView, line int) image.Point {
	geometry := view.layout()
	row := view.rowOfLine(line)
	y := geometry.body.Min.Y + int((float64(row)-view.scroll+0.5)*view.lineHeight)
	return image.Pt(int(geometry.paneCodeX(false))+2, y)
}

func TestTargetAt(t *testing.T) {
	view := newTestView(t, "..+..")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	view.scroll, view.scrollTarget = 0, 0 // focused before it had a size

	target, ok := view.targetAt(pointOnLine(view, 2))
	require.True(t, ok)
	assert.Equal(t, 2, target.Line)
	assert.Equal(t, 0, target.Change, "the added line is change 0")

	target, ok = view.targetAt(pointOnLine(view, 0))
	require.True(t, ok)
	assert.Equal(t, -1, target.Change, "an unchanged line is no change")

	_, ok = view.targetAt(image.Pt(5, 599))
	assert.False(t, ok, "outside the code")
}

func TestOpenMenu(t *testing.T) {
	view := newTestView(t, "+..+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	var asked Target
	view.OnContextMenu = func(target Target) []MenuItem {
		asked = target
		if target.Change < 0 {
			return nil
		}
		return []MenuItem{{Separator: true}, {Label: "Explain"}}
	}

	view.openMenu(Target{File: view.file, Line: 0, Change: -1}, image.Pt(10, 10), true)
	assert.False(t, view.MenuOpen(), "no entries, no menu")

	view.current = 0
	view.openMenu(Target{File: view.file, Line: 3, Change: 1}, image.Pt(10, 10), true)
	require.True(t, view.MenuOpen())
	assert.Equal(t, 1, asked.Change)
	assert.Equal(t, 1, view.current, "the change right-clicked comes into focus")
	assert.Equal(t, 1, view.menu.selected, "the first entry that isn't a separator")
}

func TestRunMenuItemClosesFirst(t *testing.T) {
	view := newTestView(t, "+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	openWhenRun := true
	view.OnContextMenu = func(target Target) []MenuItem {
		return []MenuItem{{Label: "Run", Action: func() { openWhenRun = view.MenuOpen() }}, {Separator: true}}
	}
	view.openMenu(Target{File: view.file, Change: 0}, image.Pt(10, 10), false)

	view.runMenuItem(1)
	assert.True(t, view.MenuOpen(), "a separator runs nothing")
	view.runMenuItem(0)
	assert.False(t, view.MenuOpen())
	assert.False(t, openWhenRun, "the action finds the menu closed")
}

func TestMenuStaysInTheView(t *testing.T) {
	view := newTestView(t, "+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	view.OnContextMenu = func(target Target) []MenuItem {
		return []MenuItem{{Label: "Explain this change"}, {Label: "Copy as Markdown", Hint: "Ctrl+Shift+C"}}
	}

	view.openMenu(Target{File: view.file, Change: 0}, image.Pt(100, 100), false)
	geometry := view.menuGeometry()
	assert.Equal(t, image.Pt(100, 100), geometry.rect.Min, "opens at the point")
	assert.Len(t, geometry.entries, 2)

	view.openMenu(Target{File: view.file, Change: 0}, image.Pt(795, 595), false)
	geometry = view.menuGeometry()
	assert.True(t, geometry.rect.In(image.Rect(0, 0, 800, 600)), "flipped left and up: %v", geometry.rect)
	assert.Equal(t, 795, geometry.rect.Max.X)
	assert.Equal(t, 595, geometry.rect.Max.Y)
}
