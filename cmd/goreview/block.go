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
func (app *app) block(message string) {
	app.blocked, app.blockedAt = message, time.Now()
}

func (app *app) unblock() {
	app.blocked = ""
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
	message += " · Escape cancels"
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
