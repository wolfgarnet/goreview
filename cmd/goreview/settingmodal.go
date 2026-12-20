package main

import (
	stdimage "image"
	"image/color"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe/textedit/editor"

	"github.com/wolfgarnet/goreview/config"
)

// thisRun names a value set on the command line, which lasts until
// goreview exits.
const thisRun = "this run"

// Lines the value box grows to before it scrolls: a list or map, a text,
// a number.
const (
	blockLines  = 12
	textLines   = 6
	numberLines = 1
)

// settingModal edits one setting over the settings page, the window dimmed
// under it: where the value goes, the value, and Save, Remove and Cancel.
// It is a widget tree of its own, so while it is open nothing under it
// takes a key or a click.
type settingModal struct {
	ui    *ebitenui.UI
	panel *widget.Container
	key   string
	kind  string

	targets []*widget.Button
	// choices are a switch's or a setting's few values, each a button;
	// chosen is the one picked. Without choices the value is typed in box.
	choices []string
	buttons []*widget.Button
	chosen  string
	box     *editor.Editor
	// types edits the file types as rows, in place of box; people the
	// activity's people.
	types  *fileTypesEditor
	people *peopleEditor

	save   *widget.Button
	remove *widget.Button
	status *widget.Text
	// focusPending focuses the box on the next update.
	focusPending bool
	// restoreTarget is where edits went before this setting moved them to
	// its own usual file, -1 when it didn't: put back on closing.
	restoreTarget int
}

