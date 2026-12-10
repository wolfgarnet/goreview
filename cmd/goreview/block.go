package main

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// block is the window waiting on work: no input reaches it while any block
// is up. Blocks wait in line, the oldest on show; each is ended by its own
// handle, so work can only end the block it started.
type block struct {
	message string
	started time.Time
	options blockOptions
}

// blockOptions say what Escape and Enter do while a block is on show, and
// how the work goes. Each is nil for none.
type blockOptions struct {
	// cancel is what Escape does. Nil: the work can't be cancelled, as
	// with a send that may already be on GitHub.
	cancel func()
	// aside is what Enter does, letting the work go on behind the window.
	aside func()
	// detail, asked each frame, says how the work goes.
	detail func() string
}

// startBlock blocks the window while work runs, saying message. A block
// already up stays on show; this one waits in line behind it, its work
// running meanwhile.
func (app *app) startBlock(message string, options blockOptions) *block {
	started := &block{message: message, started: time.Now(), options: options}
	app.blocks = append(app.blocks, started)
	return started
}

// endBlock takes a block down. One already down, or nil, is no matter.
func (app *app) endBlock(ended *block) {
	app.blocks = slices.DeleteFunc(app.blocks, func(up *block) bool { return up == ended })
}

// shownBlock is the block on show, the oldest, or nil.
func (app *app) shownBlock() *block {
	if len(app.blocks) == 0 {
		return nil
	}
	return app.blocks[0]
}

// blockedMessage is what the block on show says, or "".
func (app *app) blockedMessage() string {
	if shown := app.shownBlock(); shown != nil {
		return shown.message
	}
	return ""
}

// updateBlocked runs instead of the window's update while blocked: Escape
// cancels the block on show and Enter sets its work aside, where it allows.
func (app *app) updateBlocked() {
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		app.cancelBlock()
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		app.asideBlock()
	}
}

// cancelBlock ends the block on show and cancels its work, if it can be.
func (app *app) cancelBlock() {
	shown := app.shownBlock()
	if shown == nil || shown.options.cancel == nil {
		return
	}
	app.endBlock(shown)
	shown.options.cancel()
}

// asideBlock ends the block on show and lets its work go on behind the
// window, if it can.
func (app *app) asideBlock() {
	shown := app.shownBlock()
	if shown == nil || shown.options.aside == nil {
		return
	}
	app.endBlock(shown)
	shown.options.aside()
}

// work is something run in the background with the window blocked, and
// what to do on the UI's goroutine when it is done.
type work struct {
	result chan error
	done   func(err error)
	block  *block
}

// runBlocked runs task in the background, blocking the window and saying
// message, then done with its error. It can't be cancelled: what it sends
// may already be on GitHub. Only the reviewer starts work, so a second
// while one runs is turned down rather than put in line.
func (app *app) runBlocked(message string, task func() error, done func(err error)) {
	if app.working != nil {
		app.notices.Notify("Still busy")
		return
	}
	result := make(chan error, 1)
	app.working = &work{result: result, done: done, block: app.startBlock(message, blockOptions{})}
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
		app.endBlock(current.block)
		current.done(err)
	default:
	}
}

// drawBlocked dims the window and says what is going on, for how long, how
// it goes, and what Escape and Enter do, the creature looking on.
func (app *app) drawBlocked(screen *ebiten.Image) {
	shown := app.shownBlock()
	if shown == nil || app.face == nil {
		return
	}
	theme := app.theme
	bounds := screen.Bounds()
	vector.DrawFilledRect(screen, 0, 0, float32(bounds.Dx()), float32(bounds.Dy()), theme.Overlay, false)

	elapsed := time.Since(shown.started)
	seconds := int(elapsed.Seconds())
	message := shown.message + "…"
	if seconds > 0 {
		message += fmt.Sprintf(" %d:%02d", seconds/60, seconds%60)
	}
	lines := []string{message}
	switch {
	case shown.options.detail != nil:
		lines = append(lines, strings.Split(shown.options.detail(), "\n")...)
	case shown.options.cancel != nil:
		lines = append(lines, "Escape cancels")
	}
	face := *app.face
	lineHeight := math.Ceil(app.listLineHeight() * 1.4)
	ghost := creature(elapsed)
	textWidth := 0.0
	for _, line := range lines {
		textWidth = max(textWidth, text.Advance(line, face))
	}
	ghostWidth := text.Advance(ghost[0], face)
	padding := 16 * app.scale
	gap := 12 * app.scale
	height := lineHeight * float64(max(len(lines), len(ghost)))
	boxWidth, boxHeight := ghostWidth+gap+textWidth+2*padding, height+2*padding
	x := (float64(bounds.Dx()) - boxWidth) / 2
	y := (float64(bounds.Dy()) - boxHeight) / 2
	vector.DrawFilledRect(screen, float32(x), float32(y), float32(boxWidth), float32(boxHeight), theme.Border, false)
	border := float32(max(1, app.scale))
	vector.DrawFilledRect(screen, float32(x)+border, float32(y)+border, float32(boxWidth)-2*border, float32(boxHeight)-2*border, theme.HeaderBackground, false)

	draw := func(line string, left float64, top float64, colour color.Color) {
		options := &text.DrawOptions{}
		options.GeoM.Translate(left, top)
		options.ColorScale.ScaleWithColor(colour)
		text.Draw(screen, line, face, options)
	}
	ghostTop := y + padding + (height-lineHeight*float64(len(ghost)))/2
	for index, line := range ghost {
		draw(line, x+padding, ghostTop+float64(index)*lineHeight, theme.Creature)
	}
	textTop := y + padding + (height-lineHeight*float64(len(lines)))/2
	for index, line := range lines {
		colour := theme.Text
		if index > 0 {
			colour = theme.Dim
		}
		draw(line, x+padding+ghostWidth+gap, textTop+float64(index)*lineHeight, colour)
	}
}
