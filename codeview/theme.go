package codeview

import (
	"image/color"
	"reflect"

	"github.com/wolfgarnet/goreview/syntax"
)

// Theme is the view's colours.
type Theme struct {
	Background        color.Color
	HeaderBackground  color.Color
	FoldBackground    color.Color
	Text              color.Color
	Dim               color.Color
	LineNumber        color.Color
	Accent            color.Color
	AddedBackground   color.Color
	AddedChecked      color.Color
	AddedMarker       color.Color
	AddedWord         color.Color // behind the words that changed in an added line
	RemovedBackground color.Color
	RemovedChecked    color.Color
	RemovedMarker     color.Color
	RemovedWord       color.Color // behind the words that changed in a removed line
	ModifiedMarker    color.Color
	TickChecked       color.Color
	Fresh             color.Color
	Note              color.Color
	NoteBackground    color.Color
	// AnnotationBackground is behind threads and check messages.
	AnnotationBackground color.Color
	Selection            color.Color
	Match                color.Color
	MatchCurrent         color.Color
	Jump                 color.Color
	Hover                color.Color
	ScrollTrack          color.Color
	ScrollThumb          color.Color
	Syntax               map[syntax.Kind]color.Color

	// Buttons: Button at rest, then under the mouse and pressed. On is a
	// button of a set that is chosen, as By group; Picked a value chosen
	// in a modal, which has to stand out more.
	Button, ButtonHover, ButtonPressed       color.Color
	ButtonOn, ButtonOnHover, ButtonOnPressed color.Color
	Picked, PickedHover, PickedPressed       color.Color
	// Overlay dims the window behind a modal.
	Overlay color.Color
	// Creature draws the cow that looks on while work goes on.
	Creature color.Color
	// Shade dims the window, more lightly than Overlay, behind the command
	// line.
	Shade color.Color
	// Raised is behind a block set off inside a panel: a group's header,
	// the discussion entry read in full.
	Raised color.Color
	// ListSelected is behind the chosen entry of a list, ListFocused behind
	// the one the mouse or keys are on.
	ListSelected, ListFocused color.Color
	// ScrollHandle is a scrollbar's handle in a panel, at rest, under the
	// mouse and dragged.
	ScrollHandle, ScrollHandleHover, ScrollHandlePressed color.Color
	// CheckMark is the tick in a checked box, on Accent.
	CheckMark color.Color
	// Strong is bold text in Markdown.
	Strong color.Color
	// Groups tell change groups apart, by their place in the list, as bars
	// beside the code; Flagged marks a change not mechanical in a group
	// said to be.
	Groups  []color.Color
	Flagged color.Color
}

// Dimmed fades a text colour, for code in a change already checked off.
func (theme Theme) Dimmed(colour color.Color) color.Color {
	red, green, blue, _ := colour.RGBA()
	background := color.NRGBAModel.Convert(theme.Background).(color.NRGBA)
	mix := func(value uint32, base uint8) uint8 {
		return uint8((float64(value>>8)*0.55 + float64(base)*0.45))
	}
	return color.NRGBA{mix(red, background.R), mix(green, background.G), mix(blue, background.B), 0xff}
}

func hex(value uint32) color.NRGBA {
	return color.NRGBA{uint8(value >> 16), uint8(value >> 8), uint8(value), 0xff}
}

// Live is a theme whose colours read theme's each time they are used, so
// what is made with it follows when theme changes in place, as when the
// reviewer picks another: text drawn, and with the window library,
// backgrounds made from colours.
func (theme *Theme) Live() Theme {
	var live Theme
	source := reflect.ValueOf(theme).Elem()
	target := reflect.ValueOf(&live).Elem()
	colourType := reflect.TypeFor[color.Color]()
	for index := range source.NumField() {
		if source.Field(index).Type() != colourType {
			continue
		}
		slot := source.Field(index).Addr().Interface().(*color.Color)
		target.Field(index).Set(reflect.ValueOf(&liveColour{read: func() color.Color { return *slot }}))
	}
	live.Syntax = map[syntax.Kind]color.Color{}
	for kind := range theme.Syntax {
		live.Syntax[kind] = &liveColour{read: func() color.Color { return theme.Syntax[kind] }}
	}
	for index := range theme.Groups {
		live.Groups = append(live.Groups, &liveColour{read: func() color.Color {
			groups := theme.Groups // another theme may have fewer
			return groups[index%len(groups)]
		}})
	}
	return live
}

