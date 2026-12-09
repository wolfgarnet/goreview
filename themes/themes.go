// Package themes holds the window's colours: the built-in themes, and the
// names their colours go by in the settings files. It knows nothing of the
// window, so the settings can check a theme too.
package themes

import (
	"image/color"
	"reflect"

	"github.com/wolfgarnet/goreview/syntax"
)

// Theme is the window's colours.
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
	// WordText is the text of the words that changed, on AddedWord or
	// RemovedWord; see-through keeps the code's own colours.
	WordText       color.Color
	ModifiedMarker color.Color
	TickChecked    color.Color
	Fresh          color.Color
	Note           color.Color
	NoteBackground color.Color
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
	// Creature draws the ghost that looks on while work goes on.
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
	// ListMark picks out the marks at the start of a list entry: a file's
	// box, progress and status, a group's box and progress, a commit's
	// hash.
	ListMark color.Color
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

	// Fade is how far code in a checked change fades towards the
	// background, from 0 to 1.
	Fade float64
	// Palette are a theme's own colours by name, for its expressions and
	// those of a theme made from it. Built-in themes have none.
	Palette map[string]color.Color
	// Styles are the code's kinds drawn bold or italic. Built-in themes
	// have none.
	Styles map[syntax.Kind]Style
	// Effect is a finish over the window. Retro's is the one built in.
	Effect Effect
	// follows is the theme a live theme reads code's colours and styles
	// from, which depend on each span's fallback.
	follows *Theme
}

// Style is how a kind of code is drawn: bold, italic, both or neither.
type Style uint8

const (
	Bold Style = 1 << iota
	Italic
)

// Code is the colour of a span of code: its kind's, or where the theme
// doesn't colour that, its base's, as syntax.Span gives them.
func (theme Theme) Code(kind syntax.Kind, base syntax.Kind) color.Color {
	if theme.follows != nil {
		return theme.follows.Code(kind, base)
	}
	if colour, ok := theme.Syntax[kind]; ok {
		return colour
	}
	if colour, ok := theme.Syntax[base]; ok {
		return colour
	}
	return theme.Syntax[syntax.Plain]
}

// CodeStyle is the style of a span of code, found as Code finds its
// colour.
func (theme Theme) CodeStyle(kind syntax.Kind, base syntax.Kind) Style {
	if theme.follows != nil {
		return theme.follows.CodeStyle(kind, base)
	}
	if style, ok := theme.Styles[kind]; ok {
		return style
	}
	return theme.Styles[base]
}

// Dimmed fades a text colour by Fade, for code in a change already checked
// off.
func (theme Theme) Dimmed(colour color.Color) color.Color {
	red, green, blue, _ := colour.RGBA()
	background := color.NRGBAModel.Convert(theme.Background).(color.NRGBA)
	mix := func(value uint32, base uint8) uint8 {
		return uint8((float64(value>>8)*(1-theme.Fade) + float64(base)*theme.Fade))
	}
	return color.NRGBA{mix(red, background.R), mix(green, background.G), mix(blue, background.B), 0xff}
}

func hex(value uint32) color.NRGBA {
	return color.NRGBA{uint8(value >> 16), uint8(value >> 8), uint8(value), 0xff}
}

