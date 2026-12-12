package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/keys"
	"github.com/wolfgarnet/goreview/coreframe/palette"
	"github.com/wolfgarnet/goreview/coreframe/textedit/editor"
	"github.com/wolfgarnet/goreview/store"
)

// Sizes of the command line.
const (
	// sectionCap is how many entries a section shows while others show
	// too; "… N more" opens the rest.
	sectionCap = 8
	// commandRows is how many rows the list shows before it scrolls.
	commandRows = 14
)

// Section headings, in the order sections show.
const (
	sectionGoTo     = "Go to"
	sectionRecent   = "Recent"
	sectionActions  = "Actions"
	sectionFiles    = "Files"
	sectionSymbols  = "Symbols"
	sectionText     = "Text"
	sectionNotes    = "Notes"
	sectionThreads  = "Threads"
	sectionSettings = "Settings"
	sectionGroups   = "Groups"
)

// commandLine is the box Shift Shift opens over the code: a query on top,
// and under it everything that matches it, in sections.
type commandLine struct {
	open  bool
	input *editor.Editor
	// query is what entries were built for.
	query   string
	entries []*commandEntry
	// selected is the index in entries of the entry Enter runs; top is the
	// first row shown.
	selected int
	top      int
	// expanded is the section shown in full, "" for all in short.
	expanded string
	recent   []store.Recent
	// recentPath is where recent entries are saved; "" keeps them in memory.
	recentPath string
	tap        doubleShift
	tick       int
	// pressed is the row a left press began on, run if released there; -1
	// for none.
	pressed int
	search  commandSearch
	// editing is the setting being given a value, nil for none.
	editing *settingEdit
	// picking asks for one of a list instead of anything, nil for none.
	picking *commandPick
	// lastQuery is what was typed for the last entry run: the box opens
	// with it, selected, so Enter runs it again and typing replaces it.
	lastQuery string
}

// commandEntry is a row: a section heading, an entry, or "… N more".
type commandEntry struct {
	heading bool
	section string
	label   string
	hint    string
	// positions are the label's runes the query matched, drawn bright.
	positions []int
	run       func()
	recent    store.Recent
	// more is how many entries the "… more" row stands for.
	more int
	// fit is how the label is cut when too wide (fitEnd, …); prefix is the
	// runes fitMatch keeps.
	fit    int
	prefix int
	// detail shows under the list while the entry is selected.
	detail string
	// stay keeps the box open after running, the list built again.
	stay bool
	// clear empties the query when "… more" opens the section.
	clear bool
}

func (entry *commandEntry) selectable() bool { return !entry.heading }

// commandPick asks in the box for one of a list, as "Move to group…"
// asks for a group: a heading says what for, and entries gives the rows
// for what is typed. Escape closes the box.
type commandPick struct {
	heading string
	entries func(typed string) []*commandEntry
}

// openCommandPicker opens the box empty, to pick from a list.
func (app *app) openCommandPicker(pick *commandPick) {
	app.openCommandLine()
	line := app.commands
	line.picking = pick
	line.input.SetText("")
	app.buildCommands()
}

// newCommandLine makes the command line, reading recent entries from
// recentPath ("" for none).
func (app *app) newCommandLine(face *text.Face, recentPath string) {
	line := &commandLine{recentPath: recentPath, pressed: -1}
	if recentPath != "" {
		recent, err := store.ReadRecent(recentPath)
		if err != nil {
			app.notices.SetProblem(err.Error())
		}
		line.recent = recent
	}
	options := app.editorOptions(face, "Find an action, file, symbol, text, note, thread or setting; :40 goes to a line — Enter runs, Escape closes", func(string) { app.runCommand() })
	options.MaxLines, options.Intercept = 1, app.commandKey
	line.input = editor.New(options)
	app.commands = line
}

// openCommandLine opens the box empty, recent entries first.
func (app *app) openCommandLine() {
	line := app.commands
	line.open, line.expanded, line.pressed, line.editing, line.picking = true, "", -1, nil, nil
	line.input.SetText(line.lastQuery)
	line.input.Text().SelectAll()
	line.input.Focus(true)
	app.view.CloseMenu()
	line.query = "\x00" // not a query typed: the list is built afresh
	app.buildCommands()
	app.loadRepositoryFiles()
}

func (app *app) closeCommandLine() {
	line := app.commands
	line.open, line.picking = false, nil
	line.input.Focus(false)
	app.scheduleGrep("") // drops a search under way
}

