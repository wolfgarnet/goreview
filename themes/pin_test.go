package themes

import (
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/syntax"
)

// update writes the pinned file from the themes as they are, instead of
// checking them against it. Only for a change meant to alter a built-in.
var update = flag.Bool("update", false, "write testdata/pinned.json from the built-in themes")

// pinnedPath holds every colour name and every built-in theme's colours,
// recorded before the window's colours moved into the framework, so the
// move is shown to change nothing.
var pinnedPath = filepath.Join("testdata", "pinned.json")

// pinned is what pinnedPath holds.
type pinned struct {
	Names  []string               `json:"names"`
	Themes map[string]pinnedTheme `json:"themes"`
}

// pinnedTheme is one built-in theme, every value written as text.
type pinnedTheme struct {
	Colours map[string]string `json:"colours"`
	Groups  []string          `json:"groups"`
	Fade    string            `json:"fade"`
	Effect  []string          `json:"effect"`
	Styles  map[string]string `json:"styles"`
}

// pinTheme writes down a theme's values by the names pinned.
func pinTheme(theme Theme, names []string) pinnedTheme {
	result := pinnedTheme{Colours: map[string]string{}, Styles: map[string]string{}}
	for _, name := range names {
		colour, ok := theme.Colour(name)
		if !ok {
			result.Colours[name] = "missing"
			continue
		}
		result.Colours[name] = look.Format(colour)
	}
	for _, colour := range theme.Groups {
		result.Groups = append(result.Groups, look.Format(colour))
	}
	result.Fade = look.FormatPercent(theme.Fade)
	result.Effect = []string{theme.Effect.Name, look.FormatPercent(theme.Effect.Strength), look.Format(theme.Effect.Colour())}
	for kind := syntax.Plain; kind <= syntax.LastKind; kind++ {
		result.Styles[kindNames[kind]] = look.FormatStyle(theme.CodeStyle(kind, syntax.Fallback[kind]))
	}
	return result
}

// roleDefaults are the framework's roles, added by the move, and the
// colour each follows in goreview.
var pinnedRoles = map[string]string{
	"matchText":         "note",
	"notice":            "fresh",
	"problem":           "removedMarker",
	"link":              "note",
	"highlight":         "fresh",
	"border":            "tickChecked",
	"tooltipBackground": "foldBackground",
}

// TestBuiltinThemesArePinned keeps every colour name, and every colour of
// every built-in theme, as they were before the move. The framework's
// roles are the only names added, and each is the colour it follows.
func TestBuiltinThemesArePinned(t *testing.T) {
	names := slices.Sorted(slices.Values(ColourNames()))
	if *update {
		var old []string
		for _, name := range names {
			if _, role := pinnedRoles[name]; !role {
				old = append(old, name)
			}
		}
		record := pinned{Names: old, Themes: map[string]pinnedTheme{}}
		for name, theme := range Builtin {
			record.Themes[name] = pinTheme(theme, old)
		}
		data, err := json.MarshalIndent(record, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(filepath.Dir(pinnedPath), 0o755))
		require.NoError(t, os.WriteFile(pinnedPath, append(data, '\n'), 0o644))
		return
	}
	data, err := os.ReadFile(pinnedPath)
	require.NoError(t, err)
	var record pinned
	require.NoError(t, json.Unmarshal(data, &record))

	want := slices.Sorted(slices.Values(append(slices.Clone(record.Names), slices.Collect(maps.Keys(pinnedRoles))...)))
	assert.Equal(t, want, names, "the names pinned, and the roles")
	assert.ElementsMatch(t, slices.Collect(maps.Keys(record.Themes)), Names, "the built-in themes")
	for name, theme := range Builtin {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, record.Themes[name], pinTheme(theme, record.Names))
			for role, follows := range pinnedRoles {
				got, ok := theme.Colour(role)
				if assert.True(t, ok, role) {
					assert.Equal(t, record.Themes[name].Colours[follows], look.Format(got), "%s follows %s", role, follows)
				}
			}
		})
	}
}
