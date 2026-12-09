package main

import (
	"image"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/themes"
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

func TestHelpText(t *testing.T) {
	theme := themes.Dark
	tests := []struct {
		name     string
		filter   string
		contains []string
		lacks    []string
	}{
		{"every section", "", []string{"Anywhere", "Reviewing", "Pull requests", "Settings page", "next unreviewed change"}, nil},
		{"filtered by what a key does", "unreviewed", []string{"Reviewing", "next unreviewed change"}, []string{"Pull requests"}},
		{"filtered by section, ignoring case", "PULL", []string{"Pull requests", "send your notes"}, []string{"Reviewing"}},
		{"nothing matches", "zzzz", []string{"No key matches"}, []string{"Anywhere"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			shown := helpText(theme, test.filter)
			for _, want := range test.contains {
				assert.Contains(t, shown, want)
			}
			for _, unwanted := range test.lacks {
				assert.NotContains(t, shown, unwanted)
			}
		})
	}
}

func TestHelpKeysLineUp(t *testing.T) {
	tags := regexp.MustCompile(`\[/?color[^\]]*\]`)
	starts := map[int]bool{}
	for _, line := range strings.Split(helpText(themes.Dark, ""), "\n") {
		if !strings.HasPrefix(line, "  ") {
			continue // a heading or a gap
		}
		plain := []rune(tags.ReplaceAllString(line, ""))
		start := 2
		for plain[start] != ' ' || plain[start+1] != ' ' {
			start++
		}
		for plain[start] == ' ' {
			start++
		}
		starts[start] = true
	}
	assert.Len(t, starts, 1, "what keys do starts in one column")
}

func TestEscapeBBCode(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"a bracket and a space keep their width", "[ / ]", "[ / ]"},
		{"a bracket before a letter", "[x]", "[ x]"},
		{"no bracket", "ctrl+c", "ctrl+c"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, escapeBBCode(test.value))
		})
	}
}

func TestHelpPage(t *testing.T) {
	application := settingsApp(t)
	application.openHelpPage()
	require.True(t, application.helpPageOpen())
	assert.Contains(t, application.helpPage.area.GetText(), "Reviewing")
	assert.Contains(t, actionNames(application), "Help: every key")
	application.closeHelpPage()
	assert.False(t, application.helpPageOpen())
}
