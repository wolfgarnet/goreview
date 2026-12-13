package main

import (
	"fmt"
	stdimage "image"
	"image/color"
	"maps"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/coreframe/keys"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/coreframe/palette"
	"github.com/wolfgarnet/goreview/coreframe/textedit/editor"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/syntax"
	"github.com/wolfgarnet/goreview/themes"
)

// themeEditor is a page over the window for one of the reviewer's own
// themes: a row per colour with a swatch, edited one at a time in a line
// under the list. The window shows the theme as edited while it is open.
type themeEditor struct {
	ui    *ebitenui.UI
	page  *widget.Container
	title *widget.Text
	// themes holds a button per theme of the reviewer's own, to switch.
	themes *widget.Container
	input  *widget.TextInput
	list   *widget.List
	detail *widget.Text
	line   *editor.Editor
	// lineField holds the line, or the picker in its place while it is
	// open: a hidden widget would still take space.
	lineField *widget.Container
	picker    *widgets.ColourPicker
	// picking is set while the picker edits the row, not the line.
	picking bool
	// targets are the Save to buttons, one per settings file; target is
	// the file picked, an index of the layers.
	targets   []*widget.Button
	target    int
	targetRow *widget.Container
	status    *widget.Text
	face      *text.Face
	open      bool

	edit *themeEdit
	// made is the theme as edited, last made without an error.
	made  themes.Theme
	rows  []*themeRow
	shown []any
	// selected is the row selected, an index of shown.
	selected int
	// editing is the row the line edits, nil when the filter has the keys.
	editing *themeRow
	// typed is the line's text when last tried, to try it again on change.
	typed string
	// focusLine and focusFilter move the keys on the next update: done
	// at once, the Enter that moved them would reach the other field too.
	focusLine, focusFilter bool
	// following is set while the selection is moved by a key.
	following bool
	// pressed is the row a click started on.
	pressed any
	// discardArmed is set once Escape found edits not saved: a second
	// press discards them.
	discardArmed bool
}

const themeFilterPlaceholder = "Filter colours — ↑ ↓ move, Enter or a click edits, Ctrl+S saves, Escape closes"

// newThemeEditor makes the page; it opens with openThemeEditor.
func (app *app) newThemeEditor(face *text.Face) {
	theme := app.theme
	scale := app.scale
	editorPage := &themeEditor{face: face}
	app.themeEditor = editorPage

	padding := &widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}
	editorPage.title = widget.NewText(widget.TextOpts.Text("", face, theme.Text), widget.TextOpts.Padding(padding))
	editorPage.detail = widget.NewText(widget.TextOpts.Text("", face, theme.Dim), widget.TextOpts.Padding(padding))
	editorPage.status = widget.NewText(widget.TextOpts.Text("", face, theme.Text), widget.TextOpts.Padding(padding))
	editorPage.themes = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(4*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Bottom: int(4 * scale)}),
	)))
	background := image.NewNineSliceColor(theme.Background)
	editorPage.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{Idle: background, Disabled: background}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder(themeFilterPlaceholder),
		widget.TextInputOpts.SubmitOnEnter(true),
		widget.TextInputOpts.AllowDuplicateSubmit(true),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			app.filterThemeRows(args.InputText)
		}),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			app.startThemeEdit()
		}),
	)
	options := app.editorOptions(face, "Enter edits the selected row: \"#rrggbb\", a name, or mix, alpha, lighten, darken", func(string) { app.acceptThemeEdit() })
	options.MaxLines = 1
	editorPage.line = editor.New(options)
	editorPage.picker = app.kit.ColourPicker(*face, app.pickerChanged)
	field := func(child widget.PreferredSizeLocateableWidget) *widget.Container {
		row := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(4 * scale)}),
		)))
		row.AddChild(child)
		return row
	}
	editorPage.list = app.kit.List(face, 0,
		func(entry any) string { return app.themeRowLabel(entry.(*themeRow)) },
		func(entry any) {
			// The list tells of a selection after the update, so this also
			// hears of those made here: the row selected already is left.
			index := slices.Index(editorPage.shown, entry)
			if editorPage.following || index < 0 || index == editorPage.selected {
				return
			}
			if entry.(*themeRow).kind == rowHeading {
				app.selectThemeRow(index, 1) // onto the row under it
				return
			}
			editorPage.selected = index
			app.showThemeRow()
		},
		widget.ListOpts.EntryProcessBBCode(true), // the swatches
	)
	targets := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(4*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Bottom: int(4 * scale)}),
	)))
	editorPage.targetRow = targets
	actions := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(4*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Bottom: int(8 * scale)}),
	)))
	actions.AddChild(
		app.newButton(face, "Save", "Write the theme where Save to points, and use it. Ctrl+S does the same.", app.saveThemeEdit),
		app.newButton(face, "Pick", "Pick the selected row's colour by eye. Ctrl+P, or a click on a swatch, does the same.", app.openPicker),
		app.newButton(face, "Clear", "Clear the selected row: a colour goes back to the base's, a palette entry or group colour goes. Ctrl+Delete does the same.", app.clearThemeRow),
		app.newButton(face, "Move up", "Move the selected group colour up the list. Alt+↑ does the same.", func() { app.moveThemeRow(-1) }),
		app.newButton(face, "Move down", "Move the selected group colour down the list. Alt+↓ does the same.", func() { app.moveThemeRow(1) }),
		app.newButton(face, "Edit as YAML", "Edit your themes as YAML on the settings page.", app.themesAsYAML),
		app.newButton(face, "Close", "Close the editor. With changes not saved, press it, or Escape, twice to discard them.", app.closeThemeEditorAsked),
	)
	editorPage.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			// Title, themes, filter, rows, the row's detail, the line,
			// status, Save to, buttons.
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, false, true, false, false, false, false, false}),
		)),
	)
	editorPage.lineField = field(editorPage.line)
	editorPage.page.AddChild(editorPage.title, editorPage.themes, field(editorPage.input), editorPage.list,
		editorPage.detail, editorPage.lineField, editorPage.status, targets, actions)
	editorPage.ui = app.kit.WindowModal(editorPage.page)
}

