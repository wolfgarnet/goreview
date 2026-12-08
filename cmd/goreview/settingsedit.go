package main

import (
	"image/color"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
)

// thisRun is the target of edits that last until goreview exits.
const thisRun = "this run"

// filterPlaceholder is the box's hint; while a value is edited the notice
// under the list says what the keys do.
const filterPlaceholder = "Filter settings — ↑ ↓ move, Enter edits, Ctrl+Delete removes, Escape closes"

// blockLines is how high the YAML box grows before it scrolls.
const blockLines = 12

// pageEdit is a setting's value being typed on the settings page.
type pageEdit struct {
	key string
	// filter is what the box held before, to go back to.
	filter string
	// block says it is a list or map, typed as YAML in the block.
	block bool
}

// toggleImage is a button's look as one of a set: brighter when chosen.
func toggleImage(active bool) *widget.ButtonImage {
	if active {
		return &widget.ButtonImage{
			Idle:    image.NewNineSliceColor(color.NRGBA{0x48, 0x50, 0x5a, 0xff}),
			Hover:   image.NewNineSliceColor(color.NRGBA{0x52, 0x5a, 0x64, 0xff}),
			Pressed: image.NewNineSliceColor(color.NRGBA{0x5a, 0x62, 0x6c, 0xff}),
		}
	}
	return &widget.ButtonImage{
		Idle:    image.NewNineSliceColor(color.NRGBA{0x30, 0x36, 0x3d, 0xff}),
		Hover:   image.NewNineSliceColor(color.NRGBA{0x3d, 0x44, 0x4d, 0xff}),
		Pressed: image.NewNineSliceColor(color.NRGBA{0x48, 0x50, 0x5a, 0xff}),
	}
}

// layerNames are the settings files' names, lowest first.
func (app *app) layerNames() []string {
	var names []string
	for _, layer := range app.layers {
		names = append(names, layer.Name)
	}
	return names
}

// targetName is where edits go now.
func (app *app) targetName() string {
	page := app.settingsPage
	if page.target >= len(app.layers) {
		return thisRun
	}
	return app.layers[page.target].Name
}

// makeTargets makes the buttons choosing where edits go, once the files
// are known, the private file chosen.
func (app *app) makeTargets() {
	page := app.settingsPage
	theme := codeview.DarkTheme
	scale := app.scale
	page.targetRow.AddChild(widget.NewText(
		widget.TextOpts.Text("Edits go to", page.face, theme.Dim),
		widget.TextOpts.Padding(&widget.Insets{Top: int(3 * scale), Right: int(4 * scale)}),
	))
	for index, name := range append(app.layerNames(), thisRun) {
		chosen := index
		button := app.newButton(page.face, name, func() { app.chooseTarget(chosen) })
		page.targets = append(page.targets, button)
		page.targetRow.AddChild(button)
	}
	page.target = max(0, app.layerIndex("private"))
	app.refreshTargets()
}

// chooseTarget picks where edits go.
func (app *app) chooseTarget(target int) {
	app.settingsPage.target = target
	app.refreshTargets()
	app.settingsPage.focusPending = true
}

// refreshTargets shows the target chosen and names it on the buttons.
func (app *app) refreshTargets() {
	page := app.settingsPage
	for index, button := range page.targets {
		button.SetImage(toggleImage(index == page.target))
	}
	if page.target >= len(app.layers) {
		page.set.SetText("Set for this run")
		page.remove.SetText("Remove from this run")
		return
	}
	page.set.SetText("Set in " + app.targetName())
	page.remove.SetText("Remove from " + app.targetName())
}

// readSettingsFiles reads every settings file again, for the page.
func (app *app) readSettingsFiles() {
	page := app.settingsPage
	page.read = nil
	for _, layer := range app.layers {
		page.read = append(page.read, layer.Read())
	}
	page.files.Label = app.settingsFiles()
}

// selectedSetting is the key of the setting selected, "" for none.
func (app *app) selectedSetting() string {
	page := app.settingsPage
	if page.selected < 0 || page.selected >= len(page.shown) {
		return ""
	}
	return page.shown[page.selected].(*settingRow).key
}

// submitSetting is Enter: it saves the value typed, or starts editing the
// setting selected. A switch flips at once.
func (app *app) submitSetting() {
	page := app.settingsPage
	if page.editing != nil {
		app.saveSettingEdit()
		return
	}
	key := app.selectedSetting()
	if key == "" {
		return
	}
	kind, _ := app.settings.Kind(key)
	switch {
	case kind == "list" || kind == "map":
		app.startBlockEdit(key)
	case page.target >= len(app.layers) && fixedSettings[key] != "":
		page.notice.Label = key + " can't change while goreview runs: " + fixedSettings[key]
	case kind == "bool":
		current, _ := app.settings.Get(key)
		app.writeSetting(key, map[bool]string{true: "false", false: "true"}[current == "true"])
	default:
		app.startSettingEdit(key)
	}
}

// startSettingEdit puts a setting's value in the box to edit: its value in
// the target file when it sets it, else the value in force.
func (app *app) startSettingEdit(key string) {
	page := app.settingsPage
	value, _ := app.settings.Get(key)
	if page.target < len(page.read) {
		if set, ok := page.read[page.target].Values[key]; ok {
			value = set
		}
	}
	page.editing = &pageEdit{key: key, filter: page.input.GetText()}
	page.input.SetText(value)
	page.focusPending = true
	hint := "Enter saves, Escape cancels"
	if choices, ok := settingChoices[key]; ok {
		hint = "↑ ↓ " + strings.Join(quoteEmpty(choices), ", ") + " · " + hint
	}
	where := "in " + app.targetName()
	if page.target >= len(app.layers) {
		where = "for this run"
	}
	page.notice.Label = "Editing " + key + " " + where + " · " + hint
}

