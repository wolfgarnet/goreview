package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wolfgarnet/goreview/coreframe/atomicfile"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/themes"
)

// newFileComment starts a settings file made by goreview.
const newFileComment = "goreview settings. Every setting, with its default, is in goreview.sample.yaml."

// Set writes a setting into the file of layers[index], made if missing,
// the value read as With reads it. The file's other settings, their order
// and comments stay. Nothing is written unless every file together, the
// changed one included, still makes a valid configuration: the value is
// checked with them, so it may name what another file holds, as a theme.
func Set(layers []Layer, index int, key string, text string) error {
	changed, err := Default().withValue(key, text)
	if err != nil {
		return err
	}
	value, err := field(&changed, key)
	if err != nil {
		return err
	}
	var node yaml.Node
	if err := node.Encode(value.Interface()); err != nil {
		return fmt.Errorf("writing %s: %w", key, err)
	}
	return rewrite(layers, index, func(root *yaml.Node) {
		setNode(root, strings.Split(key, "."), &node)
	})
}

// Remove takes a setting out of the file of layers[index], so the files
// under it, or the default, decide it again. A section left empty goes too.
func Remove(layers []Layer, index int, key string) error {
	return rewrite(layers, index, func(root *yaml.Node) {
		removeNode(root, strings.Split(key, "."))
	})
}

// rewrite changes a layer's file through its node tree, checks every file
// together, and writes it.
func rewrite(layers []Layer, index int, change func(root *yaml.Node)) error {
	layer := layers[index]
	file, err := pick(layer.Base)
	if err != nil {
		return err
	}
	if file == "" {
		file = layer.Base + ".yaml"
	}
	data, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading %s: %w", file, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if document.Kind == 0 {
		document = yaml.Node{Kind: yaml.DocumentNode, HeadComment: newFileComment}
	}
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		document.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	change(document.Content[0])

	var written bytes.Buffer
	encoder := yaml.NewEncoder(&written)
	encoder.SetIndent(2)
	if err := encoder.Encode(&document); err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}
	if err := checkWith(layers, index, written.Bytes(), file); err != nil {
		return err
	}
	return atomicfile.Write(file, written.Bytes(), 0o644)
}

// checkWith loads every layer's file over the defaults, the one at index
// read from data, and validates the result.
func checkWith(layers []Layer, index int, data []byte, name string) error {
	config := Default()
	for at, layer := range layers {
		contents, file := data, name
		if at != index {
			found, err := pick(layer.Base)
			if err != nil {
				return err
			}
			if found == "" {
				continue
			}
			if contents, err = os.ReadFile(found); err != nil {
				return fmt.Errorf("reading %s: %w", found, err)
			}
			file = found
		}
		if _, err := decodeLayer(layer, contents, &config); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return config.validate()
}

// setNode puts value at the key's parts under a mapping, adding sections
// that are missing. A value replaced keeps the comments beside it.
func setNode(mapping *yaml.Node, parts []string, value *yaml.Node) {
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value != parts[0] {
			continue
		}
		old := mapping.Content[index+1]
		if len(parts) > 1 {
			if old.Kind != yaml.MappingNode {
				// An empty section ("context:" alone) reads as null.
				*old = yaml.Node{Kind: yaml.MappingNode, HeadComment: old.HeadComment, LineComment: old.LineComment, FootComment: old.FootComment}
			}
			setNode(old, parts[1:], value)
			return
		}
		value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
		mapping.Content[index+1] = value
		return
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: parts[0]}
	if len(parts) == 1 {
		mapping.Content = append(mapping.Content, key, value)
		return
	}
	section := &yaml.Node{Kind: yaml.MappingNode}
	mapping.Content = append(mapping.Content, key, section)
	setNode(section, parts[1:], value)
}

// removeNode takes the key's parts out of a mapping, and a section left
// empty with it.
func removeNode(mapping *yaml.Node, parts []string) {
	for index := 0; index+1 < len(mapping.Content); index += 2 {
		if mapping.Content[index].Value != parts[0] {
			continue
		}
		if len(parts) > 1 {
			section := mapping.Content[index+1]
			if section.Kind != yaml.MappingNode {
				return
			}
			removeNode(section, parts[1:])
			if len(section.Content) > 0 {
				return
			}
		}
		mapping.Content = append(mapping.Content[:index], mapping.Content[index+2:]...)
		return
	}
}