// openThemeEditor edits the theme in use. A built-in theme is edited by a
// copy: one not changed yet, else a new one.
func (app *app) openThemeEditor() {
	name := app.settings.Display.Theme
	if _, own := app.settings.Themes[name]; !own {
		app.editBuiltin(name)
		return
	}
	app.editTheme(name)
}

// editTheme opens the page on a theme of the reviewer's own.
func (app *app) editTheme(name string) {
	editorPage := app.themeEditor
	edit, err := newThemeEdit(app.settings, name)
	if err != nil {
		app.notices.Notify(err.Error())
		return
	}
	made, err := edit.make()
	if err != nil {
		app.notices.Notify("The theme doesn't load: " + err.Error())
		return
	}
	editorPage.edit, editorPage.made = edit, made
	editorPage.editing, editorPage.discardArmed = nil, false
	// Saved where it is defined; a theme no file defines yet, to yours.
	editorPage.target = config.ThemeLayer(app.readLayers(), name)
	if editorPage.target < 0 {
		editorPage.target = max(app.layerIndex("user"), 0)
	}
	app.refreshThemeTargets()
	editorPage.open, editorPage.focusFilter = true, true
	editorPage.line.SetText("")
	app.buildThemeButtons()
	app.setThemeEditorText(editorPage.status, "")
	app.refreshThemeRows()
	app.previewTheme()
}

func (app *app) themeEditorOpen() bool {
	return app.themeEditor != nil && app.themeEditor.open
}

// closeThemeEditor closes the page, edits not saved dropped, and puts the
// theme the settings pick back in the window.
func (app *app) closeThemeEditor() {
	editorPage := app.themeEditor
	if !app.themeEditorOpen() {
		return
	}
	editorPage.open, editorPage.editing = false, nil
	editorPage.input.Focus(false)
	editorPage.line.Focus(false)
	if theme, err := app.settings.Theme(); err == nil {
		app.switchTheme(theme)
	}
}

// closeThemeEditorAsked closes the page, or with edits not saved asks for
// a second press first.
func (app *app) closeThemeEditorAsked() {
	editorPage := app.themeEditor
	if editorPage.edit.dirty() && !editorPage.discardArmed {
		editorPage.discardArmed = true
		app.setThemeEditorText(editorPage.status, "Changes not saved · Save (Ctrl+S) keeps them; Escape or Close again discards them")
		return
	}
	app.closeThemeEditor()
}

