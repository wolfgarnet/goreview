package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFitLabel(t *testing.T) {
	testCases := []struct {
		name          string
		label         string
		positions     []int
		columns       int
		mode          int
		prefix        int
		want          string
		wantPositions []int
	}{
		{"fits", "Next file", []int{0}, 20, fitEnd, 0, "Next file", []int{0}},
		{"end cut", "Open or close all threads", []int{0, 20}, 10, fitEnd, 0, "Open or c…", []int{0}},
		{"start cut keeps the name", "codeview/deep/rows.go", []int{14, 15}, 10, fitStart, 0, "…p/rows.go", []int{3, 4}},
		{"match in sight: end cut", "a.go:1  fetch it all and then some", []int{8, 9}, 20, fitMatch, 8, "a.go:1  fetch it al…", []int{8, 9}},
		{
			"match past the cut: the text from before it", "a.go:1  " + "aaaaaaaaaaaaaaaaaaaa fetch bbbbbbbbbbbbbbb", []int{29, 30}, 30, fitMatch, 8,
			"a.go:1  …aaaaaaa fetch bbbbbb…", []int{17, 18},
		},
		{
			"match near the end", "a.go:1  " + "aaaaaaaaaaaaaaaaaaaaaaaaaaaa fetch", []int{37}, 24, fitMatch, 8,
			"a.go:1  …aaaaaaaaa fetch", []int{19},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			shown, positions := fitLabel(testCase.label, testCase.positions, testCase.columns, testCase.mode, testCase.prefix)
			assert.Equal(t, testCase.want, shown)
			assert.LessOrEqual(t, len([]rune(shown)), testCase.columns)
			if testCase.wantPositions != nil {
				assert.Equal(t, testCase.wantPositions, positions)
			}
		})
	}
}
