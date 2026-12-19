package codeview

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/review"
)

func newTestView(t *testing.T, patterns ...string) *CodeView {
	t.Helper()
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	var files []*diff.File
	for _, pattern := range patterns {
		files = append(files, fileFrom(pattern).Diff)
	}
	view := New(review.New(files), &text.GoTextFace{Source: source, Size: 14}, 1, DefaultSettings)
	view.ShowFile(0)
	return view
}

type position struct {
	file   int
	change int
}

func TestStep(t *testing.T) {
	testCases := []struct {
		name      string
		patterns  []string
		checked   []position
		start     position
		direction int
		unchecked bool
		want      position
	}{
		{name: "next change in the same file", patterns: []string{"+.+"}, start: position{0, 0}, direction: 1, want: position{0, 1}},
		{name: "next crosses into the next file", patterns: []string{"+", "..+"}, start: position{0, 0}, direction: 1, want: position{1, 0}},
		{name: "files without changes are skipped", patterns: []string{"+", "...", "-"}, start: position{0, 0}, direction: 1, want: position{2, 0}},
		{name: "previous crosses back to the last change", patterns: []string{"+.+", "-"}, start: position{1, 0}, direction: -1, want: position{0, 1}},
		{name: "next wraps from the last file", patterns: []string{"+", "-"}, start: position{1, 0}, direction: 1, want: position{0, 0}},
		{
			name: "unreviewed skips checked changes", patterns: []string{"+.+.+"},
			checked: []position{{0, 1}}, start: position{0, 0}, direction: 1, unchecked: true, want: position{0, 2},
		},
		{
			name: "unreviewed stays put when everything else is checked", patterns: []string{"+.+"},
			checked: []position{{0, 0}, {0, 1}}, start: position{0, 0}, direction: 1, unchecked: true, want: position{0, 0},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			view := newTestView(t, testCase.patterns...)
			for _, checked := range testCase.checked {
				view.review.Files[checked.file].Checked[checked.change] = true
			}
			view.goTo(testCase.start.file, testCase.start.change)

			view.step(testCase.direction, testCase.unchecked)

			assert.Equal(t, testCase.want, position{view.FileIndex(), view.current})
		})
	}
}

func TestShownFileIsReported(t *testing.T) {
	view := newTestView(t, "+", "-")
	var shown []int
	view.OnFileShown = func(index int) { shown = append(shown, index) }

	view.step(1, false)

	assert.Equal(t, []int{1}, shown)
}

// reviewOf builds a review from (path, pattern) pairs.
func reviewOf(pairs ...string) *review.Review {
	var files []*diff.File
	for index := 0; index < len(pairs); index += 2 {
		file := fileFrom(pairs[index+1]).Diff
		file.OldPath, file.NewPath = pairs[index], pairs[index]
		files = append(files, file)
	}
	return review.New(files)
}

func TestSetReviewKeepsThePlace(t *testing.T) {
	testCases := []struct {
		name       string
		before     []string
		start      position
		after      []string
		wantPath   string
		wantChange int
	}{
		{
			name:   "same file and change, after a file was added in front",
			before: []string{"b.go", "+.+.+"}, start: position{0, 2},
			after:    []string{"a.go", "+", "b.go", "+.+.+"},
			wantPath: "b.go", wantChange: 2,
		},
		{
			name:   "the change moved within the file",
			before: []string{"b.go", "..+.-"}, start: position{0, 1},
			after:    []string{"b.go", "+....+..-"},
			wantPath: "b.go", wantChange: -1,
		},
		{
			name:   "the file went away: the one now at its position",
			before: []string{"a.go", "+", "b.go", "+", "c.go", "+"}, start: position{1, 0},
			after:    []string{"a.go", "+", "c.go", "+"},
			wantPath: "c.go", wantChange: 0,
		},
		{
			name:   "the last file went away: the new last one",
			before: []string{"a.go", "+", "b.go", "+"}, start: position{1, 0},
			after:    []string{"a.go", "+"},
			wantPath: "a.go", wantChange: 0,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			view := newTestView(t, "+")
			view.SetReview(reviewOf(testCase.before...))
			view.goTo(testCase.start.file, testCase.start.change)
			var shown []int
			view.OnFileShown = func(index int) { shown = append(shown, index) }

			view.SetReview(reviewOf(testCase.after...))

			require.NotNil(t, view.file)
			assert.Equal(t, testCase.wantPath, view.file.Diff.Path())
			assert.Equal(t, []int{view.FileIndex()}, shown, "the host's list is told where the view is")
			if testCase.wantChange >= 0 {
				assert.Equal(t, testCase.wantChange, view.current)
			}
		})
	}
}

func TestSetReviewWithNoFiles(t *testing.T) {
	view := newTestView(t, "+")
	view.SetReview(review.New(nil))
	assert.Nil(t, view.file)
	assert.Equal(t, -1, view.FileIndex())
}