// previewTheme shows the theme as edited in the window.
func (app *app) previewTheme() {
	app.switchTheme(app.themeEditor.made)
}

// buildThemeButtons makes a button per theme: the built-in ones, edited
// by a copy, then the reviewer's own, the one edited picked.
func (app *app) buildThemeButtons() {
	editorPage := app.themeEditor
	editorPage.themes.RemoveChildren()
	editorPage.themes.AddChild(widget.NewText(widget.TextOpts.Text("Theme", editorPage.face, app.theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Top: int(3 * app.scale), Right: int(6 * app.scale)})))
	for _, name := range themes.Names {
		editorPage.themes.AddChild(app.newButton(editorPage.face, name, "Edit a copy of "+name+": one you haven't changed, else a new one.",
			func() { app.switchEditedTheme(name) }))
	}
	for _, name := range slices.Sorted(maps.Keys(app.settings.Themes)) {
		button := app.newButton(editorPage.face, name, "Edit "+name+".", func() { app.switchEditedTheme(name) })
		if name == editorPage.edit.name {
			button.SetImage(app.kit.ChoiceImage(true))
		}
		editorPage.themes.AddChild(button)
	}
	editorPage.page.RequestRelayout()
}

// switchEditedTheme edits another theme, once the edits are saved or gone.
func (app *app) switchEditedTheme(name string) {
	editorPage := app.themeEditor
	if name == editorPage.edit.name {
		return
	}
	if editorPage.edit.dirty() {
		app.setThemeEditorText(editorPage.status, "Save the changes to "+editorPage.edit.name+" first, or close the editor to discard them")
		return
	}
	if _, builtin := themes.Builtin[name]; builtin {
		app.editBuiltin(name)
		return
	}
	app.editTheme(name)
}

// setThemeEditorText changes a text of the page and lays it out again.
func (app *app) setThemeEditorText(label *widget.Text, value string) {
	if label.Label == value {
		return
	}
	label.Label = value
	app.themeEditor.page.RequestRelayout()
}

// refreshThemeRows makes the rows again from the theme as edited, keeping
// the filter and, where it is still there, the row selected.
func (app *app) refreshThemeRows() {
	editorPage := app.themeEditor
	var selected *themeRow
	if editorPage.selected >= 0 && editorPage.selected < len(editorPage.shown) {
		selected = editorPage.shown[editorPage.selected].(*themeRow)
	}
	editorPage.rows = editorPage.edit.rows(editorPage.made)
	title := "Theme " + editorPage.edit.name
	if index := config.ThemeLayer(app.readLayers(), editorPage.edit.name); index >= 0 {
		title += " in the " + app.layers[index].Name + " file"
	}
	if editorPage.edit.dirty() {
		title += " · changed"
	}
	app.setThemeEditorText(editorPage.title, title)
	app.filterThemeRows(editorPage.input.GetText())
	if selected != nil {
		for index, shown := range editorPage.shown {
			row := shown.(*themeRow)
			if *row == *selected {
				app.selectThemeRow(index, 1)
			}
		}
	}
}

// readLayers reads every settings file, as the page shows them.
func (app *app) readLayers() []config.LayerValues {
	var read []config.LayerValues
	for _, layer := range app.layers {
		read = append(read, layer.Read())
	}
	return read
}

// filterThemeRows shows the rows matching the filter by name or by what
// they colour, each under its heading; the first row that isn't a heading
// is selected.
func (app *app) filterThemeRows(filter string) {
	editorPage := app.themeEditor
	if !editorPage.open {
		return
	}
	editorPage.shown = nil
	var heading *themeRow
	for _, row := range editorPage.rows {
		if row.kind == rowHeading {
			heading = row
			continue
		}
		if filter != "" {
			if _, _, ok := palette.Match(filter, themeRowName(row)+" "+themes.ColourDoes(row.name)); !ok {
				continue
			}
		}
		if heading != nil {
			editorPage.shown = append(editorPage.shown, heading)
			heading = nil
		}
		editorPage.shown = append(editorPage.shown, row)
	}
	editorPage.list.SetEntries(editorPage.shown)
	editorPage.selected = 0
	app.selectThemeRow(0, 1)
	if len(editorPage.shown) == 0 {
		app.setThemeEditorText(editorPage.detail, "No colour matches")
	}
}