// commandRecent is the recent entry for an action.
func commandRecent(action coreframe.Action) store.Recent {
	return store.Recent{Kind: "action", ID: action.Name}
}

// sortScored sorts a slice best first, by the score of each index, keeping
// the order of equals.
func sortScored[T any](items []T, score func(index int) int) {
	scores := make([]int, len(items))
	for index := range items {
		scores[index] = score(index)
	}
	order := make([]int, len(items))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(first int, second int) bool { return scores[order[first]] > scores[order[second]] })
	sorted := make([]T, len(items))
	for index, from := range order {
		sorted[index] = items[from]
	}
	copy(items, sorted)
}

// buildCommands fills the list for the query: recent entries that match,
// then actions, files and lines of text. With entries in more than one
// section each shows sectionCap and a "… more" row. The selection stays on
// the same entry when it is still listed, so results that arrive later
// don't move it.
func (app *app) buildCommands() {
	line := app.commands
	query := line.input.GetText()
	var kept *commandEntry
	if line.query == query && line.selected >= 0 && line.selected < len(line.entries) {
		kept = line.entries[line.selected]
	}
	if query != line.query && line.editing == nil && line.picking == nil {
		app.scheduleGrep(query)
	}
	line.query = query
	if line.picking != nil {
		line.entries = append([]*commandEntry{{heading: true, label: line.picking.heading}}, line.picking.entries(query)...)
		line.selected, line.top = -1, 0
		line.move(1)
		return
	}
	if line.editing != nil {
		line.entries = app.editEntries()
		line.selected, line.top = -1, 0
		line.move(1)
		return
	}

	actions := app.actions()
	byRecent := map[store.Recent]coreframe.Action{}
	for _, action := range actions {
		byRecent[commandRecent(action)] = action
	}
	actionEntry := func(section string, action coreframe.Action) (*commandEntry, int, bool) {
		score, positions, ok := palette.Match(query, action.Name)
		return &commandEntry{section: section, label: action.Name, hint: action.Key, positions: positions, run: action.Run, recent: commandRecent(action)}, score, ok
	}

	var recent []*commandEntry
	inRecent := map[store.Recent]bool{}
	for _, remembered := range line.recent {
		var entry *commandEntry
		if action, ok := byRecent[remembered]; ok {
			found, _, matches := actionEntry(sectionRecent, action)
			if !matches {
				continue
			}
			entry = found
		} else {
			found, ok := app.recentEntry(remembered)
			if !ok {
				continue // not possible now, or gone: left out, not forgotten
			}
			_, positions, matches := palette.Match(query, found.label)
			if !matches {
				continue
			}
			if query != "" {
				found.positions = positions
			}
			entry = found
		}
		recent = append(recent, entry)
		inRecent[remembered] = true
	}

	type scored struct {
		entry *commandEntry
		score int
	}
	var found []scored
	for _, action := range actions {
		if inRecent[commandRecent(action)] {
			continue
		}
		if entry, score, ok := actionEntry(sectionActions, action); ok {
			found = append(found, scored{entry, score})
		}
	}
	if query != "" {
		sortScored(found, func(index int) int { return found[index].score })
	}
	var listed []*commandEntry
	for _, one := range found {
		listed = append(listed, one.entry)
	}
	var files []*commandEntry
	if query != "" {
		files = app.fileEntries(query, inRecent)
	}

	sections := []struct {
		name    string
		entries []*commandEntry
	}{
		{sectionGoTo, app.goToEntries(query)},
		{sectionRecent, recent},
		{sectionActions, listed},
		{sectionFiles, files},
		{sectionSymbols, app.symbolEntries(query, inRecent)},
		{sectionText, app.textEntries(query, inRecent)},
		{sectionNotes, app.noteEntries(query)},
		{sectionThreads, app.threadEntries(query)},
		{sectionSettings, app.settingEntries(query)},
	}
	shown := 0
	for _, section := range sections {
		if len(section.entries) > 0 {
			shown++
		}
	}
	line.entries = nil
	for _, section := range sections {
		entries := section.entries
		if len(entries) == 0 || line.expanded != "" && line.expanded != section.name {
			continue
		}
		line.entries = append(line.entries, &commandEntry{heading: true, section: section.name, label: section.name})
		if shown > 1 && line.expanded == "" && len(entries) > sectionCap {
			rest := len(entries) - sectionCap
			entries = append(entries[:sectionCap:sectionCap], &commandEntry{section: section.name, label: fmt.Sprintf("… %d more", rest), more: rest})
		}
		line.entries = append(line.entries, entries...)
	}
	line.selected, line.top = -1, 0
	if kept != nil {
		for index, entry := range line.entries {
			if entry.section == kept.section && entry.label == kept.label {
				line.selected = index
				line.keepSelectedShown()
				return
			}
		}
	}
	line.move(1)
}

