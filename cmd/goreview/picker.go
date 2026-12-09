package main

import (
	stdimage "image"
	"image/color"
	"math"
	"strconv"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/goreview/themes"
)

// colourPicker picks a colour by eye, in OKLCH: a strip per slider showing
// the colours along it, the colour picked beside the one it started from,
// and the theme's palette to start from. It tells of each change.
type colourPicker struct {
	widget *widget.Widget
	face   text.Face
	app    *app

	pick, start themes.Pick
	// from is the palette entry it started from, "" for none.
	from    string
	palette []paletteChip
	// slider is the slider the keys move, 0 to 3.
	slider int
	// dragging is the slider the mouse holds, -1 for none.
	dragging int
	focused  bool
	changed  func()

	lineHeight, characterWidth float64
}

// paletteChip is a palette entry the picker can start from.
type paletteChip struct {
	name   string
	colour color.Color
}

// pickerSliders name the sliders, in their rows.
var pickerSliders = []string{"L", "C", "H", "A"}

func (app *app) newColourPicker(face text.Face, changed func()) *colourPicker {
	metrics := face.Metrics()
	return &colourPicker{
		widget: widget.NewWidget(), face: face, app: app, changed: changed, dragging: -1,
		lineHeight:     math.Ceil(metrics.HAscent + metrics.HDescent),
		characterWidth: text.Advance("x", face),
	}
}

// begin starts the picker at a colour, from a palette entry or none, with
// the palette to start from instead.
func (picker *colourPicker) begin(colour color.Color, from string, palette []paletteChip) {
	picker.start = themes.PickOf(colour)
	picker.pick, picker.from, picker.palette = picker.start, from, palette
	picker.slider, picker.dragging, picker.focused = 0, -1, true
}

// expression is the colour picked as a theme writes it.
func (picker *colourPicker) expression() string {
	return picker.pick.Expression(picker.from, picker.start)
}

// value is a slider's value from 0 to 1.
func (picker *colourPicker) value(slider int) float64 {
	switch slider {
	case 0:
		return picker.pick.Lightness
	case 1:
		return picker.pick.Chroma / themes.MaxChroma
	case 2:
		return picker.pick.Hue / 360
	}
	return picker.pick.Alpha
}

// with is a pick with a slider at a value from 0 to 1.
func with(pick themes.Pick, slider int, value float64) themes.Pick {
	value = max(0, min(1, value))
	switch slider {
	case 0:
		pick.Lightness = value
	case 1:
		pick.Chroma = value * themes.MaxChroma
	case 2:
		pick.Hue = value * 360
	default:
		pick.Alpha = value
	}
	return pick
}

// set moves a slider and tells of it.
func (picker *colourPicker) set(slider int, value float64) {
	moved := with(picker.pick, slider, value)
	if moved == picker.pick {
		return
	}
	picker.pick = moved
	if picker.changed != nil {
		picker.changed()
	}
}

// pickerGeometry is where the picker's parts are.
type pickerGeometry struct {
	strips []stdimage.Rectangle
	labels []float64 // the y of each slider's text
	// valueX is where the values start, right of the strips.
	valueX   float64
	start    stdimage.Rectangle
	picked   stdimage.Rectangle
	hexX     float64
	chips    []stdimage.Rectangle
	rowsText float64 // the y of the swatch row's text
}

func (picker *colourPicker) rowHeight() float64 { return math.Round(picker.lineHeight * 1.5) }

func (picker *colourPicker) padding() float64 { return math.Round(6 * picker.app.scale) }

func (picker *colourPicker) geometry() pickerGeometry {
	rect := picker.widget.Rect
	padding, row := picker.padding(), picker.rowHeight()
	left := float64(rect.Min.X) + padding + 3*picker.characterWidth
	valueX := float64(rect.Max.X) - padding - 7*picker.characterWidth
	var geometry pickerGeometry
	geometry.valueX = valueX + picker.characterWidth
	for index := range pickerSliders {
		top := float64(rect.Min.Y) + padding + float64(index)*row
		geometry.strips = append(geometry.strips, stdimage.Rect(int(left), int(top+row*0.15), int(valueX), int(top+row*0.85)))
		geometry.labels = append(geometry.labels, top+(row-picker.lineHeight)/2)
	}
	top := float64(rect.Min.Y) + padding + float64(len(pickerSliders))*row
	side := int(row * 0.8)
	y := int(top + row*0.1)
	x := int(float64(rect.Min.X) + padding)
	geometry.start = stdimage.Rect(x, y, x+side, y+side)
	geometry.picked = stdimage.Rect(x+side, y, x+3*side, y+side)
	geometry.hexX = float64(x+3*side) + picker.characterWidth
	geometry.rowsText = top + (row-picker.lineHeight)/2
	chipX := geometry.hexX + 28*picker.characterWidth
	for _, chip := range picker.palette {
		width := side + int(float64(len(chip.name)+2)*picker.characterWidth)
		geometry.chips = append(geometry.chips, stdimage.Rect(int(chipX), y, int(chipX)+width, y+side))
		chipX += float64(width)
	}
	return geometry
}

// GetWidget is the ebitenui widget.
func (picker *colourPicker) GetWidget() *widget.Widget { return picker.widget }

// Validate is for ebitenui; there is nothing to check.
func (picker *colourPicker) Validate() {}

// SetLocation places the picker.
func (picker *colourPicker) SetLocation(rect stdimage.Rectangle) { picker.widget.Rect = rect }

// PreferredSize is a row per slider and one for the swatches.
func (picker *colourPicker) PreferredSize() (int, int) {
	return 50, int(float64(len(pickerSliders)+1)*picker.rowHeight() + 2*picker.padding())
}