// AddTheme writes a copy of a built-in theme into the file of
// layers[index], beside the themes there, and with pick picks it there
// with display.theme: every colour of theme, in the order of
// themes.ColourNames, and its fade, so each is there to edit. A role
// still the colour it follows is left out, to go on following it. base is the
// built-in theme it names as its own. Checked with every file before
// anything is written.
func AddTheme(layers []Layer, index int, name string, base string, theme themes.Theme, pick bool) error {
	colours := &yaml.Node{Kind: yaml.MappingNode}
	codeColours := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	for _, colourName := range themes.ColourNames() {
		if look.FollowsDefault(theme, colourName) {
			continue // a role left out keeps following its colour
		}
		colour, _ := theme.Colour(colourName)
		if kind, ok := strings.CutPrefix(colourName, "syntax."); ok {
			// Only the kinds it colours: a later kind it leaves out shows
			// as each span's fallback, which one colour can't copy.
			if code, _ := themes.CodeKind(colourName); theme.Syntax[code] != nil {
				codeColours.Content = append(codeColours.Content, scalar(kind), colourNode(colour))
			}
			continue
		}
		colours.Content = append(colours.Content, scalar(colourName), colourNode(colour))
	}
	groups := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, colour := range theme.Groups {
		groups.Content = append(groups.Content, colourNode(colour))
	}
	colours.Content = append(colours.Content, scalar("syntax"), codeColours, scalar(themes.GroupsName), groups)
	value := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		scalar("base"), scalar(base), scalar("colours"), colours, scalar("fade"), scalar(look.FormatPercent(theme.Fade)),
	}}
	if theme.Effect.Name != "" {
		effect := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			scalar("name"), scalar(theme.Effect.Name), scalar("strength"), scalar(look.FormatPercent(theme.Effect.Strength)),
		}}
		if theme.Effect.Tint != nil {
			effect.Content = append(effect.Content, scalar("tint"), colourNode(theme.Effect.Tint))
		}
		value.Content = append(value.Content, scalar("effect"), effect)
	}
	if !pick {
		return rewrite(layers, index, func(root *yaml.Node) {
			setNode(root, []string{"themes", name}, value)
		})
	}
	return pickTheme(layers, index, name, value)
}

// AddOwnTheme writes a copy of one of the reviewer's own themes into the
// file of layers[index] and picks it there, as AddTheme does. It is copied
// as written, base, palette and expressions, so it edits the same way.
func AddOwnTheme(layers []Layer, index int, name string, own Theme) error {
	value := &yaml.Node{}
	if err := value.Encode(own); err != nil {
		return fmt.Errorf("writing theme %s: %w", name, err)
	}
	return pickTheme(layers, index, name, value)
}

// SaveTheme writes one of the reviewer's own themes into the file of
// layers[index] as own holds it, in place of what the file had under its
// name, and picks it there: the theme saved is the theme used. Checked
// with every file before it is written.
func SaveTheme(layers []Layer, index int, name string, own Theme) error {
	value := &yaml.Node{}
	if err := value.Encode(own); err != nil {
		return fmt.Errorf("writing theme %s: %w", name, err)
	}
	return pickTheme(layers, index, name, value)
}

// ThemeLayer is the file that decides one of the reviewer's own themes:
// the last that defines it, as an index of layers, from what each holds;
// -1 when none does.
func ThemeLayer(read []LayerValues, name string) int {
	for index := len(read) - 1; index >= 0; index-- {
		var defined map[string]json.RawMessage
		if err := json.Unmarshal([]byte(read[index].Values["themes"]), &defined); err != nil {
			continue
		}
		if _, ok := defined[name]; ok {
			return index
		}
	}
	return -1
}

// pickTheme writes a theme under name and picks it with display.theme.
func pickTheme(layers []Layer, index int, name string, value *yaml.Node) error {
	return rewrite(layers, index, func(root *yaml.Node) {
		setNode(root, []string{"themes", name}, value)
		setNode(root, []string{"display", "theme"}, scalar(name))
	})
}

func scalar(text string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}
}

// colourNode is a colour as a file writes it: quoted, as a # would start a
// comment.
func colourNode(colour color.Color) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: look.Format(colour), Style: yaml.DoubleQuotedStyle}
}