// move steps the selection by count entries, skipping headings and
// wrapping round; from no selection, 1 picks the first.
func (line *commandLine) move(count int) {
	total := len(line.entries)
	if total == 0 {
		line.selected = -1
		return
	}
	step := 1
	if count < 0 {
		step, count = -1, -count
	}
	at := line.selected
	if at < 0 && step < 0 {
		at = 0
	}
	for range count {
		for tries := 0; tries < total; tries++ {
			at = (at + step + total) % total
			if line.entries[at].selectable() {
				break
			}
		}
	}
	line.selected = at
	line.keepSelectedShown()
}

// keepSelectedShown scrolls the list so the selection is in sight, its
// heading too when it is a section's first entry.
func (line *commandLine) keepSelectedShown() {
	if line.selected < 0 {
		return
	}
	first := line.selected
	if first > 0 && line.entries[first-1].heading {
		first--
	}
	if first < line.top {
		line.top = first
	}
	if line.selected >= line.top+commandRows {
		line.top = line.selected - commandRows + 1
	}
	line.top = max(0, min(line.top, len(line.entries)-commandRows))
}

// commandKey takes the keys that work the list from the query's editor.
func (app *app) commandKey(key ebiten.Key, shift bool, control bool) bool {
	line := app.commands
	switch key {
	case ebiten.KeyUp:
		line.move(-1)
	case ebiten.KeyDown:
		line.move(1)
	case ebiten.KeyPageUp:
		line.move(-(commandRows - 1))
	case ebiten.KeyPageDown:
		line.move(commandRows - 1)
	case ebiten.KeyBackspace:
		// Past the text, Backspace goes back from one section in full.
		if line.input.GetText() != "" || line.expanded == "" {
			return false
		}
		line.expanded = ""
		app.buildCommands()
	default:
		return false
	}
	return true
}

// runCommand runs the selected entry and closes the box; "… more" opens its
// section in full instead.
func (app *app) runCommand() {
	line := app.commands
	if line.selected < 0 || line.selected >= len(line.entries) {
		return
	}
	entry := line.entries[line.selected]
	if entry.more > 0 {
		line.expanded = entry.section
		if entry.clear {
			line.input.SetText("")
		}
		app.buildCommands()
		return
	}
	if entry.run == nil {
		return
	}
	if entry.stay {
		entry.run()
		if line.open {
			app.buildCommands()
		}
		return
	}
	if line.picking == nil {
		line.lastQuery = line.query // a pick is no search to come back to
	}
	app.closeCommandLine()
	if entry.recent.Kind != "" {
		app.rememberCommand(entry.recent)
	}
	entry.run()
}

// rememberCommand puts an entry first in the recent list and saves it.
func (app *app) rememberCommand(entry store.Recent) {
	line := app.commands
	line.recent = store.Remember(line.recent, entry)
	if line.recentPath == "" {
		return
	}
	if err := store.WriteRecent(line.recentPath, line.recent); err != nil {
		app.notices.SetProblem(err.Error())
	}
}