// openSettingModal edits a setting in the modal, its value as the target
// file sets it, else as in force.
func (app *app) openSettingModal(key string) {
	page := app.settingsPage
	theme := app.theme
	scale := app.scale
	face := page.face
	kind, _ := app.settings.Kind(key)
	modal := &settingModal{key: key, kind: kind, restoreTarget: -1}
	if user := app.layerIndex("user"); key == peopleKey && user >= 0 && user != page.target {
		// The people one works with are the same in every repository.
		modal.restoreTarget, page.target = page.target, user
	}

	value, _ := app.settings.Get(key)
	shown := app.settings
	if page.target < len(page.read) {
		if set, ok := page.read[page.target].Values[key]; ok {
			value = set
			if fromFile, err := config.Default().With(key, set); err == nil {
				shown = fromFile
			}
		}
	}

	bounds := app.windowBounds()
	width := min(max(bounds.Dx()*2/3, int(560*scale)), bounds.Dx()-int(40*scale))
	inner := float64(width) - 32*scale
	text := func(label string, colour color.Color) *widget.Text {
		return widget.NewText(widget.TextOpts.Text(label, face, colour), widget.TextOpts.MaxWidth(inner))
	}
	row := func() *widget.Container {
		return widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Spacing(int(4 * scale)),
		)))
	}
	heading := func(label string) *widget.Text {
		return widget.NewText(widget.TextOpts.Text(label, face, theme.Dim),
			widget.TextOpts.Padding(&widget.Insets{Top: int(3 * scale), Right: int(6 * scale)}))
	}

	targets := row()
	targets.AddChild(heading("Save to"))
	for index, name := range app.layerNames() {
		chosen := index
		button := app.newButton(face, name, app.targetTooltip(index), func() { app.chooseModalTarget(chosen) })
		modal.targets = append(modal.targets, button)
		targets.AddChild(button)
	}

	var valueRow widget.PreferredSizeLocateableWidget
	modal.choices, _ = app.choices(key)
	if kind == "bool" {
		modal.choices = []string{"true", "false"}
	}
	switch {
	case key == fileTypesKey:
		typesEditor, err := app.newFileTypesEditor(face)
		if err != nil {
			app.setPageText(page.notice, err.Error())
			return
		}
		modal.types = typesEditor
		modal.box = typesEditor.pattern
		modal.focusPending = true
		valueRow = typesEditor.container
	case key == peopleKey:
		people, err := app.newPeopleEditor()
		if err != nil {
			app.setPageText(page.notice, err.Error())
			return
		}
		modal.people = people
		valueRow = people.container
	case modal.choices != nil:
		modal.chosen = value
		choices := row()
		choices.AddChild(heading("Value"))
		for _, choice := range modal.choices {
			picked := choice
			label := shownValue(choice)
			if choice == "" && key == "ai.agent" {
				label = `"" (the first found on PATH)`
			}
			button := app.newButton(face, label, "Make "+key+" "+label+". Save keeps it; ← → move between the values.", func() { app.chooseModalValue(picked) })
			modal.buttons = append(modal.buttons, button)
			choices.AddChild(button)
		}
		valueRow = choices
	default:
		options := app.editorOptions(face, "", func(string) { app.saveSettingModal() })
		options.MaxLines = map[string]int{"list": blockLines, "map": blockLines, "int": numberLines, "float": numberLines}[kind]
		if options.MaxLines == 0 {
			options.MaxLines = textLines
		}
		if kind == "list" || kind == "map" {
			options.Placeholder = "YAML, one item a line"
			options.Intercept = func(pressed ebiten.Key, shift bool, control bool) bool {
				if pressed != ebiten.KeyTab {
					return false
				}
				modal.box.Text().Type("  ") // YAML indents with spaces
				return true
			}
			if block, err := shown.Block(key); err == nil {
				value = block
			}
		}
		modal.box = editor.New(options)
		modal.box.SetText(value)
		modal.focusPending = true
		valueRow = modal.box
	}

	hint := "Enter saves · Escape cancels"
	switch {
	case modal.types != nil:
		hint = "Enter adds the pattern typed, or saves with none · Escape cancels"
	case modal.people != nil:
		hint = "A click on a name or an address changes it · Enter saves · Escape cancels"
	case modal.choices != nil:
		hint = "← → choose · " + hint
	case kind == "list" || kind == "map":
		hint = "Shift+Enter adds a line · Tab indents · " + hint
	case kind == "string":
		hint = "Shift+Enter adds a line · " + hint
	}
	modal.status = text(hint, theme.Dim)
	modal.save = app.newButton(face, "Save", "Write the value where Save to points, and use it at once. Enter does the same.", app.saveSettingModal)
	modal.remove = app.newButton(face, "Remove", "Take the setting out of where Save to points, so the file under it, or the default, decides it again.", app.removeFromModal)
	actions := row()
	actions.AddChild(modal.save, modal.remove, app.newButton(face, "Cancel", "Close without changing anything. Escape does the same.", app.closeSettingModal))

	modal.panel = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(width, 0),
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionCenter,
				VerticalPosition:   widget.AnchorLayoutPositionCenter,
			}),
		),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, nil),
			widget.GridLayoutOpts.Spacing(0, int(10*scale)),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(16*scale))),
		)),
	)
	modal.panel.AddChild(
		text(key, theme.Text),
		text(settingComment(key), theme.Dim),
		text(app.settingValues(key), theme.Dim),
		targets,
		valueRow,
		modal.status,
		actions,
	)
	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.Overlay)),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	root.AddChild(modal.panel)
	// Tab indents in the value box; it doesn't move between buttons.
	modal.ui = &ebitenui.UI{Container: root, DisableDefaultFocus: true}
	app.settingModal = modal
	page.input.Focus(false)
	if modal.types != nil {
		app.buildFileTypes()
	}
	if modal.people != nil {
		app.buildPeople()
	}
	app.refreshModal()
}

// targetTooltip says what saving to a target means: the file and whom it
// is for, or this run.
func (app *app) targetTooltip(target int) string {
	layer := app.layers[target]
	file := homeShort(layer.Base) + ".yaml"
	if read := layer.Read(); read.File != "" {
		file = homeShort(read.File) // the file there, .yml perhaps
	}
	whom := map[string]string{
		"user":       "Your settings, for every repository",
		"repository": "The repository's settings, shared with everyone who clones it",
		"private":    "Your settings for this repository alone, never committed",
	}[layer.Name]
	if whom == "" {
		whom = "The " + layer.Name + " settings"
	}
	return whom + ": " + file
}

