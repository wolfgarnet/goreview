package main

import (
	"errors"
	"log"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/github"
)

// detecting is a lookup of the branch's pull request under way.
type detecting struct {
	results   chan detectResult
	directory string
	folder    string
	face      *text.Face
}

type detectResult struct {
	pull github.Pull
	err  error
}

// detectPull looks up the current branch's pull request in the background,
// for github.detect. Nothing shows until it is found.
func (app *app) detectPull(directory string, folder string, face *text.Face) {
	results := make(chan detectResult, 1)
	app.detecting = &detecting{results: results, directory: directory, folder: folder, face: face}
	client := github.Client{Directory: directory}
	go func() {
		pull, err := client.View("")
		results <- detectResult{pull: pull, err: err}
	}()
}

// pollDetect takes the lookup's answer on the UI's goroutine. No pull
// request, no gh, or a failure shows nothing: plain goreview works without
// GitHub, so the failure goes to the log.
func (app *app) pollDetect() {
	lookup := app.detecting
	if lookup == nil {
		return
	}
	select {
	case result := <-lookup.results:
		app.detecting = nil
		if result.err != nil {
			if !errors.Is(result.err, github.ErrNoPull) {
				log.Print("looking up the branch's pull request: " + result.err.Error())
			}
			return
		}
		opened := github.Opened{Pull: result.pull, Head: result.pull.HeadRefOid}
		app.usePull(lookup.directory, lookup.folder, opened, true, lookup.face)
	default:
	}
}

// refreshDetected looks the branch's pull request up again, on reload. A
// failure keeps what was shown.
func (app *app) refreshDetected() {
	pull := app.pull
	found, err := pull.client.View("")
	if err != nil {
		log.Print("looking up the branch's pull request: " + err.Error())
		return
	}
	pull.opened = github.Opened{Pull: found, Head: found.HeadRefOid}
	app.showPull()
}