// actions are what the command line offers: the view's, and the app's own.
func (app *app) actions() []coreframe.Action {
	actions := app.view.Actions()
	if app.helpPage != nil {
		actions = append(actions, coreframe.Action{Name: "Help: every key", Key: "?", Run: app.helpPage.Open})
	}
	if app.settingsPage != nil {
		actions = append(actions, coreframe.Action{Name: "Settings page", Key: "ctrl+,", Run: app.openSettingsPage})
		if app.layerIndex("user") >= 0 {
			actions = append(actions, coreframe.Action{Name: "Copy the theme to the settings", Run: app.copyTheme})
			name := "Edit the theme"
			if _, own := app.settings.Themes[app.settings.Display.Theme]; !own {
				name = "Edit the theme, as a copy"
			}
			actions = append(actions, coreframe.Action{Name: name, Run: app.openThemeEditor})
		}
	}
	file, change := app.view.File(), app.view.Current()
	if file != nil && change >= 0 && app.asker != nil && app.asker.agentErr == nil {
		target := app.changeTarget(file, change, "")
		actions = append(actions, coreframe.Action{Name: "Explain this change", Run: func() { app.askNowAbout(target, app.explain.Change) }})
	}
	if file != nil && change >= 0 && app.canMoveChanges() {
		actions = append(actions, coreframe.Action{Name: "Move this change to a group…", Run: func() { app.startMoveToGroup(file, change) }})
	}
	if app.grouper != nil && app.grouper.running {
		actions = append(actions, coreframe.Action{Name: "Stop grouping", Key: "esc", Run: app.stopGrouping})
	}
	if app.grouper != nil && app.grouper.byGroup && app.grouper.selected != nil {
		checked, total := app.grouper.selected.Progress()
		name := map[bool]string{false: "Approve this group", true: "Unapprove this group"}[checked == total]
		actions = append(actions, coreframe.Action{Name: name, Run: app.toggleApproveGroup})
		if app.asker != nil && app.asker.agentErr == nil {
			actions = append(actions,
				coreframe.Action{Name: "Explain this group", Run: app.explainGroup},
				coreframe.Action{Name: "Ask about this group…", Run: app.askAboutGroup},
			)
		}
	}
	return append(actions, coreframe.Action{Name: "Quit goreview", Key: "ctrl+q", Run: app.window.Quit})
}

// commandLineOpen says whether the box is open.
func (app *app) commandLineOpen() bool {
	return app.commands != nil && app.commands.open
}

// watchCommandKeys runs each tick the window takes input, before its UI:
// it opens the box on Shift Shift, Ctrl+P or Ctrl+G, unless typing goes
// elsewhere.
func (app *app) watchCommandKeys(typing bool) {
	line := app.commands
	line.tick++
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	if line.tap.update(line.tick, shift, !typing && !otherInput()) && !typing {
		app.openCommandLine()
	}
	// Ctrl+P and Ctrl+Shift+P open it as editors do; Ctrl+G opens it at a
	// line number.
	switch {
	case typing:
	case keys.ControlPressed(ebiten.KeyP):
		app.openCommandLine()
	case keys.ControlPressed(ebiten.KeyG):
		app.openCommandLine()
		line.input.SetText(":")
		line.input.Text().SetCaret(1, false)
	}
}

// updateCommandLine runs instead of the window's update while the box is
// open: it has every key and click.
func (app *app) updateCommandLine() {
	line := app.commands
	line.tick++
	// The window's UI waits meanwhile, so nothing else puts the arrow back.
	input.SetCursorShape(input.CURSOR_DEFAULT)
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if line.editing != nil {
			app.stopEditing() // back to the settings, not out
		} else {
			app.closeCommandLine()
		}
		return
	}
	geometry := app.commandGeometry()
	line.input.SetLocation(geometry.input)
	line.input.Update(&widget.UpdateObject{})
	if !line.open {
		return // Enter ran an entry
	}
	if line.input.GetText() != line.query || app.pollCommandSearch() {
		app.buildCommands()
	}
	app.commandMouse(geometry)
}

// otherInput says whether a key other than Shift, or a mouse button, is
// held: Shift then means a capital or a selection, not a tap.
func otherInput() bool {
	for _, key := range inpututil.AppendPressedKeys(nil) {
		if key != ebiten.KeyShift && key != ebiten.KeyShiftLeft && key != ebiten.KeyShiftRight {
			return true
		}
	}
	for _, button := range []ebiten.MouseButton{ebiten.MouseButtonLeft, ebiten.MouseButtonRight, ebiten.MouseButtonMiddle} {
		if ebiten.IsMouseButtonPressed(button) {
			return true
		}
	}
	return false
}

// commandMouse runs an entry clicked (pressed and released on it), scrolls
// on the wheel, and closes the box on a press outside it.
func (app *app) commandMouse(geometry commandGeometry) {
	line := app.commands
	if _, wheel := ebiten.Wheel(); wheel != 0 && len(line.entries) > commandRows {
		line.top = max(0, min(line.top-int(math.Copysign(math.Ceil(math.Abs(wheel)), wheel)), len(line.entries)-commandRows))
	}
	cursor := image.Pt(ebiten.CursorPosition())
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		line.pressed = -1
		if !cursor.In(geometry.box) {
			app.closeCommandLine()
			return
		}
		line.pressed = geometry.rowAt(cursor, line.top)
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) && line.pressed >= 0 {
		row := geometry.rowAt(cursor, line.top)
		if row == line.pressed && row < len(line.entries) && line.entries[row].selectable() {
			line.selected = row
			app.runCommand()
		}
		line.pressed = -1
	}
}

