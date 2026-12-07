package main

import (
	"fmt"
	"image/color"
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

// drawBlocked dims the window and says what is loading, for how long, and
// that Escape cancels.
func (app *app) drawBlocked(screen *ebiten.Image) {
	if app.blocked == "" || app.face == nil {
		return
	}
	theme := codeview.DarkTheme
	bounds := screen.Bounds()
	vector.DrawFilledRect(screen, 0, 0, float32(bounds.Dx()), float32(bounds.Dy()), color.NRGBA{0, 0, 0, 0x99}, false)

	seconds := int(time.Since(app.blockedAt).Seconds())
	message := app.blocked + "…"
	if seconds > 0 {
		message += fmt.Sprintf(" %d s", seconds)
	}
	if !app.blockedFixed {
		message += " · Escape cancels"
	}
	face := *app.face
	width, height := text.Measure(message, face, 0)
	padding := 16 * app.scale
	boxWidth, boxHeight := width+2*padding, height+2*padding
	x := (float64(bounds.Dx()) - boxWidth) / 2
	y := (float64(bounds.Dy()) - boxHeight) / 2
	vector.DrawFilledRect(screen, float32(x), float32(y), float32(boxWidth), float32(boxHeight), theme.TickChecked, false)
	border := float32(max(1, app.scale))
	vector.DrawFilledRect(screen, float32(x)+border, float32(y)+border, float32(boxWidth)-2*border, float32(boxHeight)-2*border, theme.HeaderBackground, false)
	options := &text.DrawOptions{}
	options.GeoM.Translate(x+padding, y+padding)
	options.ColorScale.ScaleWithColor(theme.Text)
	text.Draw(screen, message, face, options)
}
