package main

import (
	"fmt"
	"sort"

	"github.com/wolfgarnet/goreview/github"
)

// keeps says whether the panel's filters keep an entry of the discussion.
func (panel *discussionPanel) keeps(entry *discussionEntry) bool {
	if panel.unresolvedOnly && (entry.thread == nil || entry.thread.Resolved) {
		return false
	}
	return !panel.hideBots || !entry.byBot()
}

// byBot says whether a bot wrote an entry, or started its thread.
func (entry *discussionEntry) byBot() bool {
	switch {
	case entry.comment != nil:
		return entry.comment.Bot
	case entry.review != nil:
		return entry.review.Bot
	case entry.thread != nil:
		return threadByBot(*entry.thread)
	}
	return false
}

func threadByBot(thread github.Thread) bool {
	return len(thread.Comments) > 0 && thread.Comments[0].Bot
}

// unresolvedThreads are the threads to step through, in reading order:
// the review's files in order, each by line (a thread whose line is gone
// first, as it shows at the top), then threads in files outside the review
// by path and line. Bots' threads are left out while the panel hides them.
func (app *app) unresolvedThreads() []github.Thread {
	pull := app.pull
	hideBots := app.discussion != nil && app.discussion.hideBots
	wanted := func(thread github.Thread) bool {
		return !thread.Resolved && !(hideBots && threadByBot(thread))
	}
	var threads []github.Thread
	inReview := map[string]bool{}
	for _, file := range app.view.Review().Files {
		inReview[file.Diff.Path()] = true
		placed := append([]placedThread(nil), pull.placed[file]...)
		sort.SliceStable(placed, func(first int, second int) bool { return placed[first].line < placed[second].line })
		for _, one := range placed {
			if wanted(one.thread) {
				threads = append(threads, one.thread)
			}
		}
	}
	var outside []github.Thread
	for _, thread := range pull.discussion.Threads {
		if !inReview[thread.Path] && wanted(thread) {
			outside = append(outside, thread)
		}
	}
	sort.SliceStable(outside, func(first int, second int) bool {
		if outside[first].Path != outside[second].Path {
			return outside[first].Path < outside[second].Path
		}
		return outside[first].Line < outside[second].Line
	})
	return append(threads, outside...)
}

// stepThread goes to the next or previous unresolved thread after the one
// last stepped to, wrapping round, and selects it in the panel when open.
func (app *app) stepThread(direction int) {
	pull := app.pull
	if pull == nil || !pull.hasDiscussion {
		app.notices.Notify("No pull request discussion to step through")
		return
	}
	threads := app.unresolvedThreads()
	if len(threads) == 0 {
		app.notices.Notify("No unresolved threads")
		return
	}
	at := -1
	for index, thread := range threads {
		if thread.ID == pull.stepped {
			at = index
		}
	}
	switch {
	case at < 0 && direction < 0:
		at = len(threads) - 1
	case at < 0:
		at = 0
	default:
		at = (at + direction + len(threads)) % len(threads)
	}
	thread := threads[at]
	pull.stepped = thread.ID
	app.notices.Notify(fmt.Sprintf("Unresolved thread %d of %d · %s", at+1, len(threads), threadPlace(&thread)))
	app.goToThread(&thread)
	if app.discussionOpen() {
		app.selectStepped(thread.ID)
	}
}

// selectStepped selects a thread stepped to in the panel, showing it in
// full, without going to it again.
func (app *app) selectStepped(id string) {
	panel := app.discussion
	for _, found := range panel.entries {
		entry := found.(*discussionEntry)
		if entry.thread == nil || entry.thread.ID != id {
			continue
		}
		if panel.list.SelectedEntry() != entry {
			// Selecting another entry fires its event; one already
			// selected fires none, and nothing need be skipped.
			panel.stepped = entry
			panel.list.SetSelectedEntry(entry)
		}
		app.showDetail(entry)
		return
	}
}
