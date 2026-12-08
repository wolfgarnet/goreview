package main

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
)

// modalMargin is the share of the window's width and height left around a
// window modal on each side: it takes the middle 90%.
const modalMargin = 0.05

// marginLayout places its children in the middle of its area, a share of
// the width and height left free on each side. It follows the window as it
// is resized, where fixed padding would not.
type marginLayout struct {
	margin float64
}

func (layout marginLayout) PreferredSize(widgets []widget.PreferredSizeLocateableWidget) (int, int) {
	return 0, 0
}

func (layout marginLayout) Layout(widgets []widget.PreferredSizeLocateableWidget, rect stdimage.Rectangle) {
	inner := modalRect(rect, layout.margin)
	for _, child := range widgets {
		child.SetLocation(inner)
	}
}

// modalRect is area with margin of its width and height cut off each side.
func modalRect(area stdimage.Rectangle, margin float64) stdimage.Rectangle {
	horizontal := int(float64(area.Dx()) * margin)
	vertical := int(float64(area.Dy()) * margin)
	return stdimage.Rect(area.Min.X+horizontal, area.Min.Y+vertical, area.Max.X-horizontal, area.Max.Y-vertical)
}

// newWindowModal puts panel over the window, the window dimmed around it,
// as a widget tree of its own: while it is open nothing under it takes a
// key or a click.
func (app *app) newWindowModal(panel *widget.Container) *ebitenui.UI {
	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(app.theme.Overlay)),
		widget.ContainerOpts.Layout(marginLayout{margin: modalMargin}),
	)
	root.AddChild(panel)
	// Tab is the text boxes' own, not a move between widgets.
	return &ebitenui.UI{Container: root, DisableDefaultFocus: true}
}
