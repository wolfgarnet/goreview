package main

import (
	"fmt"
	stdimage "image"
	"os"
	"path/filepath"
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/palette"
	"github.com/wolfgarnet/goreview/textedit/editor"
)

// settingsPage shows every setting as it applies to the repository under
// review, in place of the code: its value, where that comes from, and
// what each file sets. The files are read again each time it opens.
type settingsPage struct {
	page   *widget.Container
	title  *widget.Text
	files  *widget.Text
	input  *widget.TextInput
	list   *widget.List
	detail *widget.Text
	// targets choose where edits go: one per file, then this run, in the
	// row targetRow, made when the page first opens.
	targets   []*widget.Button
	targetRow *widget.Container
	face      *text.Face
	set       *widget.Button
	remove    *widget.Button
	// notice says what the last edit did, or why it was refused.
	notice *widget.Text
	// block edits a list or map as YAML, in blockRow, added under the page
	// only while one is edited.
	block    *editor.Editor
	blockRow *widget.Container
	// blockFocus focuses the block on the next update; blockRemove takes
	// its row out then, as it closes from inside its own Enter.
	blockFocus  bool
	blockRemove bool
	open        bool
	// focusPending focuses the filter on the next update.
	focusPending bool
	// following is set while the selection is moved by a key.
	following bool

	// read are the layers' files as read when the page opened, in the
	// order of app.layers.
	read     []config.LayerValues
	shown    []any
	selected int
	// target is where edits go: an index of app.layers, or len(app.layers)
	// for this run.
	target int
	// editing is the setting whose value is being typed, nil for none.
	editing *pageEdit
}

// settingRow is a setting as an entry of the page's list.
type settingRow struct {
	key string
}

// valueWidth is how many columns the value in force takes in a row.
const valueWidth = 24

func (app *app) newSettingsPage(face *text.Face) {
	theme := codeview.DarkTheme
	scale := app.scale
	page := &settingsPage{face: face}
	app.settingsPage = page

	padding := &widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}
	page.title = widget.NewText(widget.TextOpts.Text("", face, theme.Text), widget.TextOpts.Padding(padding))
	page.files = widget.NewText(widget.TextOpts.Text("", face, theme.Dim), widget.TextOpts.Padding(padding))
	page.detail = widget.NewText(widget.TextOpts.Text("", face, theme.Dim), widget.TextOpts.Padding(padding))
	background := image.NewNineSliceColor(theme.Background)
	page.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{Idle: background, Disabled: background}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder(filterPlaceholder),
		widget.TextInputOpts.SubmitOnEnter(true),
		widget.TextInputOpts.AllowDuplicateSubmit(true),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			if page.editing == nil {
				app.filterSettings(args.InputText)
			}
		}),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			app.submitSetting()
		}),
	)
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(4 * scale)}),
		)),
	)
	row.AddChild(page.input)
	page.list = app.newList(face, 0,
		func(entry any) string { return app.settingLabel(entry.(*settingRow).key) },
		func(entry any) {
			if page.following {
				return
			}
			for index, shown := range page.shown {
				if shown == entry {
					page.selected = index
				}
			}
			app.showSettingDetail()
		},
	)
	page.targetRow = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(4*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(2 * scale), Bottom: int(6 * scale)}),
	)))
	page.set = app.newButton(face, "Set", app.submitSetting)
	page.remove = app.newButton(face, "Remove", app.removeSetting)
	page.notice = widget.NewText(
		widget.TextOpts.Text("", face, theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(6 * scale), Top: int(3 * scale)}),
	)
	actions := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(int(4*scale)),
		widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(10 * scale), Bottom: int(8 * scale)}),
	)))
	actions.AddChild(page.set, page.remove, page.notice)
	page.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			// Title, files, where edits go, filter, the list, the selected
			// setting, what to do with it.
			// The YAML box goes last while a list or map is edited.
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, false, false, true, false, false, false}),
		)),
	)
	page.page.AddChild(page.title, page.files, page.targetRow, row, page.list, page.detail, actions)

	options := app.editorOptions(face, "[]", func(string) { app.saveSettingEdit() })
	options.MaxLines = blockLines
	options.Intercept = func(key ebiten.Key, shift bool, control bool) bool {
		if key != ebiten.KeyTab {
			return false
		}
		page.block.Text().Type("  ") // YAML indents with spaces
		return true
	}
	page.block = editor.New(options)
	page.blockRow = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(8 * scale)}),
		)),
	)
	page.blockRow.AddChild(page.block)
}

