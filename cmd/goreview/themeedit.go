package main

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/themes"
)

// themeEdit is one of the reviewer's own themes as the editor changes it:
// its source, as the file writes it, not its colours, so what is saved is
// what was typed.
type themeEdit struct {
	name string
	// saved is the theme as its file has it; source as edited.
	saved, source config.Theme
	// settings are the settings it is made with, the edit laid over them.
	settings config.Config
}

// newThemeEdit starts editing a theme of the reviewer's own.
func newThemeEdit(settings config.Config, name string) (*themeEdit, error) {
	own, ok := settings.Themes[name]
	if !ok {
		return nil, fmt.Errorf("%s is not one of your themes", name)
	}
	return &themeEdit{name: name, saved: cloneTheme(own), source: cloneTheme(own), settings: settings}, nil
}

// cloneTheme copies a theme's source deeply, so an edit leaves the copy's
// maps and lists alone.
func cloneTheme(own config.Theme) config.Theme {
	copied := own
	copied.Palette = maps.Clone(own.Palette)
	copied.Colours = maps.Clone(own.Colours)
	copied.Styles = maps.Clone(own.Styles)
	if own.Effect != nil {
		effect := *own.Effect
		copied.Effect = &effect
	}
	if kinds, ok := own.Colours["syntax"].(map[string]any); ok {
		copied.Colours["syntax"] = maps.Clone(kinds)
	}
	if groups, ok := own.Colours[themes.GroupsName].([]any); ok {
		copied.Colours[themes.GroupsName] = slices.Clone(groups)
	}
	return copied
}

// dirty says whether there are edits not saved.
func (edit *themeEdit) dirty() bool {
	return !reflect.DeepEqual(normalTheme(edit.saved), normalTheme(edit.source))
}

// normalTheme drops empty maps, which a file doesn't tell from none.
func normalTheme(own config.Theme) config.Theme {
	own = cloneTheme(own)
	if kinds, ok := own.Colours["syntax"].(map[string]any); ok && len(kinds) == 0 {
		delete(own.Colours, "syntax")
	}
	if len(own.Palette) == 0 {
		own.Palette = nil
	}
	if len(own.Styles) == 0 {
		own.Styles = nil
	}
	if own.Effect != nil && *own.Effect == (config.Effect{}) {
		own.Effect = nil
	}
	if len(own.Colours) == 0 {
		own.Colours = nil
	}
	return own
}

// make is the theme as edited, or why it can't be made.
func (edit *themeEdit) make() (themes.Theme, error) {
	return edit.makeWith(edit.source)
}

func (edit *themeEdit) makeWith(source config.Theme) (themes.Theme, error) {
	settings := edit.settings
	settings.Themes = maps.Clone(settings.Themes)
	settings.Themes[edit.name] = source
	theme, err := settings.ThemeNamed(edit.name)
	if err != nil {
		// Say it as the editor's rows do, without the file's path to them.
		return themes.Theme{}, errors.New(strings.TrimPrefix(err.Error(), "themes."+edit.name+"."))
	}
	return theme, nil
}

// themeRowKind is what a row of the editor stands for.
type themeRowKind int

const (
	rowHeading themeRowKind = iota
	rowBase
	rowFade
	rowColour
	rowPalette
	rowAddPalette
	rowGroup
	rowAddGroup
	// rowStyle is a kind of code's style, named by its colour's name.
	rowStyle
	// rowEffect is a part of the effect: name, strength or tint.
	rowEffect
)

// themeRow is a row of the editor.
type themeRow struct {
	kind themeRowKind
	// name is a heading's, a colour's or a palette entry's.
	name string
	// index is a group colour's place in the list.
	index int
}

// rows are the editor's rows: the theme's base and fade, the palette, every
// colour by where it shows, then the group colours.
func (edit *themeEdit) rows(made themes.Theme) []*themeRow {
	rows := []*themeRow{
		{kind: rowHeading, name: "Theme"}, {kind: rowBase}, {kind: rowFade},
		{kind: rowHeading, name: "Effect"},
		{kind: rowEffect, name: "name"}, {kind: rowEffect, name: "strength"}, {kind: rowEffect, name: "tint"},
		{kind: rowHeading, name: "Palette"},
	}
	for _, name := range slices.Sorted(maps.Keys(edit.source.Palette)) {
		rows = append(rows, &themeRow{kind: rowPalette, name: name})
	}
	rows = append(rows, &themeRow{kind: rowAddPalette})
	for _, group := range themes.ColourGroups {
		rows = append(rows, &themeRow{kind: rowHeading, name: group.Name})
		for _, colour := range group.Colours {
			rows = append(rows, &themeRow{kind: rowColour, name: colour.Name})
		}
		if group.Name == "Code" {
			rows = append(rows, &themeRow{kind: rowHeading, name: "Code styles"})
			for _, colour := range group.Colours {
				if strings.HasPrefix(colour.Name, "syntax.") {
					rows = append(rows, &themeRow{kind: rowStyle, name: colour.Name})
				}
			}
		}
		if group.Name == "Groups" {
			for index := range made.Groups {
				rows = append(rows, &themeRow{kind: rowGroup, index: index})
			}
			rows = append(rows, &themeRow{kind: rowAddGroup})
		}
	}
	return rows
}

