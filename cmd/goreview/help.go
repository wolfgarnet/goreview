package main

import (
	stdimage "image"
	"strings"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/themes"
)

// keyHelp is a key and what it does, for the help page.
type keyHelp struct {
	key  string
	does string
}

// keySection is a group of keys under a heading.
type keySection struct {
	name string
	keys []keyHelp
}

// keySections are every key goreview has, grouped by where they work.
var keySections = []keySection{
	{"Anywhere", []keyHelp{
		{"shift shift, ctrl+p", "find any action, file, symbol, text, note, thread or setting, and go there"},
		{"ctrl+g", "go to a line"},
		{"? or F1", "this help"},
		{"ctrl+,", "the settings page"},
		{"esc", "close the first open thing; with nothing open, press it twice to quit"},
		{"ctrl+q", "quit (checks and notes are already saved)"},
	}},
	{"Reviewing", []keyHelp{
		{"n / N, F7 / shift+F7", "next / previous change, across files"},
		{"u", "next unreviewed change"},
		{"x or enter", "mark the change reviewed and go to the next unreviewed one"},
		{"space", "toggle the change in focus; checking it goes on to the next unchecked change"},
		{"shift+space", "check every change in the file, or uncheck them all"},
		{"[ / ]", "previous / next file"},
		{"< / >", "previous / next commit of the range"},
		{"r", "reload: run the diff again, keeping checks and your place"},
	}},
	{"Showing", []keyHelp{
		{"e", "open every fold / close them all"},
		{"s", "switch between unified and side by side"},
		{"t", "open or close every thread and check message in the file"},
		{"j k, arrows", "scroll"},
		{"pgup / pgdn", "scroll a page"},
		{"home / end", "go to the top / end of the file"},
		{"h l, shift+wheel", "scroll sideways"},
	}},
	{"Notes and copying", []keyHelp{
		{"c", "write or edit the note on the change, or on the selected lines"},
		{"m", "export every note as Markdown: copied, and written to .git/goreview/notes.md"},
		{"ctrl+c", "copy the selection, or with none the change in focus"},
		{"ctrl+shift+c", "copy the change in focus as Markdown, with its note"},
		{"drag", "select text"},
	}},
	{"Searching", []keyHelp{
		{"/ or ctrl+f", "search this file; enter / shift+enter step through the matches"},
		{"F3 / shift+F3", "next / previous match, also after the search is closed"},
	}},
	{"Going to code", []keyHelp{
		{"ctrl+click", "go to the definition (Go)"},
		{"ctrl+shift+click", "list every reference"},
		{"alt+←, backspace, mouse back", "go back"},
		{"alt+→, mouse forward", "go forward"},
		{"right-click, shift+F10", "the menu: explain, ask, go to, mark, note, copy"},
	}},
	{"AI and groups", []keyHelp{
		{"a", "ask an AI agent about the change in focus"},
		{"g", "list the changes by group or by file"},
		{"G", "group the changes by what they do, with the AI agent"},
		{"- / +", "broader / finer groups"},
	}},
	{"Pull requests", []keyHelp{
		{"p", "list open pull requests and open one"},
		{"i", "show or hide the description"},
		{"d", "show or hide the discussion"},
		{", / .", "previous / next unresolved thread"},
		{"ctrl+s", "send your notes as a review"},
	}},
	{"Command line", []keyHelp{
		{"↑ ↓, pgup pgdn", "pick an entry"},
		{"enter", "run it"},
		{":40, rows.go:40", "go to a line of the file shown, or of a file"},
	}},
	{"Theme editor", []keyHelp{
		{"type", "filter the colours"},
		{"↑ ↓", "pick a row"},
		{"enter or click", "edit it; the window follows as you type"},
		{"enter / esc", "in the line: keep / undo"},
		{"ctrl+p or a swatch", "pick the row's colour by eye: ← → slide, ↑ ↓ pick a slider, shift for big steps"},
		{"ctrl+delete", "clear the row: back to the base's, or take it out"},
		{"alt+↑ alt+↓", "move a group colour"},
		{"ctrl+s", "save the theme to its file and use it"},
		{"esc esc", "close, dropping what isn't saved"},
	}},
	{"Settings page", []keyHelp{
		{"type", "filter the settings"},
		{"↑ ↓", "pick a setting"},
		{"enter or click", "edit it"},
		{"← →", "in the editor: choose between a setting's values"},
		{"shift+enter", "in the editor: add a line to a text, list or map"},
		{"enter / esc", "in the editor: save / cancel"},
	}},
}

