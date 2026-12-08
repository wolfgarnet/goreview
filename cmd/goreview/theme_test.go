package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestColoursComeFromTheTheme keeps every colour in the theme, so a theme
// colours the whole window: none is written where it is used, and the dark
// theme is named only where one is picked.
func TestColoursComeFromTheTheme(t *testing.T) {
	colour := regexp.MustCompile(`color\.(NRGBA|RGBA)\{|color\.(White|Black)\b|hex\(0x|"#[0-9a-fA-F]{6}"`)
	tests := []struct {
		folder  string
		allowed map[string]bool
	}{
		{".", map[string]bool{}},
		{"../../codeview", map[string]bool{"theme.go": true}},
		{"../../markdown", map[string]bool{}},
	}
	for _, test := range tests {
		t.Run(test.folder, func(t *testing.T) {
			files, err := filepath.Glob(filepath.Join(test.folder, "*.go"))
			require.NoError(t, err)
			require.NotEmpty(t, files)
			for _, file := range files {
				name := filepath.Base(file)
				if strings.HasSuffix(name, "_test.go") || test.allowed[name] {
					continue
				}
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				for number, line := range strings.Split(string(data), "\n") {
					assert.False(t, colour.MatchString(line), "%s:%d writes a colour; put it in the theme: %s", name, number+1, strings.TrimSpace(line))
				}
			}
		})
	}

	data, err := os.ReadFile("main.go")
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(data), "DarkTheme"), "main.go picks the theme, once")
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, file := range files {
		if file == "main.go" || strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.NotContains(t, string(data), "DarkTheme", "%s takes the app's theme", file)
	}
}