// selectThemeRow selects a row, stepping over headings in direction.
func (app *app) selectThemeRow(index int, direction int) {
	editorPage := app.themeEditor
	if len(editorPage.shown) == 0 {
		return
	}
	index = max(0, min(index, len(editorPage.shown)-1))
	for editorPage.shown[index].(*themeRow).kind == rowHeading {
		next := index + direction
		if next < 0 || next >= len(editorPage.shown) {
			direction = -direction // the last row is a heading: go back
			next = index + direction
			if next < 0 || next >= len(editorPage.shown) {
				return
			}
		}
		index = next
	}
	editorPage.selected = index
	editorPage.following = true
	editorPage.list.SetSelectedEntry(editorPage.shown[index])
	editorPage.following = false
	app.showThemeRow()
}

// selectedThemeRow is the row selected, nil for none.
func (app *app) selectedThemeRow() *themeRow {
	editorPage := app.themeEditor
	if editorPage.selected < 0 || editorPage.selected >= len(editorPage.shown) {
		return nil
	}
	row := editorPage.shown[editorPage.selected].(*themeRow)
	if row.kind == rowHeading {
		return nil
	}
	return row
}

// showThemeRow says what the selected row is for, and shows its value in
// the line while it isn't being edited.
func (app *app) showThemeRow() {
	editorPage := app.themeEditor
	row := app.selectedThemeRow()
	if row == nil {
		return
	}
	value, own := editorPage.edit.text(row)
	detail := themeRowName(row) + " — " + themeRowDoes(row, editorPage.made)
	if !own && row.kind != rowAddPalette && row.kind != rowAddGroup {
		detail += " · from the base"
	}
	app.setThemeEditorText(editorPage.detail, detail)
	if editorPage.editing == nil {
		editorPage.line.SetText(value)
	}
}

// themeRowName is a row's name as the rows show it.
func themeRowName(row *themeRow) string {
	switch row.kind {
	case rowBase:
		return "base"
	case rowFade:
		return "fade"
	case rowAddPalette:
		return "add a palette entry"
	case rowGroup:
		return fmt.Sprintf("group %d", row.index+1)
	case rowStyle:
		return strings.TrimPrefix(row.name, "syntax.")
	case rowEffect:
		return "effect " + row.name
	case rowAddGroup:
		return "add a group colour"
	}
	return row.name
}

// themeRowDoes says what a row is for.
func themeRowDoes(row *themeRow, made themes.Theme) string {
	switch row.kind {
	case rowBase:
		return "the theme it starts from: dark, light, retro, salary, or one of yours"
	case rowFade:
		return "how far checked code fades towards the background, as 45%"
	case rowPalette:
		return "a name of your own for a colour, written name: colour; renaming it renames its uses"
	case rowAddPalette:
		return "type name: colour, as ink: \"#1b1612\""
	case rowGroup:
		return "tells change groups apart, by their place in the list"
	case rowAddGroup:
		return "type a colour to add to the end of the list"
	case rowStyle:
		return "bold, italic, bold italic or plain, for " + themes.ColourDoes(row.name)
	case rowEffect:
		return effectRowDoes(row.name, made.Effect)
	}
	return themes.ColourDoes(row.name)
}