// commandGeometry is where the box and its parts are on the screen.
type commandGeometry struct {
	box       image.Rectangle
	input     image.Rectangle
	list      image.Rectangle
	rowHeight int
	// detail is the row under the list for the selected entry's detail,
	// empty when no entry has one.
	detail image.Rectangle
}

// rowAt is the entry index at a point in the list, -1 outside it.
func (geometry commandGeometry) rowAt(point image.Point, top int) int {
	if !point.In(geometry.list) {
		return -1
	}
	return top + (point.Y-geometry.list.Min.Y)/geometry.rowHeight
}

// commandGeometry places the box: half the window wide (within limits),
// centred, an eighth of the way down; as tall as its rows.
func (app *app) commandGeometry() commandGeometry {
	line := app.commands
	bounds := app.windowBounds()
	scale := app.scale
	padding := int(8 * scale)
	width := min(max(bounds.Dx()/2, int(520*scale)), bounds.Dx()-int(40*scale))
	x := bounds.Min.X + (bounds.Dx()-width)/2
	y := bounds.Min.Y + bounds.Dy()/8
	_, inputHeight := line.input.PreferredSize()
	rowHeight := int(math.Ceil(app.listLineHeight() * 1.5))
	rows := max(1, min(len(line.entries), commandRows))
	input := image.Rect(x+padding, y+padding, x+width-padding, y+padding+inputHeight)
	list := image.Rect(x+padding, input.Max.Y+padding, x+width-padding, input.Max.Y+padding+rows*rowHeight)
	geometry := commandGeometry{input: input, list: list, rowHeight: rowHeight}
	bottom := list.Max.Y
	for _, entry := range line.entries {
		if entry.detail != "" {
			// Kept while any entry has one, so the box doesn't jump.
			geometry.detail = image.Rect(list.Min.X, list.Max.Y, list.Max.X, list.Max.Y+rowHeight)
			bottom = geometry.detail.Max.Y
			break
		}
	}
	geometry.box = image.Rect(x, y, x+width, bottom+padding)
	return geometry
}