// liveColour is a colour read when it is used. A pointer, so it can key
// the library's maps.
type liveColour struct {
	read func() color.Color
}

func (colour *liveColour) RGBA() (uint32, uint32, uint32, uint32) {
	return colour.read().RGBA()
}

// ThemeNames are the themes there are, the default first: the values of
// display.theme.
var ThemeNames = []string{"dark", "light"}

// Themes are the themes by name.
var Themes = map[string]Theme{"dark": DarkTheme, "light": LightTheme}

// DarkTheme is the default theme.
var DarkTheme = Theme{
	Background:           hex(0x0d1117),
	HeaderBackground:     hex(0x161b22),
	FoldBackground:       hex(0x131a24),
	Text:                 hex(0xe6edf3),
	Dim:                  hex(0x7d8590),
	LineNumber:           hex(0x56606b),
	Accent:               hex(0x2f81f7),
	AddedBackground:      hex(0x15301f),
	AddedChecked:         hex(0x131c18),
	AddedMarker:          hex(0x3fb950),
	AddedWord:            hex(0x1f6b38),
	RemovedBackground:    hex(0x3a1a1f),
	RemovedChecked:       hex(0x1e1619),
	RemovedMarker:        hex(0xf85149),
	RemovedWord:          hex(0x82303a),
	ModifiedMarker:       hex(0xd29922),
	TickChecked:          hex(0x30363d),
	Fresh:                hex(0xe3b341),
	Note:                 hex(0x58a6ff),
	NoteBackground:       hex(0x14203a),
	AnnotationBackground: hex(0x1f1b2b),
	Selection:            color.NRGBA{0x38, 0x8b, 0xfd, 0x66},
	Match:                color.NRGBA{0xbb, 0x80, 0x09, 0x66},
	MatchCurrent:         color.NRGBA{0xff, 0xb0, 0x20, 0xaa},
	Jump:                 color.NRGBA{0x3f, 0xb9, 0x50, 0x80},
	Hover:                color.NRGBA{0x38, 0x8b, 0xfd, 0x33},
	ScrollTrack:          hex(0x10151c),
	ScrollThumb:          color.NRGBA{0x8b, 0x94, 0x9e, 0x40},
	Button:               hex(0x30363d),
	ButtonHover:          hex(0x3d444d),
	ButtonPressed:        hex(0x48505a),
	ButtonOn:             hex(0x48505a),
	ButtonOnHover:        hex(0x525a64),
	ButtonOnPressed:      hex(0x5a626c),
	Picked:               hex(0x2f5a8f),
	PickedHover:          hex(0x38669e),
	PickedPressed:        hex(0x4272ad),
	Overlay:              color.NRGBA{0, 0, 0, 0x99},
	Creature:             hex(0xe3b341),
	Shade:                color.NRGBA{0, 0, 0, 0x66},
	Raised:               hex(0x1d232b),
	ListSelected:         hex(0x1f3a5f),
	ListFocused:          hex(0x21262d),
	ScrollHandle:         hex(0x48505a),
	ScrollHandleHover:    hex(0x606872),
	ScrollHandlePressed:  hex(0x707882),
	CheckMark:            hex(0xffffff),
	Strong:               hex(0xffffff),
	Groups: []color.Color{
		hex(0x58a6ff),
		hex(0xbc8cff),
		hex(0x3fb950),
		hex(0xffa657),
		hex(0x39c5cf),
		hex(0xf778ba),
	},
	Flagged: hex(0xf85149),
	Syntax: map[syntax.Kind]color.Color{
		syntax.Plain:    hex(0xe6edf3),
		syntax.Keyword:  hex(0xff7b72),
		syntax.String:   hex(0xa5d6ff),
		syntax.Number:   hex(0x79c0ff),
		syntax.Comment:  hex(0x8b949e),
		syntax.Builtin:  hex(0xffa657),
		syntax.Function: hex(0xd2a8ff),
	},
}

