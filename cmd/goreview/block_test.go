package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/github"
)

// fetchingApp is an app on pull request 7 whose gh is missing, so a fetch
// fails at once.
func fetchingApp(t *testing.T) *app {
	t.Helper()
	application := askApp(t, echoAgent)
	application.pull = &pullRequest{
		client: github.Client{Program: "/nonexistent/gh", Directory: t.TempDir()},
		opened: github.Opened{Pull: github.Pull{Number: 7}},
	}
	return application
}

func waitForFetch(t *testing.T, application *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for application.pull.fetching != nil {
		require.True(t, time.Now().Before(deadline), "the fetch did not finish")
		application.pollPull()
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSwitchingBlocksUntilFetched(t *testing.T) {
	application := fetchingApp(t)
	application.switchPull(8)
	assert.Equal(t, "Fetching #8", application.blocked, "no input while it loads")

	waitForFetch(t, application)
	assert.Empty(t, application.blocked)
	assert.Equal(t, 7, application.pull.opened.Pull.Number, "a failed fetch keeps the one open")
}

func TestReloadFetchesInTheBackground(t *testing.T) {
	application := fetchingApp(t)
	application.reload()
	assert.Equal(t, "Fetching #7", application.blocked)
	waitForFetch(t, application)
	assert.Empty(t, application.blocked)
}

func TestCancelDropsTheFetch(t *testing.T) {
	application := fetchingApp(t)
	application.switchPull(8)
	results := application.pull.fetching
	application.cancelFetch()
	application.unblock()

	result := <-results // the fetch still ends, but no one takes it
	assert.Error(t, result.err)
	application.pollPull()
	assert.Equal(t, 7, application.pull.opened.Pull.Number)
	assert.Nil(t, application.pull.fetching)
}
