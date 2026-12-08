package main

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/goreview/codeview"
)

// block stops the window taking input while something loads, saying what.
// Escape cancels it.
func (app *app) block(message string) {
	app.blocked, app.blockedAt, app.blockedFixed = message, time.Now(), false
}

func (app *app) unblock() {
	app.blocked = ""
	app.blockedCancel, app.blockedAside, app.blockedDetail = nil, nil, nil
}

// blockWhile blocks the window while work runs that may go on behind it:
// Escape runs cancel, Enter runs aside and gives the window back, and
// detail, asked each frame, says how the work goes.
func (app *app) blockWhile(message string, cancel func(), aside func(), detail func() string) {
	app.blocked, app.blockedAt, app.blockedFixed = message, time.Now(), false
	app.blockedCancel, app.blockedAside, app.blockedDetail = cancel, aside, detail
}

// work is something run in the background with the window blocked, and
// what to do on the UI's goroutine when it is done.
type work struct {
	result chan error
	done   func(err error)
}

// runBlocked runs task in the background, blocking the window and saying
// message, then done with its error. It can't be cancelled: what it sends
// may already be on GitHub.
func (app *app) runBlocked(message string, task func() error, done func(err error)) {
	if app.working != nil {
		app.view.Notify("Still busy")
		return
	}
	result := make(chan error, 1)
	app.working = &work{result: result, done: done}
	app.blocked, app.blockedAt, app.blockedFixed = message, time.Now(), true
	go func() { result <- task() }()
}

// pollWork finishes background work on the UI's goroutine.
func (app *app) pollWork() {
	current := app.working
	if current == nil {
		return
	}
	select {
	case err := <-current.result:
		app.working = nil
		app.unblock()
		current.done(err)
	default:
	}
}

// drawBlocked dims the window and says what is going on, for how long, how
// it goes, and what Escape and Enter do, the creature looking on.
func (app *app) drawBlocked(screen *ebiten.Image) {
	if app.blocked == "" || app.face == nil {
		return
	}
	theme := codeview.DarkTheme
	bounds := screen.Bounds()
	vector.DrawFilledRect(screen, 0, 0, float32(bounds.Dx()), float32(bounds.Dy()), theme.Overlay, false)

	elapsed := time.Since(app.blockedAt)
	seconds := int(elapsed.Seconds())
	message := app.blocked + "…"
	if seconds > 0 {
		message += fmt.Sprintf(" %d:%02d", seconds/60, seconds%60)
	}
	lines := []string{message}
	switch {
	case app.blockedDetail != nil:
		lines = append(lines, strings.Split(app.blockedDetail(), "\n")...)
	case !app.blockedFixed:
		lines = append(lines, "Escape cancels")
	}
	face := *app.face
	lineHeight := math.Ceil(app.listLineHeight() * 1.4)
	cow := creature(elapsed)
	textWidth := 0.0
	for _, line := range lines {
		textWidth = max(textWidth, text.Advance(line, face))
	}
	cowWidth := text.Advance(cow[0], face)
	padding := 16 * app.scale
	gap := 12 * app.scale
	height := lineHeight * float64(max(len(lines), len(cow)))
	boxWidth, boxHeight := cowWidth+gap+textWidth+2*padding, height+2*padding
	x := (float64(bounds.Dx()) - boxWidth) / 2
	y := (float64(bounds.Dy()) - boxHeight) / 2
	vector.DrawFilledRect(screen, float32(x), float32(y), float32(boxWidth), float32(boxHeight), theme.TickChecked, false)
	border := float32(max(1, app.scale))
	vector.DrawFilledRect(screen, float32(x)+border, float32(y)+border, float32(boxWidth)-2*border, float32(boxHeight)-2*border, theme.HeaderBackground, false)

	draw := func(line string, left float64, top float64, colour color.Color) {
		options := &text.DrawOptions{}
		options.GeoM.Translate(left, top)
		options.ColorScale.ScaleWithColor(colour)
		text.Draw(screen, line, face, options)
	}
	cowTop := y + padding + (height-lineHeight*float64(len(cow)))/2
	for index, line := range cow {
		draw(line, x+padding, cowTop+float64(index)*lineHeight, theme.Creature)
	}
	textTop := y + padding + (height-lineHeight*float64(len(lines)))/2
	for index, line := range lines {
		colour := theme.Text
		if index > 0 {
			colour = theme.Dim
		}
		draw(line, x+padding+cowWidth+gap, textTop+float64(index)*lineHeight, colour)
	}
}