// Update takes the mouse, and the keys while focused.
func (picker *colourPicker) Update(update *widget.UpdateObject) {
	picker.widget.Update(update)
	geometry := picker.geometry()
	cursor := stdimage.Pt(ebiten.CursorPosition())
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		for index, strip := range geometry.strips {
			if cursor.In(strip.Inset(-int(picker.characterWidth))) {
				picker.dragging, picker.slider = index, index
			}
		}
		if cursor.In(geometry.start) {
			picker.restart(picker.from, picker.start)
		}
		for index, chip := range geometry.chips {
			if cursor.In(chip) {
				entry := picker.palette[index]
				picker.restart(entry.name, themes.PickOf(entry.colour))
			}
		}
	}
	if picker.dragging >= 0 {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			picker.dragging = -1
		} else {
			strip := geometry.strips[picker.dragging]
			picker.set(picker.dragging, float64(cursor.X-strip.Min.X)/float64(max(1, strip.Dx())))
		}
	}
	if !picker.focused {
		return
	}
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	step := 0.01
	if shift {
		step = 0.1
	}
	switch {
	case pickerRepeats(ebiten.KeyArrowRight):
		picker.set(picker.slider, picker.value(picker.slider)+step)
	case pickerRepeats(ebiten.KeyArrowLeft):
		picker.set(picker.slider, picker.value(picker.slider)-step)
	case pickerRepeats(ebiten.KeyArrowDown):
		picker.slider = (picker.slider + 1) % len(pickerSliders)
	case pickerRepeats(ebiten.KeyArrowUp):
		picker.slider = (picker.slider + len(pickerSliders) - 1) % len(pickerSliders)
	}
}

// restart starts again from a colour, as from a palette entry.
func (picker *colourPicker) restart(from string, start themes.Pick) {
	picker.from, picker.start, picker.pick = from, start, start
	if picker.changed != nil {
		picker.changed()
	}
}

// pickerRepeats is a key just pressed, then repeating while held.
func pickerRepeats(key ebiten.Key) bool {
	const delay, interval = 18, 3
	duration := inpututil.KeyPressDuration(key)
	return duration == 1 || (duration >= delay && (duration-delay)%interval == 0)
}

// Render draws the strips, their marks and values, the swatches and the
// palette.
func (picker *colourPicker) Render(screen *ebiten.Image) {
	rect := picker.widget.Rect
	if rect.Empty() {
		return
	}
	picker.widget.Render(screen)
	theme := picker.app.theme
	area := screen.SubImage(rect).(*ebiten.Image)
	area.Fill(theme.Background)
	geometry := picker.geometry()
	panel := theme.HeaderBackground
	padding := picker.padding()
	values := []string{
		themes.FormatPercent(picker.pick.Lightness),
		strconv.FormatFloat(picker.pick.Chroma, 'f', 3, 64),
		strconv.FormatFloat(picker.pick.Hue, 'f', 0, 64) + "°",
		themes.FormatPercent(picker.pick.Alpha),
	}
	for index, strip := range geometry.strips {
		labelColour := theme.Dim
		if index == picker.slider && picker.focused {
			labelColour = theme.Text
		}
		drawText(area, pickerSliders[index], picker.face, float64(rect.Min.X)+padding, geometry.labels[index], labelColour)
		drawText(area, values[index], picker.face, geometry.valueX, geometry.labels[index], labelColour)
		const slice = 2
		for x := strip.Min.X; x < strip.Max.X; x += slice {
			at := with(picker.pick, index, float64(x-strip.Min.X)/float64(max(1, strip.Dx())))
			if index != 3 {
				at.Alpha = 1
			}
			if !at.Shows() {
				// Past what a screen shows: a thin line marks where chroma
				// runs out.
				vector.FillRect(area, float32(x), float32(strip.Min.Y+strip.Dy()/2), slice, 1, theme.Dim, false)
				continue
			}
			vector.FillRect(area, float32(x), float32(strip.Min.Y), slice, float32(strip.Dy()), themes.Over(at.Colour(), panel), false)
		}
		mark := float32(float64(strip.Min.X) + picker.value(index)*float64(strip.Dx()))
		width := float32(max(2, 2*picker.app.scale))
		vector.StrokeRect(area, mark-width, float32(strip.Min.Y)-1, 2*width, float32(strip.Dy())+2, 1, theme.Background, false)
		vector.FillRect(area, mark-width/2, float32(strip.Min.Y)-1, width, float32(strip.Dy())+2, theme.Text, false)
		if index == picker.slider && picker.focused {
			vector.StrokeRect(area, float32(strip.Min.X)-2, float32(strip.Min.Y)-2, float32(strip.Dx())+4, float32(strip.Dy())+4, 1, theme.Accent, false)
		}
	}
	fillRect(area, geometry.start, themes.Over(picker.start.Colour(), panel))
	fillRect(area, geometry.picked, themes.Over(picker.pick.Colour(), panel))
	described := themes.Format(picker.pick.Colour())
	if picker.from != "" {
		described += " from " + picker.from
	}
	drawText(area, described, picker.face, geometry.hexX, geometry.rowsText, theme.Text)
	for index, chip := range geometry.chips {
		entry := picker.palette[index]
		swatch := stdimage.Rect(chip.Min.X, chip.Min.Y, chip.Min.X+chip.Dy(), chip.Max.Y)
		fillRect(area, swatch, themes.Over(entry.colour, panel))
		nameColour := theme.Dim
		if entry.name == picker.from {
			nameColour = theme.Text
		}
		drawText(area, entry.name, picker.face, float64(swatch.Max.X)+picker.characterWidth/2, geometry.rowsText, nameColour)
	}
}

func fillRect(target *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(target, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
