package main

import (
	"github.com/wolfgarnet/goreview/review"
)

// syncViewed marks a file viewed on GitHub when its last change is checked,
// and unmarks it when one is unchecked again, with github.markViewed. It
// unmarks only what it marked, so a file the reviewer marked on GitHub
// stays marked. It runs in the background without blocking: only the
// reviewer sees viewed marks.
func (app *app) syncViewed(file *review.File) {
	pull := app.pull
	if !app.markViewed || pull == nil || pull.opened.Pull.ID == "" || len(file.Changes) == 0 {
		return
	}
	path := file.Diff.Path()
	done := file.Done()
	if done == pull.viewed[path] {
		return
	}
	if pull.viewed == nil {
		pull.viewed = map[string]bool{}
	}
	pull.viewed[path] = done
	if pull.viewing == nil {
		pull.viewing = make(chan error, 64)
	}
	client, id, results := pull.client, pull.opened.Pull.ID, pull.viewing
	go func() { results <- client.MarkViewed(id, path, done) }()
}

// pollViewed reports a viewed mark that failed.
func (app *app) pollViewed() {
	pull := app.pull
	if pull == nil || pull.viewing == nil {
		return
	}
	for {
		select {
		case err := <-pull.viewing:
			if err != nil {
				app.view.Notify("Marking viewed on GitHub failed: " + err.Error())
			}
		default:
			return
		}
	}
}