// text is a row's value as edited: what the file says, "" where the theme
// sets nothing. own says the theme sets it.
func (edit *themeEdit) text(row *themeRow) (string, bool) {
	switch row.kind {
	case rowBase:
		return edit.source.Base, edit.source.Base != ""
	case rowFade:
		return edit.source.Fade, edit.source.Fade != ""
	case rowEffect:
		value := effectPart(edit.source.Effect, row.name)
		return value, value != ""
	case rowPalette:
		return row.name + ": " + fmt.Sprint(edit.source.Palette[row.name]), true
	case rowStyle:
		value, ok := edit.source.Styles[row.name]
		if !ok {
			return "", false
		}
		return fmt.Sprint(value), true
	case rowColour:
		value, ok := edit.colourValue(row.name)
		if !ok {
			return "", false
		}
		return fmt.Sprint(value), true
	case rowGroup:
		groups, ok := edit.source.Colours[themes.GroupsName].([]any)
		if !ok || row.index >= len(groups) {
			return "", false
		}
		return fmt.Sprint(groups[row.index]), true
	}
	return "", false
}

// colourValue is what the source gives a colour, code colours from their
// own map.
func (edit *themeEdit) colourValue(name string) (any, bool) {
	if kind, ok := strings.CutPrefix(name, "syntax."); ok {
		kinds, _ := edit.source.Colours["syntax"].(map[string]any)
		value, found := kinds[kind]
		return value, found
	}
	value, ok := edit.source.Colours[name]
	return value, ok
}

// set gives a row a new value as typed, checked by making the theme: on an
// error nothing changes. An empty value clears the row, as clear does.
func (edit *themeEdit) set(row *themeRow, typed string, made themes.Theme) error {
	typed = strings.TrimSpace(typed)
	if typed == "" && row.kind != rowAddPalette && row.kind != rowAddGroup {
		return edit.clear(row, made)
	}
	source := cloneTheme(edit.source)
	switch row.kind {
	case rowBase:
		source.Base = typed
	case rowFade:
		source.Fade = typed
	case rowEffect:
		setEffectPart(&source, row.name, typed)
	case rowColour:
		setColour(&source, row.name, typed)
	case rowStyle:
		if source.Styles == nil {
			source.Styles = map[string]any{}
		}
		source.Styles[row.name] = typed
	case rowPalette, rowAddPalette:
		name, value, ok := strings.Cut(typed, ":")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" || value == "" {
			return errors.New("write a palette entry as name: colour, as ink: \"#1b1612\"")
		}
		if row.kind == rowPalette && name != row.name {
			if _, taken := source.Palette[name]; taken {
				return fmt.Errorf("the palette has %s already", name)
			}
			delete(source.Palette, row.name)
			renameEverywhere(&source, row.name, name)
		} else if _, taken := source.Palette[name]; taken && row.kind == rowAddPalette {
			return fmt.Errorf("the palette has %s already", name)
		}
		if source.Palette == nil {
			source.Palette = map[string]any{}
		}
		source.Palette[name] = value
	case rowGroup, rowAddGroup:
		groups := edit.groupsToChange(&source, made)
		if row.kind == rowAddGroup {
			groups = append(groups, typed)
		} else {
			groups[row.index] = typed
		}
		source.Colours[themes.GroupsName] = groups
	default:
		return errors.New("nothing to edit here")
	}
	if _, err := edit.makeWith(source); err != nil {
		return err
	}
	edit.source = source
	return nil
}

// effectPart is a part of an effect as written, "" where left out.
func effectPart(effect *config.Effect, part string) string {
	if effect == nil {
		return ""
	}
	switch part {
	case "name":
		return effect.Name
	case "strength":
		return effect.Strength
	}
	if effect.Tint == nil {
		return ""
	}
	return fmt.Sprint(effect.Tint)
}

// setEffectPart sets a part of a source's effect; "" leaves it out, and
// the effect goes when nothing is left.
func setEffectPart(source *config.Theme, part string, value string) {
	effect := config.Effect{}
	if source.Effect != nil {
		effect = *source.Effect
	}
	switch part {
	case "name":
		effect.Name = value
	case "strength":
		effect.Strength = value
	case "tint":
		effect.Tint = nil
		if value != "" {
			effect.Tint = value
		}
	}
	source.Effect = &effect
	if effect == (config.Effect{}) {
		source.Effect = nil
	}
}

