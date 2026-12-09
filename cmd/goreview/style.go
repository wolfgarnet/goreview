package main

import (
	"fmt"
	"image/color"

	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/syntax"
)

// markdownStyle colours Markdown, in descriptions and AI answers, from the
// code's palette: headings like builtins, code like strings, links like
// notes.
func (app *app) markdownStyle() markdown.Style {
	theme := app.theme
	return markdown.Style{
		Heading:  hexColour(theme.Syntax[syntax.Builtin]),
		Strong:   hexColour(theme.Strong),
		Emphasis: hexColour(theme.Syntax[syntax.Function]),
		Code:     hexColour(theme.Syntax[syntax.String]),
		Link:     hexColour(theme.Link),
		Dim:      hexColour(theme.Dim),
	}
}

func hexColour(colour color.Color) string {
	value := color.NRGBAModel.Convert(colour).(color.NRGBA)
	return fmt.Sprintf("#%02x%02x%02x", value.R, value.G, value.B)
}
