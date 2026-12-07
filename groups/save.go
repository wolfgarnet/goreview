package groups

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// formatVersion is written into the file; a newer one is not read.
const formatVersion = 1

type document struct {
	Version int `json:"version"`
	Set
}

// Path is where the groups of a review are kept: beside the checks, under
// groups/, one file per key.
func Path(checksPath string, key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(filepath.Dir(checksPath), "groups", hex.EncodeToString(sum[:8])+".json")
}

// Read reads groups saved at path; ok is false when there are none.
func Read(path string) (Set, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Set{}, false, nil
	}
	if err != nil {
		return Set{}, false, fmt.Errorf("reading groups: %w", err)
	}
	var saved document
	if err := json.Unmarshal(data, &saved); err != nil {
		return Set{}, false, fmt.Errorf("reading groups %s: %w", path, err)
	}
	if saved.Version > formatVersion {
		return Set{}, false, fmt.Errorf("groups %s are from a newer goreview", path)
	}
	return saved.Set, true, nil
}

// Write saves groups at path, replacing what was there.
func Write(path string, set Set) error {
	data, err := json.MarshalIndent(document{Version: formatVersion, Set: set}, "", "  ")
	if err != nil {
		return fmt.Errorf("writing groups: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("writing groups: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return fmt.Errorf("writing groups: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("writing groups: %w", err)
	}
	return nil
}
