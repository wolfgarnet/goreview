// Package diff runs git and parses its unified diff into files and lines.
//
// The diff is requested with enormous context, so every changed file arrives
// as one hunk holding the whole file: context, added and removed lines in file
// order. Folding unchanged code away is a display decision, made later.
package diff

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
)

// LineKind says which side of the diff a line belongs to.
type LineKind int

const (
	Context LineKind = iota
	Added
	Removed
)

// Line is one line of a file's diff. Old and New are 1-based line numbers in
// the old and new file; a side the line is absent from holds 0.
type Line struct {
	Kind LineKind
	Old  int
	New  int
	Text string
}

// Status is how a file changed.
type Status int

const (
	Modified Status = iota
	AddedFile
	DeletedFile
	Renamed
)

// Letter is the one-character status git uses.
func (status Status) Letter() string {
	switch status {
	case AddedFile:
		return "A"
	case DeletedFile:
		return "D"
	case Renamed:
		return "R"
	default:
		return "M"
	}
}

// File is one changed file.
type File struct {
	OldPath string
	NewPath string
	Status  Status
	Binary  bool
	Lines   []Line
}

// Path is the name to show: the new path, or the old one for a deleted file.
func (file *File) Path() string {
	if file.NewPath != "" {
		return file.NewPath
	}
	return file.OldPath
}

// fullContext is passed to -U so every hunk spans its whole file.
const fullContext = 1000000

// Load runs git diff in the repository at directory with the caller's
// arguments (a revision, a range, paths…) and parses the result.
func Load(directory string, arguments []string) ([]*File, error) {
	command := []string{
		"-C", directory,
		"-c", "core.quotepath=off",
		// No textconv: the lines are the file's own, numbered as GitHub
		// numbers them, so a note can be placed on them there.
		"diff", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/",
		"-M", fmt.Sprintf("-U%d", fullContext),
	}
	command = append(command, arguments...)
	output, err := exec.Command("git", command...).Output()
	if err != nil {
		if exitError := (*exec.ExitError)(nil); errors.As(err, &exitError) {
			return nil, fmt.Errorf("git diff: %s: %w", strings.TrimSpace(string(exitError.Stderr)), err)
		}
		return nil, fmt.Errorf("git diff: %w", err)
	}
	return Parse(bytes.NewReader(output))
}

