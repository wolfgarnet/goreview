package main

import (
	"github.com/wolfgarnet/goreview/review"
)

// viewMarks are the viewed marks goreview puts on a pull request's files.
// Marks go to GitHub one at a time, so they arrive in the order they were
// made; a file toggled while its mark is on the way gets one more mark,
// with the reviewer's last wish.
type viewMarks struct {
	// want is each file's mark as its checks have it, sent what GitHub was
	// last told, by path. A file in neither was never marked by goreview.
	want map[string]bool
	sent map[string]bool
	// queue are the paths to send, oldest first.
	queue []string
	// sending is the path on its way, "" for none, with the mark sent;
	// done delivers its error.
	sending     string
	sendingMark bool
	done        chan error
}

// syncViewed marks a file viewed on GitHub when its last change is checked,
// and unmarks it when one is unchecked again, with github.markViewed. It
// unmarks only what it marked, so a file the reviewer marked on GitHub
// stays marked. It runs in the background without blocking: only the
// reviewer sees viewed marks.
//
// A mark says the whole file was reviewed, so it is made only when the
// whole pull request is on show: not with one commit picked, nor for a
// pull request found for a local diff, which may not be its diff.
func (app *app) syncViewed(file *review.File) {
	pull := app.pull
	if !app.markViewed || pull == nil || pull.opened.Pull.ID == "" || pull.detected ||
		len(file.Changes) == 0 || app.loader == nil || len(app.loader.Selected) > 0 {
		return
	}
	marks := &pull.viewed
	if marks.want == nil {
		marks.want, marks.sent, marks.done = map[string]bool{}, map[string]bool{}, make(chan error, 1)
	}
	path := file.Diff.Path()
	done := file.Done()
	if done == marks.want[path] {
		return
	}
	marks.want[path] = done
	app.queueViewed(path)
	app.sendViewed()
}

// queueViewed puts a path in the queue, once.
func (app *app) queueViewed(path string) {
	marks := &app.pull.viewed
	for _, queued := range marks.queue {
		if queued == path {
			return
		}
	}
	marks.queue = append(marks.queue, path)
}

// sendViewed sends the next mark GitHub doesn't have yet, unless one is on
// its way.
func (app *app) sendViewed() {
	pull := app.pull
	marks := &pull.viewed
	for marks.sending == "" && len(marks.queue) > 0 {
		path := marks.queue[0]
		marks.queue = marks.queue[1:]
		mark := marks.want[path]
		if mark == marks.sent[path] {
			continue // toggled back before it went
		}
		marks.sending, marks.sendingMark = path, mark
		client, id, done := pull.client, pull.opened.Pull.ID, marks.done
		go func() { done <- client.MarkViewed(id, path, mark) }()
	}
}

// pollViewed takes the mark on its way, once it is done, and sends the
// next. A mark that failed is reported, and taken as not made: the next
// check or uncheck of its file tries again.
func (app *app) pollViewed() {
	pull := app.pull
	if pull == nil || pull.viewed.sending == "" {
		return
	}
	marks := &pull.viewed
	select {
	case err := <-marks.done:
		path := marks.sending
		marks.sending = ""
		if err != nil {
			marks.want[path] = marks.sent[path]
			app.notices.Notify("Marking viewed on GitHub failed: " + err.Error())
		} else {
			marks.sent[path] = marks.sendingMark
			if marks.want[path] != marks.sent[path] {
				app.queueViewed(path)
			}
		}
		app.sendViewed()
	default:
	}
}
