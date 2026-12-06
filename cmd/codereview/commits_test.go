package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/codereview/session"
)

func TestPickerKeys(t *testing.T) {
	two := []session.Commit{{Hash: "a"}, {Hash: "b"}}
	testCases := []struct {
		name        string
		commitRange session.Range
		want        []string
	}{
		{name: "nothing to pick", commitRange: session.Range{}, want: nil},
		{name: "a single commit is no choice", commitRange: session.Range{Commits: two[:1]}, want: nil},
		{name: "commits", commitRange: session.Range{Commits: two}, want: []string{"", "a", "b"}},
		{name: "one commit and uncommitted work", commitRange: session.Range{Commits: two[:1], Uncommitted: true}, want: []string{"", "a", uncommittedKey}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, pickerKeys(testCase.commitRange))
		})
	}
}

func TestKeepChoice(t *testing.T) {
	keys := []string{"", "a", "b", uncommittedKey}
	assert.Equal(t, 2, keepChoice(keys, "b"), "the commit picked, wherever it is now")
	assert.Equal(t, 3, keepChoice(keys, uncommittedKey))
	assert.Equal(t, 0, keepChoice(keys, "gone"), "a commit no longer in the range falls back to all")
	assert.Equal(t, 0, keepChoice(nil, "a"), "no picker: all")
}
