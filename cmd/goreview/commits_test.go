package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/goreview/session"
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
		{name: "since last review comes after all", commitRange: session.Range{Commits: two, Since: "s"}, want: []string{"", sinceKey, "a", "b"}},
		{name: "since last review makes one commit a choice", commitRange: session.Range{Commits: two[:1], Since: "s"}, want: []string{"", sinceKey, "a"}},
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

func TestWhen(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	tests := []struct {
		age  time.Duration
		want string
	}{
		{10 * time.Second, "just now"},
		{5 * time.Minute, "5 min ago"},
		{3*time.Hour + 20*time.Minute, "3 h ago"},
		{30 * time.Hour, "yesterday"},
		{4 * 24 * time.Hour, "4 days ago"},
		{30 * 24 * time.Hour, "7 Nov"},
		{400 * 24 * time.Hour, "2 Nov 2025"},
		{-time.Hour, "just now"}, // a clock ahead of this one
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			assert.Equal(t, test.want, when(now.Add(-test.age), now))
		})
	}
}