// LightTheme is dark text on white. Its colours fill the dark theme's roles
// at contrasts that read on a light background: code keeps its colours'
// meaning, keywords red, strings blue, functions purple, comments grey.
var LightTheme = Theme{
	Background:           hex(0xffffff),
	HeaderBackground:     hex(0xf6f8fa),
	FoldBackground:       hex(0xf0f3f6),
	Text:                 hex(0x1f2328),
	Dim:                  hex(0x656d76),
	LineNumber:           hex(0x8c959f),
	Accent:               hex(0x0969da),
	AddedBackground:      hex(0xe6ffec),
	AddedChecked:         hex(0xf4faf5),
	AddedMarker:          hex(0x1a7f37),
	AddedWord:            hex(0xabf2bc),
	RemovedBackground:    hex(0xffebe9),
	RemovedChecked:       hex(0xfcf5f4),
	RemovedMarker:        hex(0xcf222e),
	RemovedWord:          hex(0xffcecb),
	ModifiedMarker:       hex(0x9a6700),
	TickChecked:          hex(0xd0d7de),
	Fresh:                hex(0xbf8700),
	Note:                 hex(0x0969da),
	NoteBackground:       hex(0xddf4ff),
	AnnotationBackground: hex(0xf4f0fb),
	Selection:            color.NRGBA{0x09, 0x69, 0xda, 0x33},
	Match:                color.NRGBA{0xd4, 0xa7, 0x2c, 0x66},
	MatchCurrent:         color.NRGBA{0xff, 0xb0, 0x20, 0xaa},
	Jump:                 color.NRGBA{0x1a, 0x7f, 0x37, 0x55},
	Hover:                color.NRGBA{0x09, 0x69, 0xda, 0x1a},
	ScrollTrack:          hex(0xf0f2f4),
	ScrollThumb:          color.NRGBA{0x65, 0x6d, 0x76, 0x55},
	Syntax: map[syntax.Kind]color.Color{
		syntax.Plain:    hex(0x1f2328),
		syntax.Keyword:  hex(0xcf222e),
		syntax.String:   hex(0x0a3069),
		syntax.Number:   hex(0x0550ae),
		syntax.Comment:  hex(0x6e7781),
		syntax.Builtin:  hex(0x953800),
		syntax.Function: hex(0x8250df),
	},
	Button:              hex(0xeaeef2),
	ButtonHover:         hex(0xdde3e9),
	ButtonPressed:       hex(0xd0d7de),
	ButtonOn:            hex(0xd0d7de),
	ButtonOnHover:       hex(0xc4cdd5),
	ButtonOnPressed:     hex(0xb9c3cc),
	Picked:              hex(0xb6d7ff),
	PickedHover:         hex(0xa5cdff),
	PickedPressed:       hex(0x94c3ff),
	Overlay:             color.NRGBA{0x1f, 0x23, 0x28, 0x66},
	Creature:            hex(0x9a6700),
	Shade:               color.NRGBA{0x1f, 0x23, 0x28, 0x40},
	Raised:              hex(0xeef1f4),
	ListSelected:        hex(0xddf4ff),
	ListFocused:         hex(0xeaeef2),
	ScrollHandle:        hex(0xc4cdd5),
	ScrollHandleHover:   hex(0xafb8c1),
	ScrollHandlePressed: hex(0x8c959f),
	CheckMark:           hex(0xffffff),
	Strong:              hex(0x000000),
	Groups: []color.Color{
		hex(0x0969da),
		hex(0x8250df),
		hex(0x1a7f37),
		hex(0xbc4c00),
		hex(0x1b7c83),
		hex(0xbf3989),
	},
	Flagged: hex(0xcf222e),
}