// startBlockEdit puts a list or map in the YAML box under the page: as the
// target file sets it, else as in force.
func (app *app) startBlockEdit(key string) {
	page := app.settingsPage
	shown := app.settings
	if page.target < len(page.read) {
		if set, ok := page.read[page.target].Values[key]; ok {
			if fromFile, err := config.Default().With(key, set); err == nil {
				shown = fromFile
			}
		}
	}
	block, err := shown.Block(key)
	if err != nil {
		page.notice.Label = err.Error()
		return
	}
	page.editing = &pageEdit{key: key, filter: page.input.GetText(), block: true}
	page.block.SetText(block)
	if page.blockRemove {
		page.blockRemove = false // still there: keep it
	} else {
		page.page.AddChild(page.blockRow)
	}
	page.input.Focus(false)
	page.blockFocus = true
	where := "in " + app.targetName()
	if page.target >= len(app.layers) {
		where = "for this run"
	}
	page.notice.Label = "Editing " + key + " " + where + " as YAML below · Enter saves, Shift+Enter adds a line, Escape cancels"
}

// quoteEmpty writes "" for an empty choice.
func quoteEmpty(choices []string) []string {
	var shown []string
	for _, choice := range choices {
		shown = append(shown, shownValue(choice))
	}
	return shown
}

// cycleChoice is Up and Down while a setting with choices is edited.
func (app *app) cycleChoice(direction int) {
	page := app.settingsPage
	choices, ok := settingChoices[page.editing.key]
	if !ok || len(choices) == 0 {
		return
	}
	at := slices.Index(choices, page.input.GetText())
	at = ((at+direction)%len(choices) + len(choices)) % len(choices)
	page.input.SetText(choices[at])
}

// saveSettingEdit writes the value typed. A value refused keeps the box
// open to fix it.
func (app *app) saveSettingEdit() {
	page := app.settingsPage
	if page.editing == nil {
		return
	}
	value := page.input.GetText()
	if page.editing.block {
		value = page.block.GetText()
	}
	if app.writeSetting(page.editing.key, value) {
		app.stopSettingEdit()
	}
}

// stopSettingEdit puts the filter back in the box, the setting still
// selected.
func (app *app) stopSettingEdit() {
	page := app.settingsPage
	key := page.editing.key
	filter := page.editing.filter
	if page.editing.block {
		page.block.Focus(false)
		page.blockRemove = true
		page.focusPending = true
	}
	page.editing = nil
	page.input.SetText(filter)
	app.filterSettings(filter)
	if index := slices.IndexFunc(page.shown, func(entry any) bool { return entry.(*settingRow).key == key }); index >= 0 {
		app.selectSetting(index)
	}
}

// writeSetting sets a setting where edits go, puts it to use, and says
// what came of it; false when it was refused.
func (app *app) writeSetting(key string, text string) bool {
	page := app.settingsPage
	if page.target >= len(app.layers) {
		if _, err := app.settings.With(key, text); err != nil {
			page.notice.Label = err.Error()
			return false
		}
		app.applySetting(key, text)
		app.afterSettingEdit(key, "Set "+key+" for this run")
		return true
	}
	if err := config.Set(app.layers, page.target, key, text); err != nil {
		page.notice.Label = err.Error()
		return false
	}
	app.afterSettingEdit(key, "Saved "+key+" in "+app.targetName())
	return true
}

// removeSetting takes the setting selected out of where edits go, so the
// files under it, or the default, decide it again.
func (app *app) removeSetting() {
	page := app.settingsPage
	key := app.selectedSetting()
	if key == "" {
		return
	}
	if page.target >= len(app.layers) {
		if _, ok := app.runSettings[key]; !ok {
			page.notice.Label = key + " isn't set for this run"
			return
		}
		delete(app.runSettings, key)
		app.afterSettingEdit(key, "Removed "+key+" from this run")
		return
	}
	if _, ok := page.read[page.target].Values[key]; !ok {
		page.notice.Label = key + " isn't set in " + app.targetName()
		return
	}
	if err := config.Remove(app.layers, page.target, key); err != nil {
		page.notice.Label = err.Error()
		return
	}
	app.afterSettingEdit(key, "Removed "+key+" from "+app.targetName())
}

// afterSettingEdit reads the files again, puts the settings to use, and
// says what was done, and why it may not show: a file above decides the
// setting, or it is read only at start.
func (app *app) afterSettingEdit(key string, done string) {
	page := app.settingsPage
	app.readSettingsFiles()
	if err := app.reloadSettings(); err != nil {
		page.notice.Label = done + ", but the settings don't load: " + err.Error()
		return
	}
	value, _ := app.settings.Get(key)
	notice := done + " · now " + shownValue(value)
	source := app.settingSource(key)
	if source != app.targetName() && !strings.HasPrefix(done, "Removed") {
		notice += " · " + source + " still decides it"
	}
	if fixedSettings[key] != "" && page.target < len(app.layers) {
		notice += " · takes effect on the next start"
	}
	page.notice.Label = notice
	page.list.SetEntries(page.shown) // labels again
	app.selectSetting(page.selected)
}
