package github

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wolfgarnet/goreview/coreframe/atomicfile"
)

// Posted is what was sent of each note: a change id and its note's text
// hash. A note edited since is new text, and is posted again.
type Posted map[string]string

// NoteHash is how Posted remembers a note's text.
func NoteHash(note string) string {
	sum := sha256.Sum256([]byte(note))
	return hex.EncodeToString(sum[:8])
}

// Has says whether this note, on this change, was posted.
func (posted Posted) Has(changeID string, note string) bool {
	return posted[changeID] == NoteHash(note)
}

func postedPath(folder string, number int) string {
	return filepath.Join(folder, "posted", fmt.Sprintf("%d.json", number))
}

// ReadPosted reads the notes posted to a pull request. None is an empty
// set; a file that can't be read is an error, so nothing is posted twice.
func ReadPosted(folder string, number int) (Posted, error) {
	data, err := os.ReadFile(postedPath(folder, number))
	if errors.Is(err, fs.ErrNotExist) {
		return Posted{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading posted notes: %w", err)
	}
	posted := Posted{}
	if err := json.Unmarshal(data, &posted); err != nil {
		return nil, fmt.Errorf("reading posted notes %s: %w", postedPath(folder, number), err)
	}
	return posted, nil
}

// AddPosted records notes as posted to a pull request: change id to text.
func AddPosted(folder string, number int, notes map[string]string) error {
	posted, err := ReadPosted(folder, number)
	if err != nil {
		return err
	}
	for changeID, note := range notes {
		posted[changeID] = NoteHash(note)
	}
	data, err := json.MarshalIndent(posted, "", "  ")
	if err != nil {
		return fmt.Errorf("writing posted notes: %w", err)
	}
	// Whole or not at all: a half-written file can't be read, and then
	// nothing can be sent until it is moved aside.
	if err := atomicfile.Write(postedPath(folder, number), data, 0o644); err != nil {
		return fmt.Errorf("writing posted notes: %w", err)
	}
	return nil
}