// settingValues says what each file sets a setting to, and which wins.
func (app *app) settingValues(key string) string {
	page := app.settingsPage
	value, _ := app.settings.Get(key)
	initial, _ := config.Default().Get(key)
	sets := []string{"default: " + shownValue(initial)}
	for index, read := range page.read {
		set, ok := read.Values[key]
		if !ok {
			set = "not set"
		} else {
			set = shownValue(set)
		}
		sets = append(sets, app.layers[index].Name+": "+set)
	}
	if set, ok := app.runSettings[key]; ok {
		sets = append(sets, thisRun+": "+shownValue(set))
	}
	lines := "In force: " + shownValue(value) + ", from " + app.settingSource(key) + "\n" + strings.Join(sets, " · ")
	if fixed := fixedSettings[key]; fixed != "" {
		lines += "\nRead only at start: " + fixed
	}
	return lines
}

func (app *app) settingModalOpen() bool { return app.settingModal != nil }

// closeSettingModal drops the edit, back to the page.
func (app *app) closeSettingModal() {
	if app.settingModal == nil {
		return
	}
	if restore := app.settingModal.restoreTarget; restore >= 0 {
		app.settingsPage.target = restore
	}
	app.settingModal = nil
	if app.settingsPageOpen() {
		app.settingsPage.focusPending = true
	}
}

// targetName is where edits go now.
func (app *app) targetName() string {
	page := app.settingsPage
	return app.layers[max(0, page.target)].Name
}

// layerNames are the settings files' names, lowest first.
func (app *app) layerNames() []string {
	var names []string
	for _, layer := range app.layers {
		names = append(names, layer.Name)
	}
	return names
}

// chooseModalTarget picks where the edit goes; the page keeps it for the
// next.
func (app *app) chooseModalTarget(target int) {
	app.settingsPage.target = target
	app.settingModal.restoreTarget = -1 // picked: kept
	if modal := app.settingModal; modal.types != nil {
		// Each file holds its own patterns: the rows become the new
		// target's, and what was changed but not saved goes.
		types, err := app.readFileTypes()
		if err != nil {
			app.setModalStatus(err.Error())
		} else {
			modal.types.types = types
			app.buildFileTypes()
		}
	}
	if modal := app.settingModal; modal.people != nil {
		app.buildPeople() // what saving there does differs
	}
	app.refreshModal()
}

// setModalStatus says something in the modal's status line.
func (app *app) setModalStatus(status string) {
	modal := app.settingModal
	modal.status.Label = status
	modal.panel.RequestRelayout()
}

// chooseModalValue picks one of a setting's choices.
func (app *app) chooseModalValue(choice string) {
	app.settingModal.chosen = choice
	app.refreshModal()
}

// refreshModal shows the target and choice picked. The buttons keep their
// names, so they keep their size: the target picked says where Save goes.
func (app *app) refreshModal() {
	modal := app.settingModal
	page := app.settingsPage
	for index, button := range modal.targets {
		button.SetImage(app.kit.ChoiceImage(index == page.target))
	}
	for index, button := range modal.buttons {
		button.SetImage(app.kit.ChoiceImage(modal.choices[index] == modal.chosen))
	}
}

// updateSettingModal runs instead of the window's update while the modal
// is open: Escape or a click outside it cancels, ← → move through the
// choices, Enter saves a choice, and the rest is the modal's own.
func (app *app) updateSettingModal() {
	modal := app.settingModal
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		app.closeSettingModal()
		return
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if !cursor.In(modal.panel.GetWidget().Rect) {
			app.closeSettingModal()
			return
		}
	}
	if modal.choices != nil {
		at := slices.Index(modal.choices, modal.chosen)
		switch {
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowRight):
			app.chooseModalValue(modal.choices[(at+1)%len(modal.choices)])
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft):
			app.chooseModalValue(modal.choices[(at-1+len(modal.choices))%len(modal.choices)])
		case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
			app.saveSettingModal()
			return
		}
	}
	if modal.people != nil && (inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)) {
		app.saveSettingModal()
		return
	}
	if modal.focusPending {
		modal.box.Focus(true)
		modal.focusPending = false
	}
	modal.ui.Update()
}