// setColour sets a colour's expression in a source.
func setColour(source *config.Theme, name string, value string) {
	if source.Colours == nil {
		source.Colours = map[string]any{}
	}
	if kind, ok := strings.CutPrefix(name, "syntax."); ok {
		kinds, _ := source.Colours["syntax"].(map[string]any)
		if kinds == nil {
			kinds = map[string]any{}
		}
		kinds[kind] = value
		source.Colours["syntax"] = kinds
		return
	}
	source.Colours[name] = value
}

// groupsToChange are the group colours to edit: the source's, or the
// base's written out, since a theme's list replaces its base's whole.
func (edit *themeEdit) groupsToChange(source *config.Theme, made themes.Theme) []any {
	if source.Colours == nil {
		source.Colours = map[string]any{}
	}
	if groups, ok := source.Colours[themes.GroupsName].([]any); ok {
		return groups
	}
	var groups []any
	for _, colour := range made.Groups {
		groups = append(groups, look.Format(colour))
	}
	return groups
}

// clear takes a row's value out: a colour goes back to the base's, a
// palette entry goes if nothing uses it, a group colour goes from the list.
func (edit *themeEdit) clear(row *themeRow, made themes.Theme) error {
	source := cloneTheme(edit.source)
	switch row.kind {
	case rowBase:
		source.Base = ""
	case rowFade:
		source.Fade = ""
	case rowEffect:
		setEffectPart(&source, row.name, "")
	case rowStyle:
		delete(source.Styles, row.name)
	case rowColour:
		if kind, ok := strings.CutPrefix(row.name, "syntax."); ok {
			kinds, _ := source.Colours["syntax"].(map[string]any)
			delete(kinds, kind)
		} else {
			delete(source.Colours, row.name)
		}
	case rowPalette:
		if users := usersOf(source, row.name); len(users) > 0 {
			return fmt.Errorf("%s is used by %s", row.name, strings.Join(users, ", "))
		}
		delete(source.Palette, row.name)
	case rowGroup:
		groups := edit.groupsToChange(&source, made)
		if len(groups) == 1 {
			return errors.New("a theme has one group colour at least")
		}
		source.Colours[themes.GroupsName] = slices.Delete(groups, row.index, row.index+1)
	default:
		return nil
	}
	if _, err := edit.makeWith(source); err != nil {
		return err
	}
	edit.source = source
	return nil
}

// move moves a group colour up (-1) or down (1) the list.
func (edit *themeEdit) move(row *themeRow, direction int, made themes.Theme) error {
	if row.kind != rowGroup {
		return errors.New("only group colours move")
	}
	source := cloneTheme(edit.source)
	groups := edit.groupsToChange(&source, made)
	other := row.index + direction
	if other < 0 || other >= len(groups) {
		return nil
	}
	groups[row.index], groups[other] = groups[other], groups[row.index]
	source.Colours[themes.GroupsName] = groups
	edit.source = source
	row.index = other
	return nil
}

// expressions are every expression of a source by where it sits, as
// palette.ink or colours.syntax.keyword.
func expressions(source config.Theme) map[string]string {
	all := map[string]string{}
	for name, value := range source.Palette {
		all["palette."+name] = fmt.Sprint(value)
	}
	for name, value := range source.Colours {
		switch typed := value.(type) {
		case map[string]any:
			for kind, kindValue := range typed {
				all[name+"."+kind] = fmt.Sprint(kindValue)
			}
		case []any:
			for index, item := range typed {
				all[fmt.Sprintf("%s %d", name, index+1)] = fmt.Sprint(item)
			}
		default:
			all[name] = fmt.Sprint(value)
		}
	}
	if tint := effectPart(source.Effect, "tint"); tint != "" {
		all["effect.tint"] = tint
	}
	return all
}

// usersOf are where a source's expressions name a palette entry, sorted.
func usersOf(source config.Theme, name string) []string {
	var users []string
	for where, expression := range expressions(source) {
		if where != "palette."+name && slices.Contains(look.References(expression), name) {
			users = append(users, where)
		}
	}
	slices.Sort(users)
	return users
}

// renameEverywhere renames a palette entry in every expression of a source.
func renameEverywhere(source *config.Theme, old string, new string) {
	for name, value := range source.Palette {
		source.Palette[name] = look.Rename(fmt.Sprint(value), old, new)
	}
	for name, value := range source.Colours {
		switch typed := value.(type) {
		case map[string]any:
			for kind, kindValue := range typed {
				typed[kind] = look.Rename(fmt.Sprint(kindValue), old, new)
			}
		case []any:
			for index, item := range typed {
				typed[index] = look.Rename(fmt.Sprint(item), old, new)
			}
		default:
			source.Colours[name] = look.Rename(fmt.Sprint(value), old, new)
		}
	}
	if tint := effectPart(source.Effect, "tint"); tint != "" {
		source.Effect.Tint = look.Rename(tint, old, new)
	}
}
