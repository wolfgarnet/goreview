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

	assert.True(t, application.escapeTaken())
	assert.False(t, application.search.open, "the search goes before the AI panel")
	assert.True(t, application.asker.open)

	assert.True(t, application.escapeTaken())
	assert.False(t, application.asker.open)

	assert.False(t, application.escapeTaken(), "nothing left: a second press quits")
}

func TestEscapeStopsAQuestionBeforeClosingIt(t *testing.T) {
	application := groupsApp(t, t.TempDir(), slowAgent)
	file := application.view.Review().Files[0]
	application.startAsk(file, 0, "")
	application.submitQuestion("Why?")
	require.True(t, application.asker.running)

	assert.True(t, application.escapeTaken())
	assert.False(t, application.asker.running, "stopped")
	assert.True(t, application.asker.open, "and still on show")
}

func TestBlocksWaitInLine(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	var cancelled []string
	first := application.startBlock("Fetching #7", blockOptions{cancel: func() { cancelled = append(cancelled, "first") }})
	second := application.startBlock("Fetching #8", blockOptions{cancel: func() { cancelled = append(cancelled, "second") }})
	assert.Equal(t, "Fetching #7", application.blockedMessage(), "the oldest shows")

	application.cancelBlock()
	assert.Equal(t, []string{"first"}, cancelled, "Escape acts on the one on show")
	assert.Equal(t, "Fetching #8", application.blockedMessage(), "then the next shows")

	application.endBlock(first)
	assert.Equal(t, "Fetching #8", application.blockedMessage(), "ending one already down changes nothing")
	application.endBlock(second)
	assert.Empty(t, application.blockedMessage())
	assert.Nil(t, application.shownBlock())
}

func TestABlockEndsOnlyByItsHandle(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	fetch := application.startBlock("Fetching #7", blockOptions{})
	send := application.startBlock("Sending", blockOptions{})

	application.endBlock(send)
	assert.Equal(t, "Fetching #7", application.blockedMessage(), "the send's end leaves the fetch up")
	application.cancelBlock()
	application.asideBlock()
	assert.Equal(t, "Fetching #7", application.blockedMessage(), "with neither cancel nor aside, Escape and Enter do nothing")
	application.endBlock(fetch)
	assert.Empty(t, application.blockedMessage())
}

func TestPollsRunInEveryState(t *testing.T) {
	tests := []struct {
		name  string
		setup func(application *app)
	}{
		{"window", func(application *app) {}},
		{"blocked", func(application *app) { application.startBlock("Fetching #7", blockOptions{}) }},
		{"overlay open", func(application *app) { application.openHelpPage() }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application := groupsApp(t, t.TempDir(), echoAgent)
			var ran []string
			application.polls = []func(){
				func() { ran = append(ran, "first") },
				func() { ran = append(ran, "second") },
			}
			test.setup(application)
			require.NoError(t, application.Update())
			assert.Equal(t, []string{"first", "second"}, ran, "once a tick, in order")
		})
	}
}

func TestAPollEndsTheBlockItStarted(t *testing.T) {
	application := groupsApp(t, t.TempDir(), echoAgent)
	other := application.startBlock("Fetching #7", blockOptions{})
	done := make(chan error, 1)
	application.runBlocked("Sending", func() error { return nil }, func(error) {})
	application.working.result = done
	done <- nil

	application.pollWork()
	assert.Nil(t, application.working)
	assert.Equal(t, "Fetching #7", application.blockedMessage(), "the send ends its own block, not the fetch's")
	application.endBlock(other)
}

func TestTopOverlayTakesTheInput(t *testing.T) {
	application := settingsApp(t)
	assert.Nil(t, application.topOverlay())
	assert.False(t, application.takesKeys())

	application.openSettingsPage()
	assert.Same(t, &application.overlays[0], application.topOverlay(), "the page")
	assert.True(t, application.takesKeys())

	application.openSettingModal("fold.minimum")
	assert.Same(t, &application.overlays[2], application.topOverlay(), "the modal, over the page")
	application.closeSettingModal()
	application.closeSettingsPage()
	assert.Nil(t, application.topOverlay())
}