// drawSettingModal draws the modal over the window.
func (app *app) drawSettingModal(screen *ebiten.Image) {
	if app.settingModal != nil {
		app.settingModal.ui.Draw(screen)
	}
}

// modalValue is the value picked or typed.
func (modal *settingModal) value() string {
	if modal.types != nil {
		text, _ := modal.types.types.text() // a map of strings always encodes
		return text
	}
	if modal.people != nil {
		text, _ := modal.people.list.text()
		return text
	}
	if modal.choices != nil {
		return modal.chosen
	}
	return modal.box.GetText()
}

// saveSettingModal saves the value where edits go and closes the modal;
// refused, it stays open with the reason.
func (app *app) saveSettingModal() {
	modal := app.settingModal
	if modal == nil {
		return
	}
	var notice string
	var ok bool
	switch {
	case modal.types != nil && len(modal.types.types.own) == 0:
		notice, ok = app.removeFileTypes()
	case modal.people != nil && len(modal.people.list.people) == 0:
		notice, ok = app.removePeople()
	default:
		notice, ok = app.writeSetting(modal.key, modal.value())
	}
	if !ok {
		app.setModalStatus(notice)
		return
	}
	app.closeSettingModal()
	app.setPageText(app.settingsPage.notice, notice)
}

// removeFromModal takes the setting out of where edits go and closes the
// modal; with nothing to remove it says so.
func (app *app) removeFromModal() {
	modal := app.settingModal
	if modal == nil {
		return
	}
	notice, ok := app.removeSetting(modal.key)
	if !ok {
		app.setModalStatus(notice)
		return
	}
	app.closeSettingModal()
	app.setPageText(app.settingsPage.notice, notice)
}

// writeSetting sets a setting where edits go and puts it to use when that
// file decides it. It says what came of it, or why it was refused, with
// ok false.
func (app *app) writeSetting(key string, text string) (string, bool) {
	page := app.settingsPage
	if err := config.Set(app.layers, page.target, key, text); err != nil {
		return err.Error(), false
	}
	// The files decide again: a value set on the command line for the
	// session would otherwise hide what was saved.
	delete(app.runSettings, key)
	return app.afterSettingEdit(key, "Saved "+key+" to "+app.targetName()), true
}

// removeSetting takes a setting out of where edits go, so the files under
// it, or the default, decide it again.
func (app *app) removeSetting(key string) (string, bool) {
	page := app.settingsPage
	if _, ok := page.read[page.target].Values[key]; !ok {
		return key + " isn't set in " + app.targetName(), false
	}
	if err := config.Remove(app.layers, page.target, key); err != nil {
		return err.Error(), false
	}
	delete(app.runSettings, key)
	return app.afterSettingEdit(key, "Removed "+key+" from "+app.targetName()), true
}

// afterSettingEdit reads the files again, puts the settings to use, shows
// the rows again, and says what was done and why it may not show: a file
// above decides the setting, or it is read only at start.
func (app *app) afterSettingEdit(key string, done string) string {
	page := app.settingsPage
	app.readSettingsFiles()
	if err := app.reloadSettings(); err != nil {
		return done + ", but the settings don't load: " + err.Error()
	}
	page.list.SetEntries(page.shown) // labels again
	app.selectSetting(page.selected)
	value, _ := app.settings.Get(key)
	notice := done + " · now " + shownValue(value)
	if source := app.settingSource(key); source != app.targetName() && !strings.HasPrefix(done, "Removed") {
		notice += " · " + source + " still decides it"
	}
	if fixedSettings[key] != "" {
		notice += " · takes effect on the next start"
	}
	return notice
}
