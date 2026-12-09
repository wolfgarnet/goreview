// Package themes holds goreview's colours: its theme, which adds the
// review's and the code's colours to the window's (look.Theme), and the
// built-in themes. It knows nothing of the window, so the settings can
// check a theme too.
package themes

import (
	"image/color"
	"maps"

	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/syntax"
)

// Theme is the window's colours: the chrome every window has, then the
// review's and the code's.
type Theme struct {
	look.Theme

	// FoldBackground is behind folded lines.
	FoldBackground    color.Color
	LineNumber        color.Color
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
	MatchCurrent         color.Color
	Jump                 color.Color
	Hover                color.Color
	Syntax               map[syntax.Kind]color.Color
	// Groups tell change groups apart, by their place in the list, as bars
	// beside the code; Flagged marks a change not mechanical in a group
	// said to be.
	Groups  []color.Color
	Flagged color.Color

	// Fade is how far code in a checked change fades towards the
	// background, from 0 to 1.
	Fade float64
	// Styles are the code's kinds drawn bold or italic. Built-in themes
	// have none.
	Styles map[syntax.Kind]look.Style
	// follows is the theme a live theme reads code's colours and styles
	// from, which depend on each span's fallback.
	follows *Theme
}

// roleDefaults are the colours the window's roles follow in goreview,
// where a theme leaves them out: each is what that part of the window was
// drawn in before it had a role.
var roleDefaults = map[string]string{
	"notice":            "fresh",
	"problem":           "removedMarker",
	"link":              "note",
	"highlight":         "fresh",
	"matchText":         "note",
	"border":            "tickChecked",
	"tooltipBackground": "foldBackground",
}

