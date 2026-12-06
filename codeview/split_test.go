package codeview

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
)

func TestSplitLayout(t *testing.T) {
	view := newTestView(t, ".-+.")
	view.SetLocation(image.Rect(0, 0, 3000, 400))

	view.SetSplit(true)
	require.True(t, view.splitRows, "wide enough to split")
	assert.Equal(t, "split", view.layoutLabel())
	assert.Equal(t, view.rowOfLine(1), view.rowOfLine(2), "the removed line sits beside the added one")
	assert.Equal(t, 1, view.changeRow[0])
	geometry := view.layout()
	assert.True(t, geometry.split)
	assert.Greater(t, geometry.rightCodeX, geometry.dividerX)
	assert.Greater(t, geometry.dividerX, geometry.codeX)

	view.SetSplit(false)
	assert.False(t, view.splitRows)
	assert.Equal(t, "", view.layoutLabel())
	assert.NotEqual(t, view.rowOfLine(1), view.rowOfLine(2))
}

func TestSplitFallsBackToUnified(t *testing.T) {
	t.Run("narrow window", func(t *testing.T) {
		view := newTestView(t, ".-+.")
		view.SetLocation(image.Rect(0, 0, 3000, 400))
		view.SetSplit(true)
		require.True(t, view.splitRows)

		view.SetLocation(image.Rect(0, 0, 600, 400))
		assert.False(t, view.wantSplit())
		view.relayout()
		assert.False(t, view.splitRows)
		assert.Equal(t, "too narrow to split", view.layoutLabel())
	})

	t.Run("added file", func(t *testing.T) {
		view := newTestView(t, "++")
		view.file.Diff.Status = diff.AddedFile
		view.SetLocation(image.Rect(0, 0, 3000, 400))
		view.SetSplit(true)
		assert.False(t, view.splitRows)
		assert.Equal(t, "", view.layoutLabel(), "plain to see; nothing to explain")
	})
}

func TestSplitSearchRevealsTheRightSide(t *testing.T) {
	view := newTestView(t, "-+....................+")
	view.SetLocation(image.Rect(0, 0, 3000, 400))
	view.file.Diff.Lines[22].Text = "needle"
	view.SetSplit(true)

	view.SetSearch("needle")

	row := view.rowOfLine(22)
	assert.Equal(t, RowLine, view.rows[row].Kind, "the fold hiding the match opened")
	assert.Equal(t, 22, view.rows[row].Right)
	assert.Equal(t, -1, view.rows[row].Line)
}
