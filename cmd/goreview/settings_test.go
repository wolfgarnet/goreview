package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/config"
)

// pickSetting types query and selects the entry labelled label.
func pickSetting(t *testing.T, application *app, query string, label string) *commandEntry {
	t.Helper()
	line := application.commands
	line.input.SetText(query)
	application.buildCommands()
	for index, entry := range line.entries {
		if !entry.heading && entry.label == label {
			line.selected = index
			return entry
		}
	}
	t.Fatalf("%q not listed for %q: %v", label, query, commandLabels(line))
	return nil
}

func TestSettingNumber(t *testing.T) {
	application := commandApp(t)
	application.loader = nil // no reload here: that is r's, tested with it
	application.openCommandLine()
	line := application.commands

	entry := pickSetting(t, application, "tabw", "display.tabWidth")
	assert.Equal(t, "4", entry.hint, "its value")
	assert.Equal(t, "columns a tab spans, in code and notes", entry.detail)

	application.runCommand()
	require.NotNil(t, line.editing)
	assert.True(t, line.open)
	assert.Equal(t, "4", line.input.GetText(), "the value to edit")

	line.input.SetText("x")
	application.buildCommands()
	application.runCommand()
	assert.Equal(t, "# display.tabWidth is a whole number", commandLabels(line)[0], "refused, saying why")
	assert.Equal(t, 4, application.settings.Display.TabWidth)

	line.input.SetText("8")
	application.buildCommands()
	assert.Equal(t, []string{"# display.tabWidth is a whole number", "Set to 8"}, commandLabels(line))
	application.runCommand()
	assert.Equal(t, 8, application.settings.Display.TabWidth)
	assert.Equal(t, 8, application.tabWidth)
	assert.False(t, line.open, "set and done")
	assert.Nil(t, line.editing)
	assert.Contains(t, application.notices.Notice(), "display.tabWidth is 8 until goreview exits")

	application.openCommandLine()
	assert.Equal(t, "tabw", line.input.GetText(), "the query typed for it, not the value")
	assert.Nil(t, line.editing)
}

func TestSettingSwitchAndChoice(t *testing.T) {
	application := commandApp(t)
	application.openCommandLine()
	line := application.commands

	pickSetting(t, application, "markview", "github.markViewed")
	application.runCommand()
	assert.True(t, application.markViewed, "a switch flips on Enter")
	assert.False(t, line.open, "and the box closes")

	application.openCommandLine()
	pickSetting(t, application, "layout", "display.layout")
	application.runCommand()
	assert.Equal(t, []string{"# Set display.layout (now unified)", "unified", "split"}, commandLabels(line))
	assert.Equal(t, "now", line.entries[1].hint)
	line.selected = 2
	application.runCommand()
	assert.False(t, line.open)
	assert.True(t, application.view.Split())
	assert.Equal(t, "split", application.settings.Display.Layout)
}

func TestSettingFixed(t *testing.T) {
	application := commandApp(t)
	application.openCommandLine()
	entry := pickSetting(t, application, "fontsize", "display.fontSize")
	assert.Contains(t, entry.detail, "-fontsize")
	application.runCommand()
	assert.Contains(t, application.notices.Notice(), "the font is made at start")
	assert.Equal(t, config.Default().Display.FontSize, application.settings.Display.FontSize)
}

func TestShowAllSettings(t *testing.T) {
	application := commandApp(t)
	application.openCommandLine()
	line := application.commands
	pickSetting(t, application, "settings", "Show all settings")
	application.runCommand()
	assert.Equal(t, sectionSettings, line.expanded)
	assert.Equal(t, "", line.input.GetText())
	assert.Len(t, sectionLabels(line, sectionSettings), len(config.Keys()))
}

func TestSettingComment(t *testing.T) {
	assert.Equal(t, "what each Explain entry in the right-click menu asks", settingComment("ai.explain.change"), "its section's")
	assert.Equal(t, "", settingComment("no.such"))
}
