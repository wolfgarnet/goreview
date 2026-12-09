package codeview

import (
	"bytes"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"

	"github.com/wolfgarnet/goreview/themes"
)

// styleSources are Go Mono's bold, italic and bold italic faces, read once
// when code is first drawn in one.
var styleSources = sync.OnceValue(func() map[themes.Style]*text.GoTextFaceSource {
	sources := map[themes.Style]*text.GoTextFaceSource{}
	for style, data := range map[themes.Style][]byte{
		themes.Bold: gomonobold.TTF, themes.Italic: gomonoitalic.TTF, themes.Bold | themes.Italic: gomonobolditalic.TTF,
	} {
		// The fonts are built in: they read.
		if source, err := text.NewGoTextFaceSource(bytes.NewReader(data)); err == nil {
			sources[style] = source
		}
	}
	return sources
})

// styledFace is the view's face in a style, at the view's size.
func (view *CodeView) styledFace(style themes.Style) *text.GoTextFace {
	if style == 0 {
		return view.face
	}
	if face, ok := view.styledFaces[style]; ok {
		return face
	}
	source, ok := styleSources()[style]
	if !ok {
		return view.face
	}
	face := &text.GoTextFace{Source: source, Size: view.face.Size}
	if view.styledFaces == nil {
		view.styledFaces = map[themes.Style]*text.GoTextFace{}
	}
	view.styledFaces[style] = face
	return face
}
