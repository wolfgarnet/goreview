package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"gopkg.in/yaml.v3"

	"github.com/wolfgarnet/goreview/coreframe/textedit/editor"
	"github.com/wolfgarnet/goreview/scope"
	"github.com/wolfgarnet/goreview/syntax"
)

// fileTypesKey is the setting edited as rows rather than as YAML.
const fileTypesKey = "fileTypes"

// fileTypes is the file types setting as the modal edits it: the patterns
// the target file sets, which change, and those the other files set, which
// show where they come from. Files merge pattern by pattern, so each file
// holds only its own.
type fileTypes struct {
	// own are the target file's patterns and kinds, as edited.
	own map[string]string
	// others are what the other files set, by pattern, lowest file first.
	others map[string][]layerKind
	// target is the target file's place among the files, lowest first.
	target int
}

// layerKind is a kind one settings file gives a pattern.
type layerKind struct {
	layer int
	name  string
	kind  string
}

// fileTypeRow is a pattern as the modal lists it.
type fileTypeRow struct {
	pattern string
	// kind is the kind the target file gives it, else the one in force.
	kind string
	// own says the target file sets it.
	own bool
	// note says where an inherited kind comes from, or which file above
	// the target decides the pattern.
	note string
}

// newFileTypes reads the setting from every file's value, as Get gives it.
func newFileTypes(values []string, names []string, target int) (*fileTypes, error) {
	types := &fileTypes{own: map[string]string{}, others: map[string][]layerKind{}, target: target}
	for index, value := range values {
		if value == "" {
			continue
		}
		var set map[string]string
		if err := json.Unmarshal([]byte(value), &set); err != nil {
			return nil, fmt.Errorf("reading %s from %s: %w", fileTypesKey, names[index], err)
		}
		for pattern, kind := range set {
			if index == target {
				types.own[pattern] = kind
				continue
			}
			types.others[pattern] = append(types.others[pattern], layerKind{layer: index, name: names[index], kind: kind})
		}
	}
	return types, nil
}

