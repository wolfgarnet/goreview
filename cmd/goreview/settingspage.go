package main

import (
	"fmt"
	stdimage "image"
	"os"
	"path/filepath"
	"strings"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/coreframe/palette"
)

// settingsPage shows every setting as it applies to the repository under
// review, in a modal over the window: its value, where that comes from,
// and what each file sets. A click or Enter on a setting edits it in a
// second modal over it. The files are read again each time it opens.
type settingsPage struct {
	ui     *ebitenui.UI
	page   *widget.Container
	title  *widget.Text
	files  *widget.Text
	input  *widget.TextInput
	list   *widget.List
	detail *widget.Text
	// notice says what the last edit did.
	notice *widget.Text
	face   *text.Face
	open   bool
	// focusPending focuses the filter on the next update.
	focusPending bool
	// following is set while the selection is moved by a key.
	following bool
	// pressed is the row a click started on, nil for none.
	pressed any

	// read are the layers' files as read last, in the order of app.layers.
	read     []config.LayerValues
	shown    []any
	selected int
	// target is where edits go, an index of app.layers; -1 until the page
	// first opens and picks the private file. The modal starts at it and leaves it where it was last set.
	target int
}

// settingRow is a setting as an entry of the page's list.
type settingRow struct {
	key string
}

// valueWidth is how many columns the value in force takes in a row.
const valueWidth = 24

// filterPlaceholder is the filter's hint.
const filterPlaceholder = "Filter settings — ↑ ↓ move, Enter or a click edits, Escape closes"

func (app *app) newSettingsPage(face *text.Face) {
	theme := app.theme
	scale := app.scale
	page := &settingsPage{face: face, target: -1}
	app.settingsPage = page

	padding := &widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}
	page.title = widget.NewText(widget.TextOpts.Text("", face, theme.Text), widget.TextOpts.Padding(padding))
	page.files = widget.NewText(widget.TextOpts.Text("", face, theme.Dim), widget.TextOpts.Padding(padding))
	page.detail = widget.NewText(widget.TextOpts.Text("", face, theme.Dim), widget.TextOpts.Padding(padding))
	page.notice = widget.NewText(widget.TextOpts.Text("", face, theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Bottom: int(8 * scale)}))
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
			app.filterSettings(args.InputText)
		}),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			if key := app.selectedSetting(); key != "" {
				app.editPageSetting(key)
			}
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
	page.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			// Title, files, filter, the list, the selected setting, the
			// last edit.
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, false, true, false, false}),
		)),
	)
	page.page.AddChild(page.title, page.files, row, page.list, page.detail, page.notice)
	page.ui = app.newWindowModal(page.page)
}

// openSettingsPage shows the page over the window, the files read again,
// or with it open puts the keys back in the filter.
func (app *app) openSettingsPage() {
	page := app.settingsPage
	page.focusPending = true
	if page.open {
		return
	}
	if page.target < 0 {
		page.target = max(0, app.layerIndex("private"))
	}
	app.readSettingsFiles()
	page.title.Label = "Settings"
	if root := app.settingsRoot(); root != "" {
		page.title.Label += " for " + homeShort(root)
	}
	app.setPageText(page.notice, "")
	page.open = true
	app.filterSettings(page.input.GetText())
}

// closeSettingsPage brings the window back.
func (app *app) closeSettingsPage() {
	page := app.settingsPage
	if page == nil || !page.open {
		return
	}
	app.closeSettingModal()
	page.input.Focus(false)
	page.open = false
}

// editPageSetting edits a setting from the page: themes in the theme editor,
// the rest in the modal.
func (app *app) editPageSetting(key string) {
	if key == "themes" && app.layerIndex("user") >= 0 {
		app.openThemeEditor()
		return
	}
	app.openSettingModal(key)
}

func (app *app) settingsPageOpen() bool {
	return app.settingsPage != nil && app.settingsPage.open
}

