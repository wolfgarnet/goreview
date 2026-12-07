package codeview

import (
	"fmt"
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shape names each row: a line by its index ("3" or "1/2" split), "fold",
// or "a<index>" for an annotation's summary and "a<index>:text" for its body.
func shape(rows []Row, split bool) []string {
	var result []string
	for _, row := range rows {
		switch row.Kind {
		case RowFold:
			result = append(result, "fold")
		case RowAnnotation:
			if row.NoteFirst && row.Note == "ana, now:" {
				result = append(result, fmt.Sprintf("a%d=%s", row.Annotation, row.Note))
			} else if row.NoteFirst {
				result = append(result, fmt.Sprintf("a%d", row.Annotation))
			} else {
				result = append(result, fmt.Sprintf("a%d:%s", row.Annotation, row.Note))
			}
		default:
			if split {
				result = append(result, cell(row.Line)+"/"+cell(row.Right))
			} else {
				result = append(result, fmt.Sprint(row.Line))
			}
		}
	}
	return result
}

func TestAddAnnotations(t *testing.T) {
	open := func(annotation Annotation) bool { return annotation.Open }
	testCases := []struct {
		name        string
		pattern     string
		annotations []Annotation
		split       bool
		want        []string
	}{
		{
			name:        "under its line, closed",
			pattern:     ".+.",
			annotations: []Annotation{{Line: 1, Summary: "ana: why?", Body: "why?"}},
			want:        []string{"0", "1", "a0", "2"},
		},
		{
			name:        "open shows the body",
			pattern:     ".+.",
			annotations: []Annotation{{Line: 1, Summary: "ana", Body: "one\ntwo", Open: true}},
			want:        []string{"0", "1", "a0", "a0:one", "a0:two", "2"},
		},
		{
			name:        "open with its own heading",
			pattern:     ".+",
			annotations: []Annotation{{Line: 1, Summary: "ana: why?", OpenSummary: "ana, now:", Body: "why?", Open: true}},
			want:        []string{"0", "1", "a0=ana, now:", "a0:why?"},
		},
		{
			name:        "no line goes on top",
			pattern:     ".+",
			annotations: []Annotation{{Line: 1}, {Line: -1}},
			want:        []string{"a1", "0", "1", "a0"},
		},
		{
			name:        "a line in a fold is kept out of it",
			pattern:     "+..........",
			annotations: []Annotation{{Line: 8}},
			want:        []string{"0", "1", "2", "fold", "8", "a0", "9", "10"},
		},
		{
			name:        "split: under the row that shows the line, on either side",
			pattern:     "-+.",
			annotations: []Annotation{{Line: 0}, {Line: 1}},
			split:       true,
			want:        []string{"0/1", "a0", "a1", "2/2"},
		},
		{
			name:        "split: both annotations on one changed row before the next pair",
			pattern:     "--++",
			annotations: []Annotation{{Line: 3}},
			split:       true,
			want:        []string{"0/2", "1/3", "a0"},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			file := fileFrom(testCase.pattern)
			rows := BuildRows(file, FoldSettings{Context: 2, Minimum: 3}, annotatedLines(testCase.annotations)...)
			if testCase.split {
				rows = SplitRows(rows, file.Diff.Lines)
			}
			rows = AddAnnotations(rows, testCase.annotations, open, 40, 4, testCase.split)
			assert.Equal(t, testCase.want, shape(rows, testCase.split))
		})
	}
}

func TestTargetOnAnAnnotation(t *testing.T) {
	view := newTestView(t, ".+.")
	view.SetLocation(image.Rect(0, 0, 800, 600))
	view.scroll, view.scrollTarget = 0, 0
	view.SetAnnotations(view.file, []Annotation{{Key: "thread:a", Line: 1, Summary: "ana: why?"}})
	require.Equal(t, RowAnnotation, view.rows[2].Kind, "under line 1")

	geometry := view.layout()
	y := geometry.body.Min.Y + int((2-view.scroll+0.5)*view.lineHeight)
	target, ok := view.targetAt(image.Pt(int(geometry.paneCodeX(false))+2, y))
	require.True(t, ok)
	assert.Equal(t, "thread:a", target.Annotation)
	assert.Equal(t, -1, target.Line)
	assert.Equal(t, -1, target.Change)
}