// rows are every pattern in force or set by the target, sorted.
func (types *fileTypes) rows() []fileTypeRow {
	patterns := map[string]bool{}
	for pattern := range types.own {
		patterns[pattern] = true
	}
	for pattern := range types.others {
		patterns[pattern] = true
	}
	var rows []fileTypeRow
	for pattern := range patterns {
		row := fileTypeRow{pattern: pattern}
		kind, own := types.own[pattern]
		row.kind, row.own = kind, own
		var below, above *layerKind
		for index := range types.others[pattern] {
			set := &types.others[pattern][index]
			if set.layer < types.target {
				below = set // the last below is the one in force without the target
			} else if above == nil || set.layer > above.layer {
				above = set
			}
		}
		switch {
		case above != nil:
			row.note = above.name + " decides: " + above.kind
			if !own {
				row.kind = above.kind
			}
		case !own && below != nil:
			row.kind = below.kind
			row.note = "from " + below.name
		case below != nil && below.kind != kind:
			row.note = "over " + below.name + ": " + below.kind
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(first int, second int) bool { return rows[first].pattern < rows[second].pattern })
	return rows
}

// setKind gives a pattern a kind in the target file; for a pattern another
// file sets, that overrides it.
func (types *fileTypes) setKind(pattern string, kind string) {
	types.own[pattern] = kind
}

// remove takes a pattern out of the target file.
func (types *fileTypes) remove(pattern string) {
	delete(types.own, pattern)
}

// fileTypeChoices are the kinds and languages a row offers as buttons; any
// other language is typed after the pattern.
var fileTypeChoices = []string{"go", "json", "typescript", "yaml", "indentation", "lines"}

// add puts a pattern typed into the target file, as kind, or as the
// language typed after it: "*.tmpl html". A bare extension is written out,
// and a language by its full name, so the file reads as it matches.
func (types *fileTypes) add(typed string, kind string) (string, string, error) {
	fields := strings.Fields(typed)
	if len(fields) == 0 {
		return "", "", fmt.Errorf("type a pattern, like .pxlvl, *.pxlvl or levels/*")
	}
	if len(fields) > 2 {
		return "", "", fmt.Errorf("type a pattern, and a language after it if you like: *.tmpl html")
	}
	pattern := scope.Pattern(fields[0])
	if _, err := path.Match(pattern, ""); err != nil {
		return "", "", fmt.Errorf("%q is not a valid pattern", pattern)
	}
	if len(fields) == 2 {
		kind = fields[1]
	}
	kind, err := fileTypeName(kind)
	if err != nil {
		return "", "", err
	}
	types.own[pattern] = kind
	return pattern, kind, nil
}

// fileTypeName is a kind as itself and a language by its full name, as
// typescript for ts; anything else is refused.
func fileTypeName(kind string) (string, error) {
	if slices.Contains(scope.Kinds, scope.Kind(kind)) {
		return kind, nil
	}
	language, ok := syntax.Lookup(kind)
	if !ok {
		return "", fmt.Errorf("%q is not a kind or a language; try go, json, typescript, yaml, bash, indentation or lines", kind)
	}
	return string(language), nil
}

// text is the target file's patterns as YAML, for saving.
func (types *fileTypes) text() (string, error) {
	data, err := yaml.Marshal(types.own)
	if err != nil {
		return "", fmt.Errorf("writing %s: %w", fileTypesKey, err)
	}
	return string(data), nil
}

// fileTypesEditor is the modal's rows for the file types: one per pattern,
// with its kinds as buttons, and a last row to add one.
type fileTypesEditor struct {
	types *fileTypes
	// container holds the rows; they are made again on every change, since
	// a hidden widget would still take space.
	container *widget.Container
	pattern   *editor.Editor
	// adding is the kind the next pattern added gets.
	adding string
}

// newKind is the kind a pattern added starts with.
const newKind = "json"

// newFileTypesEditor makes the rows for the setting as the files set it.
func (app *app) newFileTypesEditor(face *text.Face) (*fileTypesEditor, error) {
	types, err := app.readFileTypes()
	if err != nil {
		return nil, err
	}
	scale := app.scale
	typesEditor := &fileTypesEditor{types: types, adding: newKind}
	typesEditor.container = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		widget.RowLayoutOpts.Spacing(int(4*scale)),
	)))
	options := app.editorOptions(face, "Pattern, then a language if it has no button: .pxlvl, levels/*, *.tmpl html", func(string) { app.addFileType() })
	options.MaxLines = 1
	typesEditor.pattern = editor.New(options)
	return typesEditor, nil
}

// readFileTypes reads the setting from every file, the target's to edit.
func (app *app) readFileTypes() (*fileTypes, error) {
	page := app.settingsPage
	values := make([]string, len(page.read))
	for index, read := range page.read {
		values[index] = read.Values[fileTypesKey]
	}
	return newFileTypes(values, app.layerNames(), page.target)
}