// settingsKeyPressed is Ctrl+,.
func settingsKeyPressed() bool {
	return controlKeyPressed(ebiten.KeyComma)
}

// controlKeyPressed is Control (or Command) with key, just pressed. Matched
// by physical key, since Control turns off typed characters.
func controlKeyPressed(key ebiten.Key) bool {
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	return control && inpututil.IsKeyJustPressed(key)
}

// setPageText changes a text of the page and has the page laid out again:
// a container lays out only when asked, so a description grown by a line
// would otherwise run into the row under it.
func (app *app) setPageText(widget *widget.Text, label string) {
	if widget.Label == label {
		return
	}
	widget.Label = label
	app.settingsPage.page.RequestRelayout()
}

// updateSettingsPage runs instead of the window's update while the page is
// open: Escape, Ctrl+, or a click outside closes it; it focuses the
// filter, moves the selection on Up and Down, edits a setting clicked
// (pressed and released on it), and wraps the texts to the page.
func (app *app) updateSettingsPage() {
	page := app.settingsPage
	cursor := stdimage.Pt(ebiten.CursorPosition())
	outside := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !cursor.In(page.page.GetWidget().Rect)
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || settingsKeyPressed() || outside {
		app.closeSettingsPage()
		return
	}
	if page.focusPending {
		page.input.Focus(true)
		page.input.SelectAll()
		page.focusPending = false
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
		app.selectSetting(page.selected + 1)
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
		app.selectSetting(page.selected - 1)
	}
	width := float64(page.page.GetWidget().Rect.Dx()) - 24*app.scale
	if width > 0 && page.detail.MaxWidth != width {
		page.detail.MaxWidth, page.notice.MaxWidth = width, width
		page.page.RequestRelayout()
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		page.pressed, _ = page.list.EntryAt(cursor.X, cursor.Y)
		if cursor.In(page.input.GetWidget().Rect) {
			page.input.Focus(true)
		}
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) && page.pressed != nil {
		released, _ := page.list.EntryAt(cursor.X, cursor.Y)
		if released == page.pressed {
			app.editPageSetting(released.(*settingRow).key)
		}
		page.pressed = nil
	}
	if app.settingModalOpen() || app.themeEditorOpen() {
		return // a click opened the editor: it takes the keys from now
	}
	page.ui.Update()
}

func (app *app) drawSettingsPage(screen *ebiten.Image) {
	if app.settingsPageOpen() {
		app.settingsPage.ui.Draw(screen)
	}
}

// readSettingsFiles reads every settings file again, for the page.
func (app *app) readSettingsFiles() {
	page := app.settingsPage
	page.read = nil
	for _, layer := range app.layers {
		page.read = append(page.read, layer.Read())
	}
	app.setPageText(page.files, app.settingsFiles())
}

// selectedSetting is the key of the setting selected, "" for none.
func (app *app) selectedSetting() string {
	page := app.settingsPage
	if page.selected < 0 || page.selected >= len(page.shown) {
		return ""
	}
	return page.shown[page.selected].(*settingRow).key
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
		app.setPageText(page.detail, "No setting matches")
	}
}

// selectSetting moves the selection, kept within the list.
func (app *app) selectSetting(index int) {
	page := app.settingsPage
	if len(page.shown) == 0 {
		return
	}
	page.selected = max(0, min(index, len(page.shown)-1))
	page.following = true
	page.list.SetSelectedEntry(page.shown[page.selected])
	page.following = false
	app.showSettingDetail()
}

// settingSource is where a setting's value in force comes from: this run,
// the last file that sets it, or the default. The files are read by the
// settings page; before it opens, "default".
func (app *app) settingSource(key string) string {
	if _, ok := app.runSettings[key]; ok {
		return "this run"
	}
	page := app.settingsPage
	if page == nil {
		return "default"
	}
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
	app.setPageText(page.detail, strings.Join(lines, "\n"))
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