// themeRowLabel is a row as the list shows it: a heading, or a swatch, the
// name and the value as written; the base's dimmed.
func (app *app) themeRowLabel(row *themeRow) string {
	editorPage := app.themeEditor
	theme := editorPage.made
	dim := "[color=" + hexColour(theme.Dim) + "]"
	if row.kind == rowHeading {
		return dim + markdown.KeepBrackets(strings.ToUpper(row.name)) + "[/color]"
	}
	swatch := "   "
	if colour, ok := themeRowColour(row, theme); ok {
		swatch = "[color=" + hexColour(look.Over(colour, theme.HeaderBackground)) + "]███[/color]"
	}
	value, own := editorPage.edit.text(row)
	if row.kind == rowPalette {
		_, value, _ = strings.Cut(value, ": ")
	}
	name := fmt.Sprintf("%-22s", themeRowName(row))
	switch {
	case row.kind == rowAddPalette || row.kind == rowAddGroup:
		return "    " + dim + markdown.KeepBrackets(themeRowName(row)) + "…[/color]"
	case !own:
		shown := "from the base"
		if colour, ok := themeRowColour(row, theme); ok {
			shown += " · " + look.Format(colour)
		}
		if row.kind == rowBase {
			shown = "dark (left out)"
		}
		if row.kind == rowFade {
			shown = "from the base · " + look.FormatPercent(theme.Fade)
		}
		if row.kind == rowEffect {
			shown = "from the base · " + effectShown(row.name, theme.Effect)
		}
		if row.kind == rowStyle {
			kind, _ := themes.CodeKind(row.name)
			base, later := syntax.Fallback[kind]
			if !later {
				base = kind
			}
			shown = "from the base · " + look.FormatStyle(theme.CodeStyle(kind, base))
		}
		return swatch + " " + markdown.KeepBrackets(name) + dim + markdown.KeepBrackets(shown) + "[/color]"
	}
	return swatch + " " + markdown.KeepBrackets(name) + markdown.KeepBrackets(value)
}

// themeRowColour is the colour a row gives in a theme, false for rows that
// give none.
func themeRowColour(row *themeRow, theme themes.Theme) (color.Color, bool) {
	switch row.kind {
	case rowColour:
		return theme.Colour(row.name)
	case rowPalette:
		colour, ok := theme.Palette[row.name]
		return colour, ok
	case rowGroup:
		if row.index < len(theme.Groups) {
			return theme.Groups[row.index], true
		}
	case rowEffect:
		if row.name == "tint" && theme.Effect.Name != "" {
			return theme.Effect.Colour(), true
		}
	}
	return nil, false
}

// effectRowDoes says what a part of the effect is for.
func effectRowDoes(part string, effect look.Effect) string {
	switch part {
	case "name":
		return strings.Join(look.EffectNames, ", ") + ", or " + look.NoEffect + " to drop the base's; turned off for all with display.effects"
	case "strength":
		return "how strong the effect is, as 30%"
	}
	if effect.Name == "" {
		return "the effect's colour; name an effect first"
	}
	return effect.Name + " " + look.EffectDoes(effect.Name)
}

// effectShown is a part of the effect as the theme has it.
func effectShown(part string, effect look.Effect) string {
	if effect.Name == "" {
		return "none"
	}
	switch part {
	case "name":
		return effect.Name
	case "strength":
		return look.FormatPercent(effect.Strength)
	}
	if effect.Tint == nil {
		return "its own"
	}
	return look.Format(effect.Tint)
}

// startThemeEdit gives the selected row to the line, its value selected.
func (app *app) startThemeEdit() {
	editorPage := app.themeEditor
	row := app.selectedThemeRow()
	if row == nil {
		return
	}
	editorPage.editing = row
	value, _ := editorPage.edit.text(row)
	editorPage.line.SetText(value)
	editorPage.line.Text().SelectAll()
	editorPage.typed = value
	editorPage.focusLine = true
	app.setThemeEditorText(editorPage.status, "Enter keeps it · Escape undoes it · an empty value clears the row")
}

// dropUntouchedEdit ends a line edit with nothing typed, so the picker can
// take over from it; a click on a row opens one. With something typed it
// says what to do first, rather than nothing at all, and says no.
func (app *app) dropUntouchedEdit() bool {
	editorPage := app.themeEditor
	row := editorPage.editing
	if row == nil {
		return true
	}
	if start, _ := editorPage.edit.text(row); editorPage.line.GetText() != start {
		app.setThemeEditorText(editorPage.status, "Enter keeps what's typed, Escape undoes it; then pick")
		return false
	}
	app.undoThemeEdit()
	return true
}

