package codeview

import "github.com/wolfgarnet/pixframe"

// Actions are the view's actions possible now: those needing a file, a
// change in focus, a selection or a host hook are left out without one.
// The view's keys call the same methods, so an action and its key agree.
func (view *CodeView) Actions() []pixframe.Action {
	var actions []pixframe.Action
	add := func(possible bool, name string, key string, run func()) {
		if possible {
			actions = append(actions, pixframe.Action{Name: name, Key: key, Run: run})
		}
	}
	hasFile := view.file != nil
	inFocus := hasFile && view.current >= 0
	selected := hasFile && !view.selection.Empty()
	if view.Browsing {
		return view.browseActions(hasFile, selected)
	}

	add(hasFile, "Next change", "n", func() { view.StepChange(1) })
	add(hasFile, "Previous change", "N", func() { view.StepChange(-1) })
	add(hasFile, "Next unreviewed change", "u", view.StepUnreviewed)
	add(inFocus, "Mark reviewed and go to the next", "x", view.ReviewAndNext)
	add(inFocus, "Toggle the change reviewed", "space", view.ToggleCurrent)
	add(hasFile, "Toggle the whole file reviewed", "shift+space", func() { view.ToggleFile(view.file) })
	add(hasFile, "Next file", "]", func() { view.StepFile(1) })
	add(hasFile, "Previous file", "[", func() { view.StepFile(-1) })
	add(hasFile, "Open or close all folds", "e", view.ToggleAllFolds)
	add(hasFile, "Open or close all threads and messages", "t", view.ToggleAllAnnotations)
	add(hasFile && !view.split, "Show side by side", "s", func() { view.SetSplit(true) })
	add(hasFile && view.split, "Show unified", "s", func() { view.SetSplit(false) })
	add(hasFile, "Go to the top of the file", "home", view.ScrollToTop)
	add(hasFile, "Go to the end of the file", "end", view.ScrollToEnd)
	add(hasFile && view.OnFind != nil, "Find in this file", "/", view.OnFind)
	searched := view.search != "" || view.lastSearch != ""
	add(hasFile && searched, "Find next", "F3", func() { view.FindAgain(1) })
	add(hasFile && searched, "Find previous", "shift+F3", func() { view.FindAgain(-1) })
	add(view.OnBack != nil, "Go back", "alt+←", view.OnBack)
	add(view.OnForward != nil, "Go forward", "alt+→", view.OnForward)
	add(selected && view.OnCopy != nil, "Copy the selection", "ctrl+c", view.copy)
	add(inFocus && !selected && view.OnCopy != nil, "Copy the change", "ctrl+c", view.copy)
	add(inFocus && view.OnCopy != nil, "Copy the change as Markdown", "ctrl+shift+c", view.copyChangeMarkdown)
	add(selected && view.OnNoteSelection != nil, "Write a note on the selection", "c", view.OnNoteSelection)
	add(inFocus && view.OnEditNote != nil, "Write a note on the change", "c", func() { view.OnEditNote(view.file, view.current) })
	add(inFocus && view.OnAsk != nil, "Ask AI about the change", "a", func() { view.OnAsk(view.file, view.current, view.SelectedText()) })
	add(view.OnExport != nil, "Export notes as Markdown", "m", view.OnExport)
	add(view.OnGroups != nil, "Show changes by group or by file", "g", func() { view.OnGroups(false) })
	add(view.OnGroups != nil, "Group changes by what they do (AI)", "G", func() { view.OnGroups(true) })
	add(view.OnActivity != nil, "Activity: who did what, over time", "A", view.OnActivity)
	add(view.OnFilesByPackage != nil, "List files by package or in one list", "P", view.OnFilesByPackage)
	add(view.OnBrowse != nil, "Browse the repository", "B", view.OnBrowse)
	add(view.OnGroupOverview != nil, "Overview of the groups", "o", view.OnGroupOverview)
	add(view.OnGroupZoom != nil, "Broader groups (zoom out)", "-", func() { view.OnGroupZoom(-1) })
	add(view.OnGroupZoom != nil, "Finer groups (zoom in)", "+", func() { view.OnGroupZoom(1) })
	add(view.OnStepCommit != nil, "Previous commit", "<", func() { view.OnStepCommit(-1) })
	add(view.OnStepCommit != nil, "Next commit", ">", func() { view.OnStepCommit(1) })
	add(view.OnReload != nil, "Reload the review", "r", view.OnReload)
	add(view.OnPullList != nil, "List pull requests", "p", view.OnPullList)
	add(view.OnDescription != nil, "Show the pull request's description", "i", view.OnDescription)
	add(view.OnDiscussion != nil, "Show the discussion", "d", view.OnDiscussion)
	add(view.OnStepThread != nil, "Next unresolved thread", ".", func() { view.OnStepThread(1) })
	add(view.OnStepThread != nil, "Previous unresolved thread", ",", func() { view.OnStepThread(-1) })
	add(view.OnSendReview != nil, "Send the review", "ctrl+s", view.OnSendReview)
	return actions
}

