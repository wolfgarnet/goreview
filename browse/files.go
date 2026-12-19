// Package browse reads a repository to show it: its files at a revision,
// or in the working tree, and a file's content.
package browse

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Top is the repository's top folder, that paths are relative to.
func Top(directory string) (string, error) {
	output, err := git(directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// Files are the repository's files, relative to top and sorted: at
// revision, or with revision "" the working tree's, tracked and untracked
// but not ignored, without those deleted from disk.
func Files(top string, revision string) ([]string, error) {
	if revision != "" {
		output, err := git(top, "ls-tree", "-r", "-z", "--name-only", "--full-tree", revision)
		if err != nil {
			return nil, err
		}
		return split(output), nil
	}
	output, err := git(top, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, path := range split(output) {
		// The index lists a file deleted from disk until it is staged.
		if info, err := os.Lstat(filepath.Join(top, filepath.FromSlash(path))); err == nil && !info.IsDir() {
			files = append(files, path)
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil // a file with a merge conflict is listed per stage
}

// Read is a file's content: at revision, or with revision "" on disk.
func Read(top string, revision string, path string) (string, error) {
	if revision == "" {
		content, err := os.ReadFile(filepath.Join(top, filepath.FromSlash(path)))
		if err != nil {
			return "", fmt.Errorf("read %s: %w", path, err)
		}
		return string(content), nil
	}
	output, err := git(top, "show", revision+":"+path)
	if err != nil {
		return "", err
	}
	return string(output), nil
}

// Resolve is the commit revision names, by its full hash.
func Resolve(top string, revision string) (string, error) {
	output, err := git(top, "rev-parse", "--verify", "--quiet", revision+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("no such commit: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

// git runs git in directory, its error carrying what git said.
func git(directory string, arguments ...string) ([]byte, error) {
	command := exec.Command("git", arguments...)
	command.Dir = directory
	var problem bytes.Buffer
	command.Stderr = &problem
	output, err := command.Output()
	if err != nil {
		said := strings.TrimSpace(problem.String())
		if said == "" {
			return nil, fmt.Errorf("git %s: %w", arguments[0], err)
		}
		return nil, fmt.Errorf("git %s: %w", arguments[0], errors.New(said))
	}
	return output, nil
}

// split reads NUL-separated paths.
func split(output []byte) []string {
	var paths []string
	for _, path := range strings.Split(string(output), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}