// listLineHeight is the height of a line in the list face.
func (app *app) listLineHeight() float64 {
	metrics := (*app.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

// windowBounds is the window's area in the screen's pixels.
func (app *app) windowBounds() image.Rectangle {
	return app.window.Bounds()
}

// drawCommandLine draws the box over everything, the window dimmed under
// it.
func (app *app) drawCommandLine(screen *ebiten.Image) {
	line := app.commands
	if line == nil || !line.open {
		return
	}
	theme := app.theme
	bounds := screen.Bounds()
	vector.FillRect(screen, 0, 0, float32(bounds.Dx()), float32(bounds.Dy()), theme.Shade, false)
	geometry := app.commandGeometry()
	border := float32(max(1, app.scale))
	box := geometry.box
	vector.FillRect(screen, float32(box.Min.X), float32(box.Min.Y), float32(box.Dx()), float32(box.Dy()), theme.Border, false)
	vector.FillRect(screen, float32(box.Min.X)+border, float32(box.Min.Y)+border, float32(box.Dx())-2*border, float32(box.Dy())-2*border, theme.HeaderBackground, false)
	line.input.Render(screen)
	app.drawCommandDetail(screen, geometry)

	face := *app.face
	characterWidth := text.Advance("x", face)
	// Rows are drawn clipped to the list, whatever their text.
	screen = screen.SubImage(geometry.list.Inset(-1)).(*ebiten.Image)
	textTop := (float64(geometry.rowHeight) - app.listLineHeight()) / 2
	padding := 8 * app.scale
	list := geometry.list
	if len(line.entries) == 0 {
		drawText(screen, "Nothing matches", face, float64(list.Min.X)+padding, float64(list.Min.Y)+textTop, theme.Dim)
		return
	}
	for row := 0; row < commandRows && line.top+row < len(line.entries); row++ {
		index := line.top + row
		entry := line.entries[index]
		top := list.Min.Y + row*geometry.rowHeight
		if index == line.selected {
			vector.FillRect(screen, float32(list.Min.X), float32(top), float32(list.Dx()), float32(geometry.rowHeight), theme.ListSelected, false)
		}
		y := float64(top) + textTop
		if entry.heading {
			drawText(screen, entry.label, face, float64(list.Min.X)+padding/2, y, theme.Dim)
			continue
		}
		x := float64(list.Min.X) + padding*2
		room := float64(list.Max.X) - padding - x
		if entry.hint != "" {
			room -= text.Advance(entry.hint, face) + 2*padding
		}
		label, positions := fitLabel(entry.label, entry.positions, int(room/characterWidth), entry.fit, entry.prefix)
		labelColour := theme.Text
		if entry.more > 0 {
			labelColour = theme.Dim
		}
		bright := map[int]bool{}
		for _, position := range positions {
			bright[position] = true
		}
		for at, character := range []rune(label) {
			colour := labelColour
			if bright[at] {
				colour = theme.MatchText
			}
			drawText(screen, string(character), face, x+float64(at)*characterWidth, y, colour)
		}
		if entry.hint != "" {
			options := &text.DrawOptions{}
			options.GeoM.Translate(float64(list.Max.X)-padding, y)
			options.ColorScale.ScaleWithColor(theme.Dim)
			options.PrimaryAlign = text.AlignEnd
			text.Draw(screen, entry.hint, face, options)
		}
	}
	if len(line.entries) > commandRows {
		// A thumb on the right shows where the rows shown sit in the list.
		height := float64(list.Dy()) * float64(commandRows) / float64(len(line.entries))
		offset := float64(list.Dy()) * float64(line.top) / float64(len(line.entries))
		vector.FillRect(screen, float32(list.Max.X)+border, float32(float64(list.Min.Y)+offset), 2*border, float32(height), theme.ScrollThumb, false)
	}
}

// drawCommandDetail draws the selected entry's detail under the list, dim,
// cut to fit.
func (app *app) drawCommandDetail(screen *ebiten.Image, geometry commandGeometry) {
	line := app.commands
	if geometry.detail.Empty() || line.selected < 0 || line.selected >= len(line.entries) {
		return
	}
	detail := line.entries[line.selected].detail
	if detail == "" {
		return
	}
	face := *app.face
	padding := 8 * app.scale
	columns := int((float64(geometry.detail.Dx()) - 2*padding) / text.Advance("x", face))
	shown, _ := fitLabel(detail, nil, columns, fitEnd, 0)
	top := float64(geometry.detail.Min.Y) + (float64(geometry.rowHeight)-app.listLineHeight())/2
	drawText(screen, shown, face, float64(geometry.detail.Min.X)+padding/2, top, app.theme.Dim)
}

func drawText(screen *ebiten.Image, value string, face text.Face, x float64, y float64, colour color.Color) {
	options := &text.DrawOptions{}
	options.GeoM.Translate(x, y)
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, face, options)
}

// Double Shift, in ticks (60 a second): each press at most tapHold long,
// the second press at most tapGap after the first release.
const (
	tapHold = 18
	tapGap  = 18
)

// doubleShift tells two quick taps of Shift from Shift held for a capital,
// a click or a selection.
type doubleShift struct {
	state int
	// at is the tick the state began.
	at int
	// held is Shift's state the tick before: a tap begins with a fresh
	// press, not Shift still held from a capital.
	held bool
}

const (
	tapIdle = iota
	tapFirstDown
	tapFirstUp
	tapSecondDown
)

// update takes Shift's state at a tick, and clean: false when another key
// or a button is held, or typing goes elsewhere, which spoils a tap. It
// reports true on the release that ends a double tap.
func (tap *doubleShift) update(tick int, shift bool, clean bool) bool {
	pressed := shift && !tap.held
	tap.held = shift
	if !clean {
		tap.state = tapIdle
		return false
	}
	switch tap.state {
	case tapIdle:
		if pressed {
			tap.state, tap.at = tapFirstDown, tick
		}
	case tapFirstDown:
		if !shift {
			if tick-tap.at <= tapHold {
				tap.state, tap.at = tapFirstUp, tick
			} else {
				tap.state = tapIdle
			}
		}
	case tapFirstUp:
		switch {
		case shift && tick-tap.at <= tapGap:
			tap.state, tap.at = tapSecondDown, tick
		case shift:
			tap.state, tap.at = tapFirstDown, tick // too slow: a new first tap
		case tick-tap.at > tapGap:
			tap.state = tapIdle
		}
	case tapSecondDown:
		if !shift {
			tap.state = tapIdle
			return tick-tap.at <= tapHold
		}
	}
	return false
}