// Live is a theme whose colours read theme's each time they are used, so
// what is made with it follows when theme changes in place, as when the
// reviewer picks another: text drawn, and with the window library,
// backgrounds made from colours. It holds colours only: Fade, Palette and
// Styles are left out, so dim with the theme itself. Code and CodeStyle
// read the theme itself.
func (theme *Theme) Live() Theme {
	var live Theme
	source := reflect.ValueOf(theme).Elem()
	target := reflect.ValueOf(&live).Elem()
	for index := range source.NumField() {
		if source.Field(index).Type() != colourType {
			continue
		}
		slot := source.Field(index).Addr().Interface().(*color.Color)
		target.Field(index).Set(reflect.ValueOf(&liveColour{read: func() color.Color { return *slot }}))
	}
	live.follows = theme
	live.Syntax = map[syntax.Kind]color.Color{}
	for kind := syntax.Plain; kind <= syntax.LastKind; kind++ {
		base, later := syntax.Fallback[kind]
		if !later {
			base = kind
		}
		live.Syntax[kind] = &liveColour{read: func() color.Color { return theme.Code(kind, base) }}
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

// Names are the themes there are, the default first: the values of
// display.theme.
var Names = []string{"dark", "light", "retro", "salary"}

// Themes are the themes by name.
var Builtin = map[string]Theme{"dark": Dark, "light": Light, "retro": Retro, "salary": Salary}

// Dark is the default theme.
var Dark = Theme{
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
	WordText:             color.NRGBA{},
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
	ListMark:             hex(0x7d8590),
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
	Fade:    0.45,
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

// Light is dark text on white. Its colours fill the dark theme's roles
// at contrasts that read on a light background: code keeps its colours'
// meaning, keywords red, strings blue, functions purple, comments grey.
var Light = Theme{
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
	WordText:             color.NRGBA{},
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
	ListMark:            hex(0x656d76),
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
	Fade:    0.45,
}

// Salary is light text on near-black green, in an older web palette:
// header greens for the buttons, selections and added lines, its reds for
// what is removed, oranges for what needs a look, slate greys for quiet
// text.
var Salary = Theme{
	Background:           hex(0x03190a),
	HeaderBackground:     hex(0x03190a),
	FoldBackground:       hex(0x062410),
	Text:                 hex(0xf7f7f7),
	Dim:                  hex(0x9aafc4),
	LineNumber:           hex(0x607891),
	Accent:               hex(0x37a914),
	AddedBackground:      hex(0x0a3f15),
	AddedChecked:         hex(0x05230d),
	AddedMarker:          hex(0x37a914),
	AddedWord:            hex(0x2fb34b),
	RemovedBackground:    hex(0x5a1c10),
	RemovedChecked:       hex(0x2a1510),
	RemovedMarker:        hex(0xfa581f),
	RemovedWord:          hex(0xf55237),
	WordText:             hex(0x03190a),
	ModifiedMarker:       hex(0xf69306),
	TickChecked:          hex(0x0e6e22),
	Fresh:                hex(0xffa800),
	Note:                 hex(0x259af3),
	NoteBackground:       hex(0x0a2438),
	AnnotationBackground: hex(0x0f2a1a),
	Selection:            color.NRGBA{0x37, 0xa9, 0x14, 0x55},
	Match:                color.NRGBA{0xff, 0xa8, 0x00, 0x55},
	MatchCurrent:         color.NRGBA{0xf6, 0x93, 0x06, 0xaa},
	Jump:                 color.NRGBA{0x2f, 0xb3, 0x4b, 0x66},
	Hover:                color.NRGBA{0x37, 0xa9, 0x14, 0x2a},
	ScrollTrack:          hex(0x021407),
	ScrollThumb:          color.NRGBA{0x37, 0xa9, 0x14, 0x40},
	Syntax: map[syntax.Kind]color.Color{
		syntax.Plain:    hex(0xf7f7f7),
		syntax.Keyword:  hex(0x37a914),
		syntax.String:   hex(0xaaddaa),
		syntax.Number:   hex(0xf9b4a8),
		syntax.Comment:  hex(0x7f8fa4),
		syntax.Builtin:  hex(0x259af3),
		syntax.Function: hex(0xffa800),
	},
	Button:              hex(0x0e6e22),
	ButtonHover:         hex(0x19812f),
	ButtonPressed:       hex(0x1f8234),
	ButtonOn:            hex(0x1f8234),
	ButtonOnHover:       hex(0x24973c),
	ButtonOnPressed:     hex(0x1d9a37),
	Picked:              hex(0x24973c),
	PickedHover:         hex(0x2ba217),
	PickedPressed:       hex(0x37a914),
	Overlay:             color.NRGBA{0x01, 0x0a, 0x04, 0x99},
	Creature:            hex(0x2fb34b),
	Shade:               color.NRGBA{0x01, 0x0a, 0x04, 0x66},
	Raised:              hex(0x072a12),
	ListSelected:        hex(0x0b4f19),
	ListFocused:         hex(0x072f10),
	ListMark:            hex(0xffffff),
	ScrollHandle:        hex(0x0e6e22),
	ScrollHandleHover:   hex(0x1f8234),
	ScrollHandlePressed: hex(0x24973c),
	CheckMark:           hex(0xffffff),
	Strong:              hex(0xffffff),
	Groups: []color.Color{
		hex(0x2fb34b),
		hex(0xf4b711),
		hex(0x259af3),
		hex(0xfa581f),
		hex(0xaaddaa),
		hex(0x9aafc4),
	},
	Flagged: hex(0xd73435),
	Fade:    0.45,
}

// Retro is neon on an eighties night: deep purple, hot pink, cyan and
// yellow, with chrome-white text. Added lines glow cyan, removed ones pink.
var Retro = Theme{
	Background:           hex(0x1a0f2e),
	HeaderBackground:     hex(0x241640),
	FoldBackground:       hex(0x1f1338),
	Text:                 hex(0xf5e9ff),
	Dim:                  hex(0x9a86c4),
	LineNumber:           hex(0x6e5a99),
	Accent:               hex(0xff2a9d),
	AddedBackground:      hex(0x0f3a3a),
	AddedChecked:         hex(0x172138),
	AddedMarker:          hex(0x2de2e6),
	AddedWord:            hex(0x136b6e),
	RemovedBackground:    hex(0x45103a),
	RemovedChecked:       hex(0x2a1233),
	RemovedMarker:        hex(0xff3864),
	RemovedWord:          hex(0x8a1f5c),
	WordText:             color.NRGBA{},
	ModifiedMarker:       hex(0xf9c80e),
	TickChecked:          hex(0x3d2a63),
	Fresh:                hex(0xf9c80e),
	Note:                 hex(0x5ad1ff),
	NoteBackground:       hex(0x15284a),
	AnnotationBackground: hex(0x2a1745),
	Selection:            color.NRGBA{0xff, 0x2a, 0x9d, 0x55},
	Match:                color.NRGBA{0xf9, 0xc8, 0x0e, 0x55},
	MatchCurrent:         color.NRGBA{0xff, 0x8b, 0x00, 0xaa},
	Jump:                 color.NRGBA{0x2d, 0xe2, 0xe6, 0x66},
	Hover:                color.NRGBA{0xff, 0x2a, 0x9d, 0x2a},
	ScrollTrack:          hex(0x1d1235),
	ScrollThumb:          color.NRGBA{0xb4, 0x8c, 0xff, 0x55},
	Syntax: map[syntax.Kind]color.Color{
		syntax.Plain:    hex(0xf5e9ff),
		syntax.Keyword:  hex(0xff2a9d),
		syntax.String:   hex(0x2de2e6),
		syntax.Number:   hex(0xf9c80e),
		syntax.Comment:  hex(0x8a78b8),
		syntax.Builtin:  hex(0xff8b00),
		syntax.Function: hex(0xb967ff),
	},
	Button:              hex(0x3d2a63),
	ButtonHover:         hex(0x4d3678),
	ButtonPressed:       hex(0x5c418e),
	ButtonOn:            hex(0x5a2a75),
	ButtonOnHover:       hex(0x6b3389),
	ButtonOnPressed:     hex(0x7c3c9e),
	Picked:              hex(0x8f1d63),
	PickedHover:         hex(0xa3246f),
	PickedPressed:       hex(0xb82c7d),
	Overlay:             color.NRGBA{0x0a, 0x05, 0x14, 0xaa},
	Creature:            hex(0x2de2e6),
	Shade:               color.NRGBA{0x0a, 0x05, 0x14, 0x77},
	Raised:              hex(0x2b1a4a),
	ListMark:            hex(0x9a86c4),
	ListSelected:        hex(0x4a1d5e),
	ListFocused:         hex(0x2e1c4d),
	ScrollHandle:        hex(0x5c418e),
	ScrollHandleHover:   hex(0x7553b0),
	ScrollHandlePressed: hex(0x8f66d1),
	CheckMark:           hex(0xffffff),
	Strong:              hex(0xffffff),
	Groups: []color.Color{
		hex(0xff2a9d),
		hex(0x2de2e6),
		hex(0xf9c80e),
		hex(0xb967ff),
		hex(0xff8b00),
		hex(0x39ff14),
	},
	Flagged: hex(0xff3864),
	Fade:    0.45,
	Effect:  Effect{Name: "scanlines", Strength: 0.2},
}
