package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/ask"
)

// slowAgent takes long enough to be stopped.
var slowAgent = ask.Agent{Name: "slow", Arguments: func(string) []string { return []string{"sh", "-c", "sleep 5"} }}

func TestEscapeClosesOneThingAtATime(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	file := application.view.Review().Files[0]
	application.startAsk(file, 0, "")
	application.find()
	require.True(t, application.search.open)
	require.True(t, application.asker.open)

	assert.True(t, application.window.Escape())
	assert.False(t, application.search.open, "the search goes before the AI panel")
	assert.True(t, application.asker.open)

	assert.True(t, application.window.Escape())
	assert.False(t, application.asker.open)

	assert.False(t, application.window.Escape(), "nothing left: a second press quits")
}

func TestEscapeStopsAQuestionBeforeClosingIt(t *testing.T) {
	application := groupsApp(t, t.TempDir(), slowAgent)
	file := application.view.Review().Files[0]
	application.startAsk(file, 0, "")
	application.submitQuestion("Why?")
	require.True(t, application.asker.running)

	assert.True(t, application.window.Escape())
	assert.False(t, application.asker.running, "stopped")
	assert.True(t, application.asker.open, "and still on show")
}

func TestOverlaysTakeTheInput(t *testing.T) {
	application := settingsApp(t)
	assert.Nil(t, application.window.TopOverlay())
	assert.False(t, application.window.TakesKeys())

	application.openSettingsPage()
	require.NotNil(t, application.window.TopOverlay())
	assert.True(t, application.window.TakesKeys())

	application.openSettingModal("fold.minimum")
	application.window.TopOverlay().Update() // as a tick does: the modal's
	application.closeSettingModal()
	assert.True(t, application.settingsPageOpen(), "the page stays under the modal")
	application.closeSettingsPage()
	assert.Nil(t, application.window.TopOverlay())
}
