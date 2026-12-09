package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTargetTooltips(t *testing.T) {
	application := settingsApp(t)
	application.openSettingsPage()
	assert.Equal(t, "Your settings, for every repository: "+homeShort(application.layers[0].Base)+".yaml", application.targetTooltip(0))
	assert.Contains(t, application.targetTooltip(1), "shared with everyone who clones it: ")
	assert.Contains(t, application.targetTooltip(1), ".goreview.yml", "the file there")
	assert.Contains(t, application.targetTooltip(2), "never committed")
}

func TestButtonsHaveTooltips(t *testing.T) {
	application := settingsApp(t)
	modal := editInModal(t, application, "display.layout")
	for _, button := range append(append(modal.targets, modal.buttons...), modal.save, modal.remove) {
		assert.Len(t, button.GetWidget().ToolTips, 1)
	}
}