// Parse reads a unified git diff.
func Parse(reader io.Reader) ([]*File, error) {
	var files []*File
	var file *File
	oldLine, newLine := 0, 0
	inHunk := false

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for scanner.Scan() {
		text := scanner.Text()

		if strings.HasPrefix(text, "diff --git ") {
			file = &File{}
			files = append(files, file)
			file.OldPath, file.NewPath = splitGitHeader(strings.TrimPrefix(text, "diff --git "))
			inHunk = false
			continue
		}
		if file == nil {
			continue
		}

		if inHunk {
			switch {
			case strings.HasPrefix(text, "+"):
				file.Lines = append(file.Lines, Line{Kind: Added, New: newLine, Text: text[1:]})
				newLine++
				continue
			case strings.HasPrefix(text, "-"):
				file.Lines = append(file.Lines, Line{Kind: Removed, Old: oldLine, Text: text[1:]})
				oldLine++
				continue
			case strings.HasPrefix(text, " "), text == "":
				body := ""
				if text != "" {
					body = text[1:]
				}
				file.Lines = append(file.Lines, Line{Kind: Context, Old: oldLine, New: newLine, Text: body})
				oldLine++
				newLine++
				continue
			case strings.HasPrefix(text, `\`):
				continue // "\ No newline at end of file"
			}
		}

		switch {
		case strings.HasPrefix(text, "@@ "):
			oldStart, newStart, err := parseHunkHeader(text)
			if err != nil {
				return nil, err
			}
			oldLine, newLine = oldStart, newStart
			inHunk = true
		case strings.HasPrefix(text, "new file mode"):
			file.Status = AddedFile
		case strings.HasPrefix(text, "deleted file mode"):
			file.Status = DeletedFile
		case strings.HasPrefix(text, "rename from "):
			file.Status = Renamed
			file.OldPath = unquote(strings.TrimPrefix(text, "rename from "))
		case strings.HasPrefix(text, "rename to "):
			file.Status = Renamed
			file.NewPath = unquote(strings.TrimPrefix(text, "rename to "))
		case strings.HasPrefix(text, "--- "):
			file.OldPath = sidePath(strings.TrimPrefix(text, "--- "), "a/")
		case strings.HasPrefix(text, "+++ "):
			file.NewPath = sidePath(strings.TrimPrefix(text, "+++ "), "b/")
		case strings.HasPrefix(text, "Binary files "):
			file.Binary = true
			if strings.Contains(text, " /dev/null differ") {
				file.Status = DeletedFile
			} else if strings.HasPrefix(text, "Binary files /dev/null ") {
				file.Status = AddedFile
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading the diff: %w", err)
	}

	for _, file := range files {
		switch file.Status {
		case AddedFile:
			file.OldPath = ""
		case DeletedFile:
			file.NewPath = ""
		}
	}
	return files, nil
}

// parseHunkHeader reads the start lines from "@@ -a,b +c,d @@ …".
func parseHunkHeader(text string) (int, int, error) {
	fields := strings.Fields(text)
	if len(fields) < 3 {
		return 0, 0, fmt.Errorf("malformed hunk header %q", text)
	}
	oldStart, err := rangeStart(fields[1], "-")
	if err != nil {
		return 0, 0, err
	}
	newStart, err := rangeStart(fields[2], "+")
	if err != nil {
		return 0, 0, err
	}
	return oldStart, newStart, nil
}

func rangeStart(field string, sign string) (int, error) {
	if !strings.HasPrefix(field, sign) {
		return 0, fmt.Errorf("malformed hunk range %q", field)
	}
	start, _, _ := strings.Cut(field[1:], ",")
	number, err := strconv.Atoi(start)
	if err != nil {
		return 0, fmt.Errorf("malformed hunk range %q", field)
	}
	if number == 0 {
		number = 1 // an empty side starts at 0; its first line, if any, is 1
	}
	return number, nil
}

// sidePath reads the path from a ---/+++ line; /dev/null means absent.
func sidePath(text string, prefix string) string {
	text = strings.TrimSuffix(text, "\t") // git appends a tab to paths with spaces
	text = unquote(text)
	if text == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(text, prefix)
}

// splitGitHeader reads "a/x b/y". It is ambiguous for paths containing " b/",
// so it is only a fallback for files without ---/+++ or rename lines.
func splitGitHeader(text string) (string, string) {
	if strings.HasPrefix(text, `"`) {
		return "", "" // quoted; the ---/+++ lines will name it
	}
	index := strings.Index(text, " b/")
	if index < 0 {
		return "", ""
	}
	return strings.TrimPrefix(text[:index], "a/"), text[index+3:]
}

func unquote(text string) string {
	if strings.HasPrefix(text, `"`) {
		if unquoted, err := strconv.Unquote(text); err == nil {
			return unquoted
		}
	}
	return text
}

// Side is one version of a file, rebuilt from the diff: Source is its text and
// Lines maps each of its lines (0-based) to the index of that line in the
// diff's Lines. Index is the reverse: per diff line, its line in this side,
// or -1 for a line the side does not have.
type Side struct {
	Source string
	Lines  []int
	Index  []int
}

// Sides rebuilds the old and the new file. Context lines belong to both,
// removed lines to the old only, added lines to the new only.
func (file *File) Sides() (Side, Side) {
	var oldSource, newSource strings.Builder
	oldSide := Side{Index: make([]int, len(file.Lines))}
	newSide := Side{Index: make([]int, len(file.Lines))}
	for index, line := range file.Lines {
		oldSide.Index[index], newSide.Index[index] = -1, -1
		if line.Kind != Added {
			oldSide.Index[index] = len(oldSide.Lines)
			oldSide.Lines = append(oldSide.Lines, index)
			oldSource.WriteString(line.Text)
			oldSource.WriteByte('\n')
		}
		if line.Kind != Removed {
			newSide.Index[index] = len(newSide.Lines)
			newSide.Lines = append(newSide.Lines, index)
			newSource.WriteString(line.Text)
			newSource.WriteByte('\n')
		}
	}
	oldSide.Source = oldSource.String()
	newSide.Source = newSource.String()
	return oldSide, newSide
}
