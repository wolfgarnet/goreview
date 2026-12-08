package config

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Layer is one configuration file, by its place among them.
type Layer struct {
	// Name is user, repository or private.
	Name string
	// Base is the file's path without its extension.
	Base string
}

// Layers are the configuration files that apply to the repository at
// directory, lowest precedence first: the user's, the repository's shared
// .goreview, and the private one beside the checks in .git/goreview/,
// which worktrees of the repository share.
func Layers(directory string) ([]Layer, error) {
	var layers []Layer
	if userDirectory, err := os.UserConfigDir(); err == nil {
		layers = append(layers, Layer{Name: "user", Base: filepath.Join(userDirectory, "goreview", "config")})
	}
	root, err := exec.Command("git", "-C", directory, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil, fmt.Errorf("finding the repository root: %w", err)
	}
	layers = append(layers, Layer{Name: "repository", Base: filepath.Join(strings.TrimSpace(string(root)), ".goreview")})
	common, err := exec.Command("git", "-C", directory, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return nil, fmt.Errorf("finding the repository's git folder: %w", err)
	}
	layers = append(layers, Layer{Name: "private", Base: filepath.Join(strings.TrimSpace(string(common)), "goreview", "config")})
	return layers, nil
}

// LayerValues are what one configuration file sets.
type LayerValues struct {
	// File is the file read, "" when there is none.
	File string
	// Values are the settings it sets, by key, as Get gives them.
	Values map[string]string
	// Err says why it couldn't be read; Values are then empty.
	Err error
}

// Read reads what the layer's file sets, alone over the defaults.
func (layer Layer) Read() LayerValues {
	file, err := pick(layer.Base)
	if err != nil || file == "" {
		return LayerValues{Err: err}
	}
	read := LayerValues{File: file, Values: map[string]string{}}
	data, err := os.ReadFile(file)
	if err != nil {
		read.Err = fmt.Errorf("reading %s: %w", file, err)
		return read
	}
	config := Default()
	if _, err := decodeLayer(layer, data, &config); err != nil {
		read.Err = fmt.Errorf("%s: %w", file, err)
		return read
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		read.Err = fmt.Errorf("%s: %w", file, err)
		return read
	}
	for _, key := range Keys() {
		if !hasKey(&root, strings.Split(key, ".")) {
			continue
		}
		value, err := config.Get(key)
		if err != nil {
			read.Err = errors.Join(read.Err, err)
			continue
		}
		read.Values[key] = value
	}
	return read
}

// hasKey says a YAML document sets the key whose parts are given.
func hasKey(node *yaml.Node, parts []string) bool {
	if node.Kind == yaml.DocumentNode {
		return len(node.Content) > 0 && hasKey(node.Content[0], parts)
	}
	if len(parts) == 0 {
		return true
	}
	if node.Kind != yaml.MappingNode {
		return false
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		if node.Content[index].Value == parts[0] {
			return hasKey(node.Content[index+1], parts[1:])
		}
	}
	return false
}