// openSettingsPage shows the page in place of the code, the files read
// again, or with it open puts the keys back in the filter.
func (app *app) openSettingsPage() {
	page := app.settingsPage
	page.focusPending = true
	if page.open {
		return
	}
	if page.targets == nil {
		app.makeTargets()
	}
	app.readSettingsFiles()
	page.title.Label = "Settings"
	if root := app.settingsRoot(); root != "" {
		page.title.Label += " for " + homeShort(root)
	}
	page.notice.Label = ""
	app.middle.RemoveChild(app.view)
	app.middle.AddChild(page.page)
	page.open = true
	app.filterSettings(page.input.GetText())
}

// closeSettingsPage brings the code back.
func (app *app) closeSettingsPage() {
	page := app.settingsPage
	if page == nil || !page.open {
		return
	}
	if page.editing != nil {
		app.stopSettingEdit()
	}
	page.input.Focus(false)
	app.middle.RemoveChild(page.page)
	app.middle.AddChild(app.view)
	page.open = false
}

func (app *app) settingsPageOpen() bool {
	return app.settingsPage != nil && app.settingsPage.open
}

// toggleSettingsPage is Ctrl+,.
func (app *app) toggleSettingsPage() {
	if app.settingsPageOpen() {
		app.closeSettingsPage()
		return
	}
	app.openSettingsPage()
}

// settingsKeyPressed is Ctrl+,: matched by physical key, since Ctrl turns
// off typed characters.
func settingsKeyPressed() bool {
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	return control && inpututil.IsKeyJustPressed(ebiten.KeyComma)
}

// updateSettingsPage runs before the UI each tick: it focuses the filter,
// moves the selection on Up and Down, and wraps the detail to the page.
func (app *app) updateSettingsPage() {
	if !app.settingsPageOpen() {
		return
	}
	page := app.settingsPage
	if page.blockRemove {
		page.page.RemoveChild(page.blockRow)
		page.blockRemove = false
	}
	if page.blockFocus {
		page.block.Focus(true)
		page.blockFocus = false
	}
	if page.focusPending {
		page.input.Focus(true)
		page.input.SelectAll()
		page.focusPending = false
	}
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	switch {
	case page.editing != nil && inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
		app.cycleChoice(1)
	case page.editing != nil && inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
		app.cycleChoice(-1)
	case page.editing != nil:
	case control && inpututil.IsKeyJustPressed(ebiten.KeyDelete):
		app.removeSetting()
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
		app.selectSetting(page.selected + 1)
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
		app.selectSetting(page.selected - 1)
	}
	width := float64(page.page.GetWidget().Rect.Dx()) - 24*app.scale
	if width > 0 && page.detail.MaxWidth != width {
		page.detail.MaxWidth = width
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if cursor.In(page.input.GetWidget().Rect) {
			page.input.Focus(true)
		}
	}
}

// filterSettings shows the settings whose keys match the filter, in their
// order, so sections stay together; the first is selected.
func (app *app) filterSettings(filter string) {
	page := app.settingsPage
	if !page.open {
		return
	}
	page.shown = nil
	for _, key := range config.Keys() {
		if _, _, ok := palette.Match(filter, key); ok {
			page.shown = append(page.shown, &settingRow{key: key})
		}
	}
	page.list.SetEntries(page.shown)
	page.selected = 0
	app.selectSetting(0)
	if len(page.shown) == 0 {
		page.detail.Label = "No setting matches"
	}
}

// selectSetting moves the selection, kept within the list.
func (app *app) selectSetting(index int) {
	page := app.settingsPage
	if len(page.shown) == 0 || page.editing != nil {
		return
	}
	page.selected = max(0, min(index, len(page.shown)-1))
	page.following = true
	page.list.SetSelectedEntry(page.shown[page.selected])
	page.following = false
	app.showSettingDetail()
}

