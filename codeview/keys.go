package codeview

import (
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// typed reports whether character was typed this tick. Ebiten keys are
// physical positions, so keys named for what they mean (c for comment, [
// for previous) are matched by the character they type: on another layout
// the key labelled c, or AltGr+8 for [, still works. Holding a key repeats
// the character, at the system's rate.
func typed(character rune) bool {
	for _, input := range ebiten.AppendInputChars(nil) {
		if input == character {
			return true
		}
	}
	return false
}

// releaseTrigger fires once a typed character's key comes up, for keys that
// open a text input: opened sooner, the input could catch the character or
// its key repeat.
type releaseTrigger struct {
	armed bool
	// waited is set after the tick the character came in, so the trigger
	// never fires in the tick the input could still read it.
	waited bool
	// held are the keys down when the character came in; the one that typed
	// it is among them.
	held []ebiten.Key
}

// update arms the trigger when character is typed while allowed, and
// reports true in the first later tick with all the keys then held up.
// Typed while not allowed, as into an open editor, it disarms.
func (trigger *releaseTrigger) update(character rune, allowed bool) bool {
	if typed(character) {
		trigger.armed, trigger.waited = allowed, false
		trigger.held = heldKeys()
		return false
	}
	if !trigger.armed {
		return false
	}
	if !trigger.waited {
		trigger.waited = true
		return false
	}
	for _, key := range trigger.held {
		if ebiten.IsKeyPressed(key) {
			return false
		}
	}
	trigger.armed = false
	return true
}

// cancel disarms the trigger, as when the view loses the keys before the
// release.
func (trigger *releaseTrigger) cancel() { trigger.armed = false }

// modifierKeys are left out of a trigger's held keys: Shift can stay down
// after a capital without holding the trigger back.
var modifierKeys = []ebiten.Key{
	ebiten.KeyShift, ebiten.KeyShiftLeft, ebiten.KeyShiftRight,
	ebiten.KeyAlt, ebiten.KeyAltLeft, ebiten.KeyAltRight,
	ebiten.KeyControl, ebiten.KeyControlLeft, ebiten.KeyControlRight,
	ebiten.KeyMeta, ebiten.KeyMetaLeft, ebiten.KeyMetaRight,
}

func heldKeys() []ebiten.Key {
	var held []ebiten.Key
	for _, key := range inpututil.AppendPressedKeys(nil) {
		if !slices.Contains(modifierKeys, key) {
			held = append(held, key)
		}
	}
	return held
}

// handleBrowseKeys are the keys while browsing: moving, finding, going
// back and forward, copying. What reviews (checks, notes, steps between
// changes and files) is off.
func (view *CodeView) handleBrowseKeys(shift bool, page float64) {
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	switch {
	case typed('/') && view.OnFind != nil:
		view.OnFind()
	case inpututil.IsKeyJustPressed(ebiten.KeyF3) && shift:
		view.FindAgain(-1)
	case inpututil.IsKeyJustPressed(ebiten.KeyF3):
		view.FindAgain(1)
	case inpututil.IsKeyJustPressed(ebiten.KeyBackspace), alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft):
		if view.OnBack != nil {
			view.OnBack()
		}
	case alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowRight):
		if view.OnForward != nil {
			view.OnForward()
		}
	case controlPressed():
		if inpututil.IsKeyJustPressed(ebiten.KeyF) && view.OnFind != nil {
			view.OnFind()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyC) {
			view.copy()
		}
	case repeating(ebiten.KeyJ), repeating(ebiten.KeyArrowDown):
		view.scrollTarget += 2
	case repeating(ebiten.KeyK), repeating(ebiten.KeyArrowUp):
		view.scrollTarget -= 2
	case repeating(ebiten.KeyPageDown):
		view.scrollTarget += page
	case repeating(ebiten.KeyPageUp):
		view.scrollTarget -= page
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		view.ScrollToTop()
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		view.ScrollToEnd()
	case repeating(ebiten.KeyH), repeating(ebiten.KeyArrowLeft):
		view.scrollColumn -= 4
	case repeating(ebiten.KeyL), repeating(ebiten.KeyArrowRight):
		view.scrollColumn += 4
	case typed('A') && view.OnActivity != nil:
		view.OnActivity()
	case typed('L') && view.OnHistory != nil:
		view.OnHistory(false)
	case typed('F') && view.OnHistory != nil:
		view.OnHistory(true)
	case typed('b') && view.OnBlame != nil:
		view.OnBlame()
	// A commit's change, from the history, steps as a review does.
	case view.InSource():
	case typed(']'):
		view.StepFile(1)
	case typed('['):
		view.StepFile(-1)
	case typed('n'), repeating(ebiten.KeyF7) && !shift:
		view.StepChange(1)
	case typed('N'), repeating(ebiten.KeyF7) && shift:
		view.StepChange(-1)
	case typed('e'):
		view.ToggleAllFolds()
	}
}
