package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScopeSlots(t *testing.T) {
	scope := func(first int, last int) Annotation { return Annotation{Scope: true, First: first, Line: last} }
	testCases := []struct {
		name        string
		annotations []Annotation
		want        []int
	}{
		{"apart: the same slot", []Annotation{scope(0, 2), scope(5, 6)}, []int{0, 0}},
		{"overlapping: side by side", []Annotation{scope(0, 4), scope(3, 6)}, []int{0, 1}},
		{"a slot freed is taken again", []Annotation{scope(0, 1), scope(1, 5), scope(3, 3)}, []int{0, 1, 0}},
		{"by first line, not order given", []Annotation{scope(4, 8), scope(0, 5)}, []int{1, 0}},
		{"more than three share the last", []Annotation{scope(0, 9), scope(0, 9), scope(0, 9), scope(0, 9)}, []int{0, 1, 2, 2}},
		{"no scope, no slot", []Annotation{{Line: 3}, scope(0, 1), {Scope: true, Line: -1}}, []int{-1, 0, -1}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, scopeSlots(testCase.annotations))
		})
	}
}

func TestScopeCovers(t *testing.T) {
	newSide := Annotation{Scope: true, First: 2, Line: 4}
	assert.True(t, newSide.covers(3, scopeEither))
	assert.True(t, newSide.covers(3, scopeNew))
	assert.False(t, newSide.covers(3, scopeOld), "the new pane only")
	assert.False(t, newSide.covers(5, scopeEither))
	oldSide := Annotation{Scope: true, First: 2, Line: 2, Old: true}
	assert.True(t, oldSide.covers(2, scopeOld))
	assert.False(t, (Annotation{First: 0, Line: 9}).covers(3, scopeEither), "no scope")
}

func TestScopeStaysUnfolded(t *testing.T) {
	view := newTestView(t, ".............+")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	file := view.file
	view.SetAnnotations(file, []Annotation{{Key: "t", Line: 6, Scope: true, First: 2, Summary: "why"}})
	for line := 2; line <= 6; line++ {
		row := view.rowOfLine(line)
		require.Less(t, row, len(view.rows))
		assert.Equal(t, RowLine, view.rows[row].Kind, "line %d shown, not folded", line)
		assert.Equal(t, line, view.rows[row].Line)
	}
	assert.Equal(t, []int{0}, view.scopeSlot)
}
