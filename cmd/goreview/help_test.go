package main

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

func TestModalRect(t *testing.T) {
	tests := []struct {
		name string
		area image.Rectangle
		want image.Rectangle
	}{
		{"a 5% margin on each side", image.Rect(0, 0, 1000, 800), image.Rect(50, 40, 950, 760)},
		{"from the area's corner", image.Rect(100, 100, 300, 300), image.Rect(110, 110, 290, 290)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, widgets.ModalRect(test.area, widgets.ModalMargin))
		})
	}
}

func TestHelpPage(t *testing.T) {
	application := settingsApp(t)
	application.helpPage.Open()
	require.True(t, application.helpPage.IsOpen())
	assert.Contains(t, application.helpPage.Shown(), "Reviewing")
	assert.Contains(t, actionNames(application), "Help: every key")
	application.helpPage.Close()
	assert.False(t, application.helpPage.IsOpen())
}
