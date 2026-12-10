package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/store"
)

func TestDoubleShift(t *testing.T) {
	// Each step is a tick: S Shift held, . released, x another key held,
	// X Shift and another key held.
	testCases := []struct {
		name  string
		ticks string
		want  bool
	}{
		{"two quick taps", "SS..SS.", true},
		{"one tap", "SS......", false},
		{"first held too long", "SSSSSSSSSSSSSSSSSSSSS..SS.", false},
		{"second held too long", "SS..SSSSSSSSSSSSSSSSSSSSS.", false},
		{"too slow between: the second is a new first", "SS" + "...................." + "SS..SS.", true},
		{"another key spoils it", "SS..xSS.", false},
		{"Shift held for a letter, then one tap", "SSXSS..SS.", false},
		{"Shift held for a letter, then a double tap", "SSXSS..SS..SS.", true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var tap doubleShift
			fired := false
			for tick, state := range testCase.ticks {
				if tap.update(tick, state == 'S' || state == 'X', state != 'x' && state != 'X') {
					fired = true
				}
			}
			assert.Equal(t, testCase.want, fired)
		})
	}
}

func commandApp(t *testing.T) *app {
	application := askApp(t, echoAgent)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	application.face = &face
	application.settings = config.Default()
	application.newCommandLine(&face, filepath.Join(t.TempDir(), "recent.json"))
	return application
}

func commandLabels(line *commandLine) []string {
	var labels []string
	for _, entry := range line.entries {
		if entry.heading {
			labels = append(labels, "# "+entry.label)
		} else {
			labels = append(labels, entry.label)
		}
	}
	return labels
}

func TestCommandLineLists(t *testing.T) {
	application := commandApp(t)
	line := application.commands
	application.openCommandLine()
	require.True(t, line.open)
	labels := commandLabels(line)
	assert.Equal(t, "# Actions", labels[0], "no recent entries yet")
	assert.Contains(t, labels, "Next change")
	assert.Contains(t, labels, "Quit goreview")
	assert.Equal(t, 1, line.selected, "the first entry, past its heading")

	line.input.SetText("nxtfil")
	application.buildCommands()
	assert.Equal(t, []string{"# Actions", "Next file"}, commandLabels(line))

	line.input.SetText("zzzz")
	application.buildCommands()
	assert.Empty(t, line.entries)
	assert.Equal(t, -1, line.selected)
}

func TestCommandLineRunsAndRemembers(t *testing.T) {
	application := commandApp(t)
	line := application.commands
	application.openCommandLine()
	line.input.SetText("side by side")
	application.buildCommands()
	application.runCommand()
	assert.False(t, line.open, "closed once run")
	assert.True(t, application.view.Split(), "ran")

	saved, err := store.ReadRecent(line.recentPath)
	require.NoError(t, err)
	assert.Equal(t, []store.Recent{{Kind: "action", ID: "Show side by side"}}, saved)

	application.rememberCommand(store.Recent{Kind: "action", ID: "Next file"})
	application.openCommandLine()
	assert.Equal(t, "side by side", line.input.GetText(), "opens with the query last run")
	line.input.SetText("")
	application.buildCommands()
	labels := commandLabels(line)
	assert.Equal(t, []string{"# Recent", "Next file"}, labels[:2], "recent first; one not possible now left out")
	assert.NotContains(t, labels[2:], "Next file", "not listed twice")
	assert.Contains(t, labels, fmt.Sprintf("… %d more", len(application.actions())-1-sectionCap), "actions cut while recent shows")
}

func TestCommandLineMore(t *testing.T) {
	application := commandApp(t)
	line := application.commands
	application.rememberCommand(store.Recent{Kind: "action", ID: "Next file"})
	application.openCommandLine()
	for index, entry := range line.entries {
		if entry.more > 0 {
			line.selected = index
		}
	}
	application.runCommand()
	assert.True(t, line.open, "… more opens the section, not runs")
	assert.Equal(t, sectionActions, line.expanded)
	labels := commandLabels(line)
	assert.Equal(t, "# Actions", labels[0], "only that section")
	assert.Len(t, labels, len(application.actions()), "every action but the recent one, under its heading")

	assert.True(t, application.commandKey(ebiten.KeyBackspace, false, false), "Backspace past the text goes back")
	assert.Equal(t, "", line.expanded)
	line.input.SetText("x")
	assert.False(t, application.commandKey(ebiten.KeyBackspace, false, false), "with text, Backspace edits")
}

func TestCommandLineMoves(t *testing.T) {
	application := commandApp(t)
	line := application.commands
	application.rememberCommand(store.Recent{Kind: "action", ID: "Next file"})
	application.openCommandLine()
	assert.Equal(t, 1, line.selected)
	application.commandKey(ebiten.KeyDown, false, false)
	assert.Equal(t, 3, line.selected, "past the Actions heading")
	application.commandKey(ebiten.KeyUp, false, false)
	application.commandKey(ebiten.KeyUp, false, false)
	assert.Equal(t, len(line.entries)-1, line.selected, "wraps to the last")
	application.commandKey(ebiten.KeyDown, false, false)
	assert.Equal(t, 1, line.selected, "and back to the first")
	assert.False(t, application.commandKey(ebiten.KeyLeft, false, false), "other keys go to the query")
}

func TestQuitAction(t *testing.T) {
	application := commandApp(t)
	for _, action := range application.actions() {
		if action.Name == "Quit goreview" {
			action.Run()
		}
	}
	assert.True(t, application.window.Quitting())
}

func TestCommandLineOpensWithTheLastQuery(t *testing.T) {
	application := commandApp(t)
	line := application.commands
	application.openCommandLine()
	line.input.SetText("all folds")
	application.buildCommands()
	application.runCommand()

	application.openCommandLine()
	assert.Equal(t, "all folds", line.input.GetText())
	assert.True(t, line.input.Text().HasSelection(), "selected: typing replaces it")
	assert.Equal(t, "Open or close all folds", line.entries[line.selected].label, "the list for it, Enter runs it again")

	line.input.SetText("nothing run")
	application.buildCommands()
	application.closeCommandLine()
	application.openCommandLine()
	assert.Equal(t, "all folds", line.input.GetText(), "a query closed without running isn't kept")
}
