package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCreature(t *testing.T) {
	open := []string{" ^____^", " (.o.o)", "  (oo) "}
	blinking := []string{" ^____^", " ( - -)", "  (oo) "}
	blinks := 0
	for frame := 0; frame < 3*creatureBlink; frame++ {
		lines := creature(time.Duration(frame) * creatureFrame)
		for _, line := range lines {
			assert.Len(t, []rune(line), creatureWidth, "as wide in every frame, so the text beside it stays put")
		}
		if lines[1] == blinking[1] {
			blinks++
			assert.Equal(t, blinking, lines)
		} else {
			assert.Equal(t, open, lines)
		}
	}
	assert.Equal(t, 3, blinks, "it blinks once in a while, one frame at a time")
	assert.Equal(t, open, creature(0), "eyes open at the start")
}

func TestGripSize(t *testing.T) {
	tests := []struct {
		name      string
		reach     int
		scale     float64
		length    float32
		thickness float32
	}{
		{"at scale 1", 6, 1, 52, 3},
		{"at scale 2", 12, 2, 104, 6},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			length, thickness := gripSize(test.reach, test.scale)
			assert.Equal(t, test.length, length)
			assert.Equal(t, test.thickness, thickness)
		})
	}
}
