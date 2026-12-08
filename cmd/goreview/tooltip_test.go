package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWrapWords(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		columns int
		want    string
	}{
		{"short", "Copy the answer.", 20, "Copy the answer."},
		{"broken between words", "Write the value where Save to points", 16, "Write the value\nwhere Save to\npoints"},
		{"a long word left whole", "see ~/.config/goreview/config.yaml now", 10, "see\n~/.config/goreview/config.yaml\nnow"},
		{"spaces squeezed", "  a   b  ", 10, "a b"},
		{"empty", "", 10, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, wrapWords(test.text, test.columns))
		})
	}
}

func TestTargetTooltips(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	assert.Equal(t, "Your settings, for every repository: "+homeShort(application.layers[0].Base)+".yaml", application.targetTooltip(0))
	assert.Contains(t, application.targetTooltip(1), "shared with everyone who clones it: ")
	assert.Contains(t, application.targetTooltip(1), ".goreview.yml", "the file there")
	assert.Contains(t, application.targetTooltip(2), "never committed")
	assert.Equal(t, "Use the value until goreview exits. No file changes.", application.targetTooltip(3))
}

func TestButtonsHaveTooltips(t *testing.T) {
	application := settingsApp(t)
	modal := editInModal(t, application, "display.layout")
	for _, button := range append(append(modal.targets, modal.buttons...), modal.save, modal.remove) {
		assert.Len(t, button.GetWidget().ToolTips, 1)
	}
}
