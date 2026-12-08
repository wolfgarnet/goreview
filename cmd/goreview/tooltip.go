package main

import (
	stdimage "image"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/codeview"
)

// tooltipColumns is where a tooltip's text breaks onto the next line: its
// text doesn't wrap by itself, so a sentence would run off the window.
const tooltipColumns = 52

// tooltipDelay is how long the mouse rests on a widget before its tooltip
// shows.
const tooltipDelay = 600 * time.Millisecond

// tooltip is what a widget does, shown on a small card while the mouse
// rests on it. Padding and offset follow the window's scale.
func (app *app) tooltip(face *text.Face, label string) *widget.ToolTip {
	theme := codeview.DarkTheme
	scale := app.scale
	card := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewBorderedNineSliceColor(theme.FoldBackground, theme.TickChecked, max(1, int(scale)))),
		widget.ContainerOpts.AutoDisableChildren(),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout(widget.AnchorLayoutOpts.Padding(&widget.Insets{
			Top: int(5 * scale), Bottom: int(5 * scale), Left: int(10 * scale), Right: int(10 * scale),
		}))),
	)
	card.AddChild(widget.NewText(widget.TextOpts.Text(wrapWords(label, tooltipColumns), face, theme.Text)))
	return widget.NewToolTip(
		widget.ToolTipOpts.Content(card),
		widget.ToolTipOpts.Delay(tooltipDelay),
		widget.ToolTipOpts.Offset(stdimage.Pt(0, int(20*scale))),
		widget.ToolTipOpts.ContentOriginHorizontal(widget.TOOLTIP_ANCHOR_START),
		widget.ToolTipOpts.ContentOriginVertical(widget.TOOLTIP_ANCHOR_START),
	)
}

// wrapWords breaks text into lines of at most columns characters, between
// words only: a word longer than that is left whole, as a broken name
// reads worse than a ragged edge.
func wrapWords(text string, columns int) string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case len([]rune(line))+1+len([]rune(word)) > columns:
			lines = append(lines, line)
			line = word
		default:
			line += " " + word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