// browseActions are the actions while browsing: no review.
func (view *CodeView) browseActions(hasFile bool, selected bool) []pixframe.Action {
	var actions []pixframe.Action
	collect := func(possible bool, name string, key string, run func()) {
		if possible {
			actions = append(actions, pixframe.Action{Name: name, Key: key, Run: run})
		}
	}
	collect(hasFile, "Go to the top of the file", "home", view.ScrollToTop)
	collect(hasFile, "Go to the end of the file", "end", view.ScrollToEnd)
	collect(hasFile && view.OnFind != nil, "Find in this file", "/", view.OnFind)
	searched := view.search != "" || view.lastSearch != ""
	collect(hasFile && searched, "Find next", "F3", func() { view.FindAgain(1) })
	collect(hasFile && searched, "Find previous", "shift+F3", func() { view.FindAgain(-1) })
	collect(view.OnBack != nil, "Go back", "alt+←", view.OnBack)
	collect(view.OnForward != nil, "Go forward", "alt+→", view.OnForward)
	collect(selected && view.OnCopy != nil, "Copy the selection", "ctrl+c", view.copy)
	collect(view.OnActivity != nil, "Activity: who did what, over time", "A", view.OnActivity)
	collect(view.OnHistory != nil, "History of the branch", "L", func() { view.OnHistory(false) })
	collect(view.OnHistory != nil, "History of the file or folder picked", "F", func() { view.OnHistory(true) })
	collect(view.OnBlame != nil && hasFile && view.InSource(), "Show or hide who changed each line (blame)", "b", view.OnBlame)
	inCommit := hasFile && !view.InSource()
	collect(inCommit, "Next change", "n", func() { view.StepChange(1) })
	collect(inCommit, "Previous change", "N", func() { view.StepChange(-1) })
	collect(inCommit, "Next file", "]", func() { view.StepFile(1) })
	collect(inCommit, "Previous file", "[", func() { view.StepFile(-1) })
	collect(view.OnStepCommit != nil, "Previous commit", "<", func() { view.OnStepCommit(-1) })
	collect(view.OnStepCommit != nil, "Next commit", ">", func() { view.OnStepCommit(1) })
	collect(view.OnBrowse != nil, "Back to the review", "B", view.OnBrowse)
	return actions
}

// StepChange goes to the next change (1) or the previous (-1), across files.
func (view *CodeView) StepChange(direction int) { view.step(direction, false) }

// StepUnreviewed goes to the next change not checked yet.
func (view *CodeView) StepUnreviewed() { view.step(1, true) }

// ReviewAndNext checks the change in focus and goes to the next unchecked.
func (view *CodeView) ReviewAndNext() {
	if view.current >= 0 {
		view.setChecked(view.current, true)
		view.step(1, true)
	}
}

// StepFile shows the next file (1) or the previous (-1), wrapping round.
func (view *CodeView) StepFile(direction int) { view.stepFile(direction) }

// ToggleAllFolds opens every fold, or closes them all when none is closed.
func (view *CodeView) ToggleAllFolds() { view.toggleAllFolds() }

// ToggleAllAnnotations opens or closes every thread and message in the file.
func (view *CodeView) ToggleAllAnnotations() { view.toggleAllAnnotations() }

// ScrollToTop and ScrollToEnd scroll to the file's first or last row.
func (view *CodeView) ScrollToTop() { view.scrollTarget = 0 }

func (view *CodeView) ScrollToEnd() { view.scrollTarget = float64(len(view.rows)) }