// openPicker edits the selected row's colour with the picker, in the
// line's place. It starts at the row's colour, from the palette entry the
// row names, if it names one.
func (app *app) openPicker() {
	editorPage := app.themeEditor
	if editorPage.picking || !app.dropUntouchedEdit() {
		return
	}
	row := app.selectedThemeRow()
	if row == nil {
		return
	}
	colour, ok := themeRowColour(row, editorPage.made)
	if !ok {
		app.setThemeEditorText(editorPage.status, "Only colours are picked: this row has none")
		return
	}
	app.startThemeEdit()
	editorPage.focusLine = false
	editorPage.input.Focus(false)
	value, _ := editorPage.edit.text(row)
	if row.kind == rowPalette {
		_, value, _ = strings.Cut(value, ": ")
	}
	from := ""
	if _, named := editorPage.made.Palette[value]; named {
		from = value
	}
	var chips []widgets.Swatch
	for _, name := range slices.Sorted(maps.Keys(editorPage.made.Palette)) {
		if row.kind == rowPalette && name == row.name {
			continue // an entry from itself is a loop
		}
		chips = append(chips, widgets.Swatch{Name: name, Colour: editorPage.made.Palette[name]})
	}
	// The colours the theme's rows end up as, so matching one is a click.
	var inUse []color.Color
	for _, other := range editorPage.edit.rows(editorPage.made) {
		if used, ok := themeRowColour(other, editorPage.made); ok {
			inUse = append(inUse, used)
		}
	}
	editorPage.picker.Begin(colour, from, chips, inUse)
	editorPage.picking = true
	editorPage.lineField.RemoveChildren()
	editorPage.lineField.AddChild(editorPage.picker)
	editorPage.page.RequestRelayout()
	app.setThemeEditorText(editorPage.status, "← → move the slider · ↑ ↓ pick another · Shift for big steps · a swatch starts from it · Enter keeps · Escape drops")
}

// closePicker puts the line back in the picker's place.
func (app *app) closePicker() {
	editorPage := app.themeEditor
	if !editorPage.picking {
		return
	}
	editorPage.picking = false
	editorPage.picker.Focus(false)
	editorPage.lineField.RemoveChildren()
	editorPage.lineField.AddChild(editorPage.line)
	editorPage.page.RequestRelayout()
}

// pickerChanged writes the colour picked into the line, which the window
// then follows, as it follows typing.
func (app *app) pickerChanged() {
	editorPage := app.themeEditor
	row := editorPage.editing
	if row == nil {
		return
	}
	value := editorPage.picker.Expression()
	if row.kind == rowPalette {
		value = row.name + ": " + value
	}
	editorPage.line.SetText(value)
}

// tryThemeEdit makes the theme with the line as typed and shows it, so the
// window follows the typing; a mistake says why and keeps the last colours.
func (app *app) tryThemeEdit() {
	editorPage := app.themeEditor
	typed := editorPage.line.GetText()
	if editorPage.editing == nil || typed == editorPage.typed {
		return
	}
	editorPage.typed = typed
	trial := *editorPage.edit
	trial.source = cloneTheme(editorPage.edit.source)
	if err := trial.set(editorPage.editing, typed, editorPage.made); err != nil {
		app.setThemeEditorText(editorPage.status, err.Error())
		return
	}
	made, err := trial.make()
	if err != nil {
		app.setThemeEditorText(editorPage.status, err.Error())
		return
	}
	app.setThemeEditorText(editorPage.status, "Enter keeps it · Escape undoes it")
	app.switchTheme(made)
}

// acceptThemeEdit keeps the line's value for the row edited.
func (app *app) acceptThemeEdit() {
	editorPage := app.themeEditor
	row := editorPage.editing
	if row == nil {
		return
	}
	typed := editorPage.line.GetText()
	if err := editorPage.edit.set(row, typed, editorPage.made); err != nil {
		app.setThemeEditorText(editorPage.status, err.Error())
		return
	}
	if row.kind == rowPalette {
		// Renamed, the row follows the name.
		if name, _, ok := strings.Cut(typed, ":"); ok {
			row.name = strings.TrimSpace(name)
		}
	}
	app.stopThemeEdit()
	app.themeChanged("")
	if row.kind == rowAddPalette || row.kind == rowAddGroup {
		app.setThemeEditorText(editorPage.status, "Added · Ctrl+S saves")
	}
}

// stopThemeEdit gives the keys back to the filter, the line showing the
// row's value as kept.
func (app *app) stopThemeEdit() {
	editorPage := app.themeEditor
	app.closePicker()
	editorPage.editing = nil
	editorPage.line.Focus(false)
	editorPage.focusFilter = true
	app.setThemeEditorText(editorPage.status, "")
	app.showThemeRow()
}

