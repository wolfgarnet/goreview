package codeview

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe"

	"github.com/wolfgarnet/goreview/review"
)

// hookedView is a view with every host hook set, a change in focus.
func hookedView(t *testing.T) *CodeView {
	view := newTestView(t, "+.+", "-")
	view.OnFind = func() {}
	view.OnBack = func() {}
	view.OnForward = func() {}
	view.OnCopy = func(string, string) {}
	view.OnEditNote = func(*review.File, int) {}
	view.OnNoteSelection = func() {}
	view.OnAsk = func(*review.File, int, string) {}
	view.OnExport = func() {}
	view.OnStepCommit = func(int) {}
	view.OnReload = func() {}
	view.OnPullList = func() {}
	view.OnDescription = func() {}
	view.OnDiscussion = func() {}
	view.OnStepThread = func(int) {}
	view.OnSendReview = func() {}
	view.OnGroups = func(bool) {}
	view.OnGroupZoom = func(int) {}
	view.OnGroupOverview = func() {}
	view.goTo(0, 0)
	return view
}

func actionKeys(actions []pixframe.Action) map[string]bool {
	keys := map[string]bool{}
	for _, action := range actions {
		keys[action.Key] = true
	}
	return keys
}

func TestEveryHelpKeyHasAnAction(t *testing.T) {
	keys := actionKeys(hookedView(t).Actions())
	// The mouse has no action, Escape, Ctrl+Q and ? are the app's, and Shift Shift
	// opens the actions.
	elsewhere := map[string]bool{"right-click": true, "ctrl+click": true, "esc": true, "ctrl+q": true, "shift shift": true, "?": true}
	for _, shown := range help {
		if elsewhere[shown.Key] {
			continue
		}
		for _, key := range strings.Fields(shown.Key) {
			assert.True(t, keys[key], "%q (%s) has no action", key, shown.Label)
		}
	}
}

func TestActionsPossibleNow(t *testing.T) {
	names := func(view *CodeView) map[string]bool {
		found := map[string]bool{}
		for _, action := range view.Actions() {
			found[action.Name] = true
		}
		return found
	}
	view := hookedView(t)
	shown := names(view)
	assert.True(t, shown["Mark reviewed and go to the next"])
	assert.True(t, shown["Show side by side"])
	assert.False(t, shown["Show unified"])
	assert.False(t, shown["Find next"], "nothing searched yet")
	assert.False(t, shown["Write a note on the selection"], "nothing selected")

	view.current = -1
	view.OnSendReview = nil
	view.SetSplit(true)
	shown = names(view)
	assert.False(t, shown["Mark reviewed and go to the next"], "no change in focus")
	assert.False(t, shown["Send the review"], "no hook")
	assert.True(t, shown["Show unified"])
}

func TestActionsRun(t *testing.T) {
	view := hookedView(t)
	for _, action := range view.Actions() {
		if action.Name == "Mark reviewed and go to the next" {
			action.Run()
		}
	}
	assert.True(t, view.file.Checked[0])
	assert.Equal(t, 1, view.current)
}

func TestBrowsingActions(t *testing.T) {
	view := hookedView(t)
	view.OnBrowse = func() {}
	assert.True(t, actionKeys(view.Actions())["B"], "B browses from the review")
	view.Browsing = true
	keys := actionKeys(view.Actions())
	for _, key := range []string{"u", "x", "space", "c", "a", "m", "r", "g", "ctrl+s"} {
		assert.False(t, keys[key], "%s reviews: off while browsing", key)
	}
	assert.True(t, keys["]"], "a commit's change from the history steps its files")
	view.ShowSource(review.Source("a.go", "package a"))
	assert.False(t, actionKeys(view.Actions())["]"], "a file browsed has none")
	for _, key := range []string{"/", "alt+←", "home", "B"} {
		assert.True(t, keys[key], "%s reads: on while browsing", key)
	}
}