func TestChangeAt(t *testing.T) {
	view := newTestView(t, "+..-")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	view.Refresh()
	body := view.layout().body
	rowY := func(row int) int { return body.Min.Y + int(float64(row)*view.lineHeight+view.lineHeight/2) }

	testCases := []struct {
		name       string
		point      image.Point
		wantOK     bool
		wantChange int
	}{
		{name: "first change", point: image.Pt(body.Min.X+300, rowY(0)), wantOK: true, wantChange: 0},
		{name: "unchanged line", point: image.Pt(body.Min.X+300, rowY(1)), wantOK: false},
		{name: "second change", point: image.Pt(body.Min.X+300, rowY(3)), wantOK: true, wantChange: 1},
		{name: "below the last row", point: image.Pt(body.Min.X+300, rowY(10)), wantOK: false},
		{name: "in the header", point: image.Pt(body.Min.X+300, body.Min.Y-2), wantOK: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file, change, ok := view.ChangeAt(testCase.point)
			assert.Equal(t, testCase.wantOK, ok)
			if testCase.wantOK {
				assert.Same(t, view.file, file)
				assert.Equal(t, testCase.wantChange, change)
			}
		})
	}
}

func TestCopy(t *testing.T) {
	view := newTestView(t, "+..-")
	var copied, described string
	view.OnCopy = func(text string, description string) { copied, described = text, description }

	view.current = 1
	view.copy()
	assert.Equal(t, "-", copied, "nothing selected: the change in focus")
	assert.Equal(t, "change (1 line)", described)

	view.selection = Selection{Anchor: Position{0, 0}, Head: Position{2, 1}}
	view.copy()
	assert.Equal(t, "+\n.\n.", copied)
	assert.Equal(t, "selection (3 lines)", described)

	view.Refresh()
	assert.True(t, view.selection.Empty(), "rebuilding the rows clears the selection")
}

func TestCopyChangeMarkdown(t *testing.T) {
	view := newTestView(t, "+..-")
	var copied, described string
	view.OnCopy = func(text string, description string) { copied, described = text, description }
	view.current = 0
	view.file.Notes[0] = "why?"

	view.copyChangeMarkdown()

	assert.Equal(t, export.Change(view.file, 0), copied)
	assert.Contains(t, copied, "> why?")
	assert.Equal(t, "change and note as Markdown", described)
}

func TestToggleCurrent(t *testing.T) {
	testCases := []struct {
		name        string
		patterns    []string
		checked     []position
		start       position
		wantChecked bool
		want        position
	}{
		{name: "checking goes to the next unchecked", patterns: []string{"+.+.+"}, checked: []position{{0, 1}}, start: position{0, 0}, wantChecked: true, want: position{0, 2}},
		{name: "into the next file", patterns: []string{"+", "..+"}, start: position{0, 0}, wantChecked: true, want: position{1, 0}},
		{name: "unchecking stays", patterns: []string{"+.+"}, checked: []position{{0, 0}}, start: position{0, 0}, wantChecked: false, want: position{0, 0}},
		{name: "the last one checked stays", patterns: []string{"+.+"}, checked: []position{{0, 1}}, start: position{0, 0}, wantChecked: true, want: position{0, 0}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			view := newTestView(t, testCase.patterns...)
			for _, checked := range testCase.checked {
				view.review.Files[checked.file].Checked[checked.change] = true
			}
			view.goTo(testCase.start.file, testCase.start.change)
			view.ToggleCurrent()
			assert.Equal(t, testCase.wantChecked, view.review.Files[testCase.start.file].Checked[testCase.start.change])
			assert.Equal(t, testCase.want, position{view.fileIndex, view.current})
		})
	}
}

func TestShowSourceTop(t *testing.T) {
	view := newTestView(t, "+")
	view.SetLocation(image.Rect(0, 0, 800, 200))
	lines := make([]string, 200)
	for index := range lines {
		lines[index] = "line"
	}
	source := review.Source("long.go", strings.Join(lines, "\n"))
	view.ShowSourceTop(source, 120)
	assert.True(t, view.InSource())
	assert.Equal(t, 120, view.TopLine(), "the line asked for at the top")
	view.ShowSourceTop(source, 999)
	assert.Equal(t, 120, view.TopLine(), "a line past the end: the view stays")
}

func TestRestoreAcrossReviews(t *testing.T) {
	view := newTestView(t, "+", "-")
	view.Browsing = true
	first := view.Review()
	view.ShowFile(1)
	place := view.Place()
	second := newTestView(t, "+").Review()
	view.SetReview(second)
	require.Same(t, second, view.Review())
	view.Restore(place)
	assert.Same(t, first, view.Review(), "a place goes back to its own review")
	assert.Equal(t, 1, view.FileIndex())
}