// buildFileTypes makes the rows again from the setting as edited.
func (app *app) buildFileTypes() {
	modal := app.settingModal
	typesEditor := modal.types
	face := app.settingsPage.face
	theme := app.theme
	scale := app.scale
	row := func() *widget.Container {
		return widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Spacing(int(4 * scale)),
		)))
	}
	label := func(text string, width int) *widget.Text {
		return widget.NewText(
			widget.TextOpts.Text(text, face, theme.Text),
			widget.TextOpts.Padding(&widget.Insets{Top: int(3 * scale), Right: int(6 * scale)}),
			widget.TextOpts.WidgetOpts(widget.WidgetOpts.MinSize(width, 0)),
		)
	}
	rows := typesEditor.types.rows()
	patternWidth := int(120 * scale)
	for _, each := range rows {
		width, _ := text.Measure(each.pattern+"  ", *face, 0)
		patternWidth = max(patternWidth, int(width))
	}

	typesEditor.container.RemoveChildren()
	if len(rows) == 0 {
		typesEditor.container.AddChild(widget.NewText(widget.TextOpts.Text("No file types yet: add one below.", face, theme.Dim)))
	}
	for _, each := range rows {
		line := row()
		line.AddChild(label(each.pattern, patternWidth))
		choices := fileTypeChoices
		if !slices.Contains(choices, each.kind) {
			choices = append(slices.Clone(choices), each.kind) // a language typed in
		}
		for _, choice := range choices {
			pattern, picked := each.pattern, choice
			button := app.newButton(face, picked, fileTypeTooltip(pattern, picked)+" in "+app.targetName()+".", func() {
				typesEditor.types.setKind(pattern, picked)
				app.buildFileTypes()
			})
			switch {
			case each.kind == picked && each.own:
				button.SetImage(app.kit.ChoiceImage(true))
			case each.kind == picked:
				button.SetImage(app.kit.ToggleImage(true)) // inherited: lit, not picked
			}
			line.AddChild(button)
		}
		if each.own {
			pattern := each.pattern
			line.AddChild(app.newButton(face, "Remove", "Take "+pattern+" out of "+app.targetName()+".", func() {
				typesEditor.types.remove(pattern)
				app.buildFileTypes()
			}))
		}
		if each.note != "" {
			line.AddChild(widget.NewText(widget.TextOpts.Text(each.note, face, theme.Dim),
				widget.TextOpts.Padding(&widget.Insets{Top: int(3 * scale), Left: int(6 * scale)})))
		}
		typesEditor.container.AddChild(line)
	}

	adding := row()
	typesEditor.pattern.GetWidget().MinWidth = patternWidth
	adding.AddChild(typesEditor.pattern)
	for _, choice := range fileTypeChoices {
		picked := choice
		button := app.newButton(face, picked, "Add the pattern as "+picked+". A language without a button is typed after the pattern.", func() {
			typesEditor.adding = picked
			app.buildFileTypes()
		})
		if picked == typesEditor.adding {
			button.SetImage(app.kit.ChoiceImage(true))
		}
		adding.AddChild(button)
	}
	adding.AddChild(app.newButton(face, "Add", "Add the pattern to "+app.targetName()+". Enter does the same.", app.addFileType))
	typesEditor.container.AddChild(adding)
	modal.panel.RequestRelayout()
}

// addFileType adds the pattern typed; with nothing typed, Enter saves.
func (app *app) addFileType() {
	modal := app.settingModal
	if modal == nil || modal.types == nil {
		return
	}
	typesEditor := modal.types
	typed := typesEditor.pattern.GetText()
	if strings.TrimSpace(typed) == "" {
		app.saveSettingModal()
		return
	}
	pattern, kind, err := typesEditor.types.add(typed, typesEditor.adding)
	if err != nil {
		app.setModalStatus(err.Error())
		return
	}
	typesEditor.pattern.SetText("")
	app.setModalStatus("Added " + pattern + " as " + kind + " · Save writes it to " + app.targetName())
	app.buildFileTypes()
}

// removeFileTypes saves file types with no rows left: the target file then
// sets none, so the setting goes from it.
func (app *app) removeFileTypes() (string, bool) {
	page := app.settingsPage
	if _, ok := page.read[page.target].Values[fileTypesKey]; !ok {
		return "No file types to save in " + app.targetName(), false
	}
	return app.removeSetting(fileTypesKey)
}

// fileTypeTooltip says what giving a pattern a kind or a language does.
func fileTypeTooltip(pattern string, kind string) string {
	switch kind {
	case string(scope.Indentation):
		return "Find " + pattern + "'s code units by indentation, keeping its colours"
	case string(scope.Lines):
		return "Show fixed lines around " + pattern + "'s changes, keeping its colours"
	}
	if kind == string(scope.Go) || kind == string(scope.JSON) {
		return "Colour " + pattern + " as " + kind + " and find its code units as " + kind
	}
	return "Colour " + pattern + " as " + kind + "; its code units are found by indentation"
}
