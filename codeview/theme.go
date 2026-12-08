package codeview

import (
	"image/color"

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