// helpPage lists every key over the window, with a filter.
type helpPage struct {
	ui    *ebitenui.UI
	page  *widget.Container
	input *widget.TextInput
	area  *widget.TextArea
	open  bool
	// focusPending focuses the filter on the next update.
	focusPending bool
}

const helpPlaceholder = "Filter keys — Escape, ? or F1 closes"

func (app *app) newHelpPage(face *text.Face) {
	theme := app.theme
	scale := app.scale
	help := &helpPage{}
	app.helpPage = help

	title := widget.NewText(widget.TextOpts.Text("Keys", face, theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(8 * scale), Bottom: int(4 * scale)}))
	background := image.NewNineSliceColor(theme.Background)
	help.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{Idle: background, Disabled: background}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder(helpPlaceholder),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			help.area.SetText(helpText(app.palette, args.InputText))
		}),
	)
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(4 * scale)}),
		)),
	)
	row.AddChild(help.input)
	help.area = widget.NewTextArea(
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(app.sliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		widget.TextAreaOpts.FontFace(face),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	help.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Bottom: int(8 * scale)}),
		)),
	)
	help.page.AddChild(title, row, help.area)
	help.ui = app.newWindowModal(help.page)
}

// helpText is the keys matching filter, each section under its heading,
// keys bright and what they do in the text colour. The colours are written
// in, so it is made again on each opening, in the theme then in use.
func helpText(theme themes.Theme, filter string) string {
	heading := "[color=" + look.Format(theme.Dim)[:7] + "]"
	bright := "[color=" + look.Format(theme.Highlight)[:7] + "]"
	width := 0
	for _, section := range keySections {
		for _, entry := range section.keys {
			width = max(width, len([]rune(entry.key)))
		}
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	var lines []string
	for _, section := range keySections {
		var rows []string
		for _, entry := range section.keys {
			if filter != "" && !strings.Contains(strings.ToLower(section.name+" "+entry.key+" "+entry.does), filter) {
				continue
			}
			key := escapeBBCode(entry.key)
			padding := strings.Repeat(" ", max(0, width-len([]rune(key))))
			rows = append(rows, "  "+bright+key+"[/color]"+padding+"  "+escapeBBCode(entry.does))
		}
		if len(rows) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, heading+section.name+"[/color]")
		lines = append(lines, rows...)
	}
	if len(lines) == 0 {
		return heading + "No key matches[/color]"
	}
	return strings.Join(lines, "\n")
}

// escapeBBCode keeps a bracket, as in "[ / ]", from being read as a tag:
// the lexer trims spaces in a tag's name but not a no-break space, which
// makes the name unknown. A space after the bracket becomes that space, so
// the key keeps its width.
func escapeBBCode(value string) string {
	var escaped strings.Builder
	runes := []rune(value)
	for index := 0; index < len(runes); index++ {
		escaped.WriteRune(runes[index])
		if runes[index] != '[' {
			continue
		}
		escaped.WriteRune('\u00a0')
		if index+1 < len(runes) && runes[index+1] == ' ' {
			index++
		}
	}
	return escaped.String()
}

func (app *app) helpPageOpen() bool {
	return app.helpPage != nil && app.helpPage.open
}

// openHelpPage shows every key, the filter emptied.
func (app *app) openHelpPage() {
	help := app.helpPage
	if help == nil || help.open {
		return
	}
	help.input.SetText("")
	help.area.SetText(helpText(app.palette, ""))
	help.open = true
	help.focusPending = true
}

func (app *app) closeHelpPage() {
	help := app.helpPage
	if help == nil || !help.open {
		return
	}
	help.input.Focus(false)
	help.open = false
}

// helpKeyPressed is ? or F1. ? is matched as typed, so other keyboard
// layouts work.
func helpKeyPressed() bool {
	return typedCharacter('?') || inpututil.IsKeyJustPressed(ebiten.KeyF1)
}

// typedCharacter says whether a character was typed this tick.
func typedCharacter(character rune) bool {
	for _, input := range ebiten.AppendInputChars(nil) {
		if input == character {
			return true
		}
	}
	return false
}

// updateHelpPage runs instead of the window's update while the help is
// open: Escape, F1, ? or a click outside closes it.
func (app *app) updateHelpPage() {
	help := app.helpPage
	cursor := stdimage.Pt(ebiten.CursorPosition())
	outside := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !cursor.In(help.page.GetWidget().Rect)
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || helpKeyPressed() || outside {
		app.closeHelpPage()
		return
	}
	if help.focusPending {
		help.input.Focus(true)
		help.focusPending = false
	}
	help.ui.Update()
}

func (app *app) drawHelpPage(screen *ebiten.Image) {
	if app.helpPageOpen() {
		app.helpPage.ui.Draw(screen)
	}
}