// RoleDefaults are the colours the window's roles follow; see look.Roled.
func (Theme) RoleDefaults() map[string]string { return maps.Clone(roleDefaults) }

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
func (theme Theme) CodeStyle(kind syntax.Kind, base syntax.Kind) look.Style {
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
// reviewer picks another. It holds colours only: Fade, Palette and Styles
// are left out, so dim with the theme itself. Code and CodeStyle read the
// theme itself.
func (theme *Theme) Live() Theme {
	return look.Live(theme)
}

// LiveRest makes a live theme follow the colours look.Live leaves to it:
// the code's, by kind, and the groups'.
func (theme *Theme) LiveRest(from *Theme) {
	theme.follows = from
	theme.Syntax = map[syntax.Kind]color.Color{}
	for kind := syntax.Plain; kind <= syntax.LastKind; kind++ {
		base, later := syntax.Fallback[kind]
		if !later {
			base = kind
		}
		theme.Syntax[kind] = look.LiveColour(func() color.Color { return from.Code(kind, base) })
	}
	for index := range from.Groups {
		theme.Groups = append(theme.Groups, look.LiveColour(func() color.Color {
			groups := from.Groups // another theme may have fewer
			return groups[index%len(groups)]
		}))
	}
}

// Names are the themes there are, the default first: the values of
// display.theme.
var Names = []string{"dark", "light", "retro", "salary"}

// Themes are the themes by name.
var Builtin = map[string]Theme{"dark": Dark, "light": Light, "retro": Retro, "salary": Salary}

// Dark is the default theme.
var Dark = look.WithRoles(Theme{
	Theme: look.Theme{
		Background:          hex(0x0d1117),
		HeaderBackground:    hex(0x161b22),
		Text:                hex(0xe6edf3),
		Dim:                 hex(0x7d8590),
		Accent:              hex(0x2f81f7),
		Selection:           color.NRGBA{0x38, 0x8b, 0xfd, 0x66},
		Match:               color.NRGBA{0xbb, 0x80, 0x09, 0x66},
		ScrollTrack:         hex(0x10151c),
		ScrollThumb:         color.NRGBA{0x8b, 0x94, 0x9e, 0x40},
		Button:              hex(0x30363d),
		ButtonHover:         hex(0x3d444d),
		ButtonPressed:       hex(0x48505a),
		ButtonOn:            hex(0x48505a),
		ButtonOnHover:       hex(0x525a64),
		ButtonOnPressed:     hex(0x5a626c),
		Picked:              hex(0x2f5a8f),
		PickedHover:         hex(0x38669e),
		PickedPressed:       hex(0x4272ad),
		Overlay:             color.NRGBA{0, 0, 0, 0x99},
		Creature:            hex(0xe3b341),
		Shade:               color.NRGBA{0, 0, 0, 0x66},
		Raised:              hex(0x1d232b),
		ListMark:            hex(0x7d8590),
		ListSelected:        hex(0x1f3a5f),
		ListFocused:         hex(0x21262d),
		ScrollHandle:        hex(0x48505a),
		ScrollHandleHover:   hex(0x606872),
		ScrollHandlePressed: hex(0x707882),
		CheckMark:           hex(0xffffff),
		Strong:              hex(0xffffff),
	},
	FoldBackground:       hex(0x131a24),
	LineNumber:           hex(0x56606b),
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
	MatchCurrent:         color.NRGBA{0xff, 0xb0, 0x20, 0xaa},
	Jump:                 color.NRGBA{0x3f, 0xb9, 0x50, 0x80},
	Hover:                color.NRGBA{0x38, 0x8b, 0xfd, 0x33},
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
})

// Light is dark text on white. Its colours fill the dark theme's roles
// at contrasts that read on a light background: code keeps its colours'
// meaning, keywords red, strings blue, functions purple, comments grey.
var Light = look.WithRoles(Theme{
	Theme: look.Theme{
		Background:          hex(0xffffff),
		HeaderBackground:    hex(0xf6f8fa),
		Text:                hex(0x1f2328),
		Dim:                 hex(0x656d76),
		Accent:              hex(0x0969da),
		Selection:           color.NRGBA{0x09, 0x69, 0xda, 0x33},
		Match:               color.NRGBA{0xd4, 0xa7, 0x2c, 0x66},
		ScrollTrack:         hex(0xf0f2f4),
		ScrollThumb:         color.NRGBA{0x65, 0x6d, 0x76, 0x55},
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
	},
	FoldBackground:       hex(0xf0f3f6),
	LineNumber:           hex(0x8c959f),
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
	MatchCurrent:         color.NRGBA{0xff, 0xb0, 0x20, 0xaa},
	Jump:                 color.NRGBA{0x1a, 0x7f, 0x37, 0x55},
	Hover:                color.NRGBA{0x09, 0x69, 0xda, 0x1a},
	Syntax: map[syntax.Kind]color.Color{
		syntax.Plain:    hex(0x1f2328),
		syntax.Keyword:  hex(0xcf222e),
		syntax.String:   hex(0x0a3069),
		syntax.Number:   hex(0x0550ae),
		syntax.Comment:  hex(0x6e7781),
		syntax.Builtin:  hex(0x953800),
		syntax.Function: hex(0x8250df),
	},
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
})

// Salary is light text on near-black green, in an older web palette:
// header greens for the buttons, selections and added lines, its reds for
// what is removed, oranges for what needs a look, slate greys for quiet
// text.
var Salary = look.WithRoles(Theme{
	Theme: look.Theme{
		Background:          hex(0x03190a),
		HeaderBackground:    hex(0x03190a),
		Text:                hex(0xf7f7f7),
		Dim:                 hex(0x9aafc4),
		Accent:              hex(0x37a914),
		Selection:           color.NRGBA{0x37, 0xa9, 0x14, 0x55},
		Match:               color.NRGBA{0xff, 0xa8, 0x00, 0x55},
		ScrollTrack:         hex(0x021407),
		ScrollThumb:         color.NRGBA{0x37, 0xa9, 0x14, 0x40},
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
	},
	FoldBackground:       hex(0x062410),
	LineNumber:           hex(0x607891),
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
	MatchCurrent:         color.NRGBA{0xf6, 0x93, 0x06, 0xaa},
	Jump:                 color.NRGBA{0x2f, 0xb3, 0x4b, 0x66},
	Hover:                color.NRGBA{0x37, 0xa9, 0x14, 0x2a},
	Syntax: map[syntax.Kind]color.Color{
		syntax.Plain:    hex(0xf7f7f7),
		syntax.Keyword:  hex(0x37a914),
		syntax.String:   hex(0xaaddaa),
		syntax.Number:   hex(0xf9b4a8),
		syntax.Comment:  hex(0x7f8fa4),
		syntax.Builtin:  hex(0x259af3),
		syntax.Function: hex(0xffa800),
	},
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
})

// Retro is neon on an eighties night: deep purple, hot pink, cyan and
// yellow, with chrome-white text. Added lines glow cyan, removed ones pink.
var Retro = look.WithRoles(Theme{
	Theme: look.Theme{
		Background:          hex(0x1a0f2e),
		HeaderBackground:    hex(0x241640),
		Text:                hex(0xf5e9ff),
		Dim:                 hex(0x9a86c4),
		Accent:              hex(0xff2a9d),
		Selection:           color.NRGBA{0xff, 0x2a, 0x9d, 0x55},
		Match:               color.NRGBA{0xf9, 0xc8, 0x0e, 0x55},
		ScrollTrack:         hex(0x1d1235),
		ScrollThumb:         color.NRGBA{0xb4, 0x8c, 0xff, 0x55},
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
		Effect:              look.Effect{Name: "scanlines", Strength: 0.2},
	},
	FoldBackground:       hex(0x1f1338),
	LineNumber:           hex(0x6e5a99),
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
	MatchCurrent:         color.NRGBA{0xff, 0x8b, 0x00, 0xaa},
	Jump:                 color.NRGBA{0x2d, 0xe2, 0xe6, 0x66},
	Hover:                color.NRGBA{0xff, 0x2a, 0x9d, 0x2a},
	Syntax: map[syntax.Kind]color.Color{
		syntax.Plain:    hex(0xf5e9ff),
		syntax.Keyword:  hex(0xff2a9d),
		syntax.String:   hex(0x2de2e6),
		syntax.Number:   hex(0xf9c80e),
		syntax.Comment:  hex(0x8a78b8),
		syntax.Builtin:  hex(0xff8b00),
		syntax.Function: hex(0xb967ff),
	},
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
})
