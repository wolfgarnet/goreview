package codeview

import (
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
)

// styledFace is the view's face in a style, at the view's size.
func (view *CodeView) styledFace(style look.Style) *text.GoTextFace {
	if style == 0 {
		return view.face
	}
	if face, ok := view.styledFaces[style]; ok {
		return face
	}
	face, err := fonts.Face(style, view.face.Size)
	if err != nil {
		return view.face // built in, so never; plain still draws
	}
	if view.styledFaces == nil {
		view.styledFaces = map[look.Style]*text.GoTextFace{}
	}
	view.styledFaces[style] = face
	return face
}