// undoThemeEdit drops what the line has, and the window shows the theme as
// it was.
func (app *app) undoThemeEdit() {
	app.stopThemeEdit()
	app.previewTheme()
}

// themeChanged makes the theme again after an edit, shows it, and says
// status.
func (app *app) themeChanged(status string) {
	editorPage := app.themeEditor
	if made, err := editorPage.edit.make(); err == nil {
		editorPage.made = made
	}
	editorPage.discardArmed = false
	app.previewTheme()
	app.refreshThemeRows()
	if status != "" {
		app.setThemeEditorText(editorPage.status, status)
	}
}

// clearThemeRow clears the selected row.
func (app *app) clearThemeRow() {
	editorPage := app.themeEditor
	row := app.selectedThemeRow()
	if row == nil || editorPage.editing != nil {
		return
	}
	if err := editorPage.edit.clear(row, editorPage.made); err != nil {
		app.setThemeEditorText(editorPage.status, err.Error())
		return
	}
	app.themeChanged("Cleared " + themeRowName(row) + " · Ctrl+S saves")
}

// moveThemeRow moves the selected group colour up or down.
func (app *app) moveThemeRow(direction int) {
	editorPage := app.themeEditor
	row := app.selectedThemeRow()
	if row == nil || editorPage.editing != nil {
		return
	}
	if err := editorPage.edit.move(row, direction, editorPage.made); err != nil {
		app.setThemeEditorText(editorPage.status, err.Error())
		return
	}
	app.themeChanged("")
}

// saveThemeEdit writes the theme to the file that defines it, checked with
// every file, and reads the settings again.
func (app *app) saveThemeEdit() {
	editorPage := app.themeEditor
	edit := editorPage.edit
	index := editorPage.target
	if err := config.SaveTheme(app.layers, index, edit.name, edit.source); err != nil {
		app.setThemeEditorText(editorPage.status, "Not saved: "+err.Error())
		return
	}
	// The file picks the theme now, as it would after a save on the page.
	delete(app.runSettings, "display.theme")
	if app.settingsPage != nil {
		app.readSettingsFiles()
	}
	if err := app.reloadSettings(); err != nil {
		app.setThemeEditorText(editorPage.status, "Saved, but the settings don't load: "+err.Error())
		return
	}
	edit.saved = cloneTheme(edit.source)
	edit.settings = app.settings
	file := app.layers[index].Name
	status := "Saved " + edit.name + " to the " + file + " file, and in use"
	if defined := config.ThemeLayer(app.readLayers(), edit.name); defined > index {
		// Themes merge by name: the file above wins.
		status = "Saved " + edit.name + " to the " + file + " file · the " + app.layers[defined].Name + " file defines it too, and wins"
	} else if source := app.settingSource("display.theme"); app.settingsPage != nil && source != file {
		// A file above picks a theme too, and goes on deciding it.
		status = "Saved " + edit.name + " to the " + file + " file · " + source + " still picks display.theme: remove it there to use it"
	}
	app.themeChanged(status)
}

// chooseThemeTarget picks the settings file Save writes to.
func (app *app) chooseThemeTarget(index int) {
	editorPage := app.themeEditor
	editorPage.target = index
	app.refreshThemeTargets()
	app.setThemeEditorText(editorPage.status, "Save writes "+editorPage.edit.name+" to the "+app.layers[index].Name+" file, and uses it")
}

// refreshThemeTargets marks the Save to button picked, made first when
// the settings files changed.
func (app *app) refreshThemeTargets() {
	editorPage := app.themeEditor
	if len(editorPage.targets) != len(app.layers) {
		row := editorPage.targetRow
		row.RemoveChildren()
		row.AddChild(widget.NewText(widget.TextOpts.Text("Save to", editorPage.face, app.theme.Dim),
			widget.TextOpts.Padding(&widget.Insets{Top: int(3 * app.scale), Right: int(6 * app.scale)})))
		editorPage.targets = nil
		for index, name := range app.layerNames() {
			button := app.newButton(editorPage.face, name, app.targetTooltip(index), func() { app.chooseThemeTarget(index) })
			editorPage.targets = append(editorPage.targets, button)
			row.AddChild(button)
		}
		editorPage.page.RequestRelayout()
	}
	for index, button := range editorPage.targets {
		button.SetImage(app.kit.ChoiceImage(index == editorPage.target))
	}
}

