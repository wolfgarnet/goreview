package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemember(t *testing.T) {
	action := func(id string) Recent { return Recent{Kind: "action", ID: id} }
	entries := Remember(nil, action("a"))
	entries = Remember(entries, action("b"))
	entries = Remember(entries, action("a"))
	assert.Equal(t, []Recent{action("a"), action("b")}, entries, "newest first, no copies")

	for index := range 30 {
		entries = Remember(entries, action(fmt.Sprint(index)))
	}
	assert.Len(t, entries, maxRecent)
	assert.Equal(t, action("29"), entries[0])
}

func TestRecentFile(t *testing.T) {
	path := RecentPath(filepath.Join(t.TempDir(), "goreview", "checks.json"))
	assert.Equal(t, "recent.json", filepath.Base(path))

	entries, err := ReadRecent(path)
	require.NoError(t, err)
	assert.Empty(t, entries, "no file: none")

	written := []Recent{{Kind: "action", ID: "Next file"}}
	require.NoError(t, WriteRecent(path, written))
	entries, err = ReadRecent(path)
	require.NoError(t, err)
	assert.Equal(t, written, entries)

	require.NoError(t, os.WriteFile(path, []byte("{"), 0o644))
	_, err = ReadRecent(path)
	assert.Error(t, err)
}
