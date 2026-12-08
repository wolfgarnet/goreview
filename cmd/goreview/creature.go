package main

import (
	"time"
)

// creatureFrame is how long each frame of the working creature shows.
const creatureFrame = 150 * time.Millisecond

// creatureBlink is every how many frames the creature blinks, for one frame.
const creatureBlink = 30

// creatureWidth is the creature's width in characters: every frame is
// this wide, so the text beside it stays put.
const creatureWidth = 7

// creature is a cow's head from the front, looking towards the text to its
// right and blinking now and then, as lines of text. elapsed picks the
// frame. It is meant to be calm to look at while work goes on.
func creature(elapsed time.Duration) []string {
	eyes := " (.o.o)" // the pupils to the right, towards the text
	if frame := int(elapsed / creatureFrame); frame%creatureBlink == creatureBlink-1 {
		eyes = " ( - -)"
	}
	return []string{" ^____^", eyes, "  (oo) "}
}
