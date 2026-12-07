package codeview

import (
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
)

// maxScopeSlots is how many scope bars stand side by side; more share the
// last.
const maxScopeSlots = 3

// scopeSlots gives each annotation with a scope a place for its bar, the
// lowest not taken by another whose lines overlap, so a bar keeps its place
// all the way down. Annotations without a scope get -1.
func scopeSlots(annotations []Annotation) []int {
	slots := make([]int, len(annotations))
	var order []int
	for index, annotation := range annotations {
		slots[index] = -1
		if annotation.Scope && annotation.Line >= 0 {
			order = append(order, index)
		}
	}
	sort.SliceStable(order, func(first int, second int) bool {
		return annotations[order[first]].First < annotations[order[second]].First
	})
	// ends holds the last line of the annotation in each slot.
	var ends []int
	for _, index := range order {
		annotation := annotations[index]
		slot := 0
		for slot < len(ends) && ends[slot] >= annotation.First {
			slot++
		}
		if slot == len(ends) {
			ends = append(ends, 0)
		}
		ends[slot] = annotation.Line
		slots[index] = min(slot, maxScopeSlots-1)
	}
	return slots
}

// scopeLines are the lines the annotations' scopes cover, kept out of
// folds.
func scopeLines(annotations []Annotation) []int {
	var lines []int
	for _, annotation := range annotations {
		if !annotation.Scope || annotation.Line < 0 {
			continue
		}
		for line := max(annotation.First, 0); line <= annotation.Line; line++ {
			lines = append(lines, line)
		}
	}
	return lines
}

// Sides a scope is drawn on in split rows; either in unified rows.
const (
	scopeEither = iota
	scopeOld
	scopeNew
)

// covers says whether an annotation's scope covers a line on a side.
func (annotation Annotation) covers(line int, side int) bool {
	if !annotation.Scope || line < annotation.First || line > annotation.Line {
		return false
	}
	return side == scopeEither || (side == scopeOld) == annotation.Old
}

// HighlightAnnotation boxes the scope of the annotation with key, as when
// it is picked elsewhere; "" boxes only open ones.
func (view *CodeView) HighlightAnnotation(key string) { view.highlight = key }

// drawScopeBars draws the bars of the scopes covering a line, left of the
// code that starts at codeX.
func (view *CodeView) drawScopeBars(body *ebiten.Image, codeX float64, top float64, line int, side int) {
	if line < 0 {
		return
	}
	width := 2 * view.scale
	for index, annotation := range view.annotations[view.file] {
		if index >= len(view.scopeSlot) || !annotation.covers(line, side) {
			continue
		}
		x := codeX - 0.6*view.characterWidth - float64(view.scopeSlot[index])*(width+view.scale)
		fillFloat(body, x, top, width, view.lineHeight, view.toneColour(annotation.Tone))
	}
}

// drawScopeBoxes boxes the lines of every open or highlighted scope, in its
// pane.
func (view *CodeView) drawScopeBoxes(body *ebiten.Image, geometry layout) {
	border := max(1, view.scale)
	for _, annotation := range view.annotations[view.file] {
		if !annotation.Scope || annotation.Line < 0 || !view.isOpen(annotation) && annotation.Key != view.highlight {
			continue
		}
		first, last := view.rowOfLine(max(annotation.First, 0)), view.rowOfLine(annotation.Line)
		left, right := geometry.codeX, float64(geometry.body.Max.X)
		if geometry.split {
			if annotation.Old {
				right = geometry.dividerX
			} else {
				left = geometry.rightCodeX
			}
		}
		left -= 0.3 * view.characterWidth
		right -= border
		top := float64(geometry.body.Min.Y) + (float64(first)-view.scroll)*view.lineHeight
		bottom := float64(geometry.body.Min.Y) + (float64(last+1)-view.scroll)*view.lineHeight
		colour := view.toneColour(annotation.Tone)
		fillFloat(body, left, top, right-left, border, colour)
		fillFloat(body, left, bottom-border, right-left, border, colour)
		fillFloat(body, left, top, border, bottom-top, colour)
		fillFloat(body, right-border, top, border, bottom-top, colour)
	}
}
