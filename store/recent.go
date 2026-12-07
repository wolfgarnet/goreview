package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// maxRecent is how many entries the command line remembers.
const maxRecent = 20

// Recent is an entry run from the command line: its kind ("action", later
// "file", "line", …) and what names it within the kind.
type Recent struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// RecentPath is where the recent entries live, beside the checks at
// checksPath.
func RecentPath(checksPath string) string {
	return filepath.Join(filepath.Dir(checksPath), "recent.json")
}

// ReadRecent reads the recent entries, newest first. A missing file is
// none; so is one that cannot be read, which is only a convenience lost.
func ReadRecent(path string) ([]Recent, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading recent entries: %w", err)
	}
	var entries []Recent
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("reading recent entries: %w", err)
	}
	return entries, nil
}

// Remember puts an entry first, dropping an earlier copy and the oldest
// past maxRecent.
func Remember(entries []Recent, entry Recent) []Recent {
	kept := []Recent{entry}
	for _, earlier := range entries {
		if earlier != entry && len(kept) < maxRecent {
			kept = append(kept, earlier)
		}
	}
	return kept
}

// WriteRecent saves the recent entries through a temporary file, as the
// checks are saved.
func WriteRecent(path string, entries []Recent) error {
	data, err := json.MarshalIndent(entries, "", "\t")
	if err != nil {
		return fmt.Errorf("saving recent entries: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("saving recent entries: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), "recent-*.json")
	if err != nil {
		return fmt.Errorf("saving recent entries: %w", err)
	}
	defer os.Remove(temporary.Name()) // a no-op once renamed
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return fmt.Errorf("saving recent entries: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("saving recent entries: %w", err)
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		return fmt.Errorf("saving recent entries: %w", err)
	}
	return nil
}