// settingSource is where a setting's value in force comes from: this run,
// the last file that sets it, or the default.
func (app *app) settingSource(key string) string {
	if _, ok := app.runSettings[key]; ok {
		return "this run"
	}
	page := app.settingsPage
	for index := len(page.read) - 1; index >= 0; index-- {
		if _, ok := page.read[index].Values[key]; ok {
			return app.layers[index].Name
		}
	}
	return "default"
}

// overridden are the values under the one in force: those the files below
// its source set, then the default, as "user: 8".
func (app *app) overridden(key string) []string {
	source := app.settingSource(key)
	if source == "default" {
		return nil
	}
	page := app.settingsPage
	var values []string
	for index := len(page.read) - 1; index >= 0; index-- {
		if app.layers[index].Name == source {
			continue
		}
		if value, ok := page.read[index].Values[key]; ok && (source == "this run" || app.layerIndex(source) > index) {
			values = append(values, app.layers[index].Name+": "+shownValue(value))
		}
	}
	initial, _ := config.Default().Get(key)
	return append(values, "default: "+shownValue(initial))
}

func (app *app) layerIndex(name string) int {
	for index, layer := range app.layers {
		if layer.Name == name {
			return index
		}
	}
	return -1
}

// settingLabel is a setting's row: key, value in force, its source, and
// the values it overrides.
func (app *app) settingLabel(key string) string {
	keyWidth := 0
	for _, each := range config.Keys() {
		keyWidth = max(keyWidth, len(each))
	}
	value, _ := app.settings.Get(key)
	label := fmt.Sprintf("%-*s  %-*s  %-10s", keyWidth, key, valueWidth, cutValue(value, valueWidth), app.settingSource(key))
	if below := app.overridden(key); len(below) > 0 {
		label += "  (" + strings.Join(below, ", ") + ")"
	}
	return strings.TrimRight(label, " ")
}

// cutValue is a value in at most width columns, "" written as "".
func cutValue(value string, width int) string {
	value = shownValue(value)
	if runes := []rune(value); len(runes) > width {
		return string(runes[:width-1]) + "…"
	}
	return value
}

// showSettingDetail shows the selected setting under the list: its
// comment, its value whole, and what each file sets.
func (app *app) showSettingDetail() {
	page := app.settingsPage
	if page.selected < 0 || page.selected >= len(page.shown) {
		return
	}
	key := page.shown[page.selected].(*settingRow).key
	value, _ := app.settings.Get(key)
	lines := []string{key + " — " + settingComment(key), "In force: " + shownValue(value) + ", from " + app.settingSource(key)}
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
	lines = append(lines, strings.Join(sets, " · "))
	if fixed := fixedSettings[key]; fixed != "" {
		lines = append(lines, "Note: "+fixed)
	}
	page.detail.Label = strings.Join(lines, "\n")
}

// settingsFiles lists the files, what they are, and whether each is there.
func (app *app) settingsFiles() string {
	page := app.settingsPage
	nameWidth := 0
	for _, layer := range app.layers {
		nameWidth = max(nameWidth, len(layer.Name))
	}
	var lines []string
	for index, layer := range app.layers {
		read := page.read[index]
		var state string
		switch {
		case read.Err != nil:
			state = strings.Join(strings.Fields(read.Err.Error()), " ") // one line per file
		case read.File == "":
			state = homeShort(layer.Base) + ".yaml (none)"
		default:
			state = fmt.Sprintf("%s (%d set)", homeShort(read.File), len(read.Values))
		}
		lines = append(lines, fmt.Sprintf("%-*s  %s", nameWidth, layer.Name, state))
	}
	return strings.Join(lines, "\n")
}

// settingsRoot is the folder of the repository's shared settings file.
func (app *app) settingsRoot() string {
	if index := app.layerIndex("repository"); index >= 0 {
		return filepath.Dir(app.layers[index].Base)
	}
	return ""
}

// homeShort writes a path under the home folder from ~.
func homeShort(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + path[len(home):]
	}
	return path
}