// themesAsYAML leaves for the settings page's YAML box, once the edits are
// saved or gone.
func (app *app) themesAsYAML() {
	editorPage := app.themeEditor
	if editorPage.edit.dirty() {
		app.setThemeEditorText(editorPage.status, "Save the changes first, or close the editor to discard them")
		return
	}
	app.closeThemeEditor()
	app.openSettingsPage()
	app.openSettingModal("themes")
}

// updateThemeEditor runs instead of the window's update while the page is
// open.
func (app *app) updateThemeEditor() {
	editorPage := app.themeEditor
	cursor := stdimage.Pt(ebiten.CursorPosition())
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape) && editorPage.editing != nil:
		app.undoThemeEdit()
		return
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		app.closeThemeEditorAsked()
		return
	case editorPage.picking && (inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)):
		app.acceptThemeEdit()
		return
	case keys.ControlPressed(ebiten.KeyP):
		app.openPicker()
		return
	case keys.ControlPressed(ebiten.KeyS):
		if editorPage.editing != nil {
			app.acceptThemeEdit()
		}
		if editorPage.editing == nil {
			app.saveThemeEdit()
		}
		return
	}
	if editorPage.focusLine {
		editorPage.input.Focus(false)
		editorPage.line.Focus(true)
		editorPage.focusLine = false
	}
	if editorPage.focusFilter {
		editorPage.line.Focus(false)
		editorPage.input.Focus(true)
		editorPage.focusFilter = false
	}
	if editorPage.editing == nil {
		switch {
		case alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
			app.moveThemeRow(-1)
		case alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
			app.moveThemeRow(1)
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
			app.selectThemeRow(editorPage.selected+1, 1)
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
			app.selectThemeRow(editorPage.selected-1, -1)
		case control && (inpututil.IsKeyJustPressed(ebiten.KeyDelete) || inpututil.IsKeyJustPressed(ebiten.KeyBackspace)):
			app.clearThemeRow()
			return
		}
	}
	width := float64(editorPage.page.GetWidget().Rect.Dx()) - 24*app.scale
	if width > 0 && editorPage.detail.MaxWidth != width {
		editorPage.detail.MaxWidth, editorPage.status.MaxWidth = width, width
		editorPage.page.RequestRelayout()
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		editorPage.pressed, _ = editorPage.list.EntryAt(cursor.X, cursor.Y)
		switch {
		case cursor.In(editorPage.input.GetWidget().Rect) && editorPage.editing != nil:
			app.undoThemeEdit()
		case cursor.In(editorPage.line.GetWidget().Rect) && editorPage.editing == nil:
			app.startThemeEdit()
		}
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) && editorPage.pressed != nil {
		released, _ := editorPage.list.EntryAt(cursor.X, cursor.Y)
		if released == editorPage.pressed && editorPage.editing != nil && !editorPage.picking && app.onSwatch(cursor) {
			app.dropUntouchedEdit()
		}
		if released == editorPage.pressed && editorPage.editing == nil {
			if index := slices.Index(editorPage.shown, released); index >= 0 && released.(*themeRow).kind != rowHeading {
				app.selectThemeRow(index, 1)
				if app.onSwatch(cursor) {
					app.openPicker()
				} else {
					app.startThemeEdit()
				}
			}
		}
		editorPage.pressed = nil
	}
	editorPage.ui.Update()
	app.tryThemeEdit()
}

// onSwatch says whether a point in the list is on a row's swatch.
func (app *app) onSwatch(point stdimage.Point) bool {
	editorPage := app.themeEditor
	swatchEnd := float64(editorPage.list.GetWidget().Rect.Min.X) + widgets.EntryPadding*app.scale + text.Advance("███ ", *editorPage.face)
	return float64(point.X) < swatchEnd
}

func (app *app) drawThemeEditor(screen *ebiten.Image) {
	if app.themeEditorOpen() {
		app.themeEditor.ui.Draw(screen)
	}
}
