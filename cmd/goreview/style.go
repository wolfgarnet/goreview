package main

import (
	"fmt"
	"image/color"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/markdown"
	"github.com/wolfgarnet/goreview/syntax"
)

// markdownStyle colours Markdown, in descriptions and AI answers, from the
// code's palette: headings like builtins, code like strings, links like
// notes.
var markdownStyle = markdown.Style{
	Heading:  hexColour(codeview.DarkTheme.Syntax[syntax.Builtin]),
	Strong:   "#ffffff",
	Emphasis: hexColour(codeview.DarkTheme.Syntax[syntax.Function]),
	Code:     hexColour(codeview.DarkTheme.Syntax[syntax.String]),
	Link:     hexColour(codeview.DarkTheme.Note),
	Dim:      hexColour(codeview.DarkTheme.Dim),
}

func hexColour(colour color.Color) string {
	value := color.NRGBAModel.Convert(colour).(color.NRGBA)
	return fmt.Sprintf("#%02x%02x%02x", value.R, value.G, value.B)
}
