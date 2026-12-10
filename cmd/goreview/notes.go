package main

import (
	stdimage "image"
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/atomicfile"
	"github.com/wolfgarnet/goreview/coreframe/textedit/editor"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/review"
)

// noteEditor is the row under the code view where a note is written. It is
// added to the layout only while a note is being edited.
type noteEditor struct {
	row   *widget.Container
	label *widget.Text
	input *editor.Editor

	// file and change are the note being edited; file is nil when closed.
	file   *review.File
	change int
	// rangeNote, when set, is the note on selected lines being edited
	// instead of a change's; change is then -1.
	rangeNote *review.RangeNote
	// oldNote, when set, is the note whose change is gone being edited.
	oldNote *review.OldNote
	// focusPending focuses the input on the next update rather than the one
	// that opened it. (The view opens the editor on c's release, which is
	// what keeps the "c" out of the note; see CodeView.handleNoteKey.)
	focusPending bool
	// removePending takes the row out of the layout on the next update: it
	// closes from inside the input's own submit handler, while ebitenui is
	// still walking the container's children.
	removePending bool
}

// notePlaceholder is what the note editor says while empty.
const notePlaceholder = "Write a note — Enter or a click elsewhere saves, Shift+Enter adds a line, Escape cancels, empty removes"

// noteLines is how high a note editor grows before it scrolls.
const noteLines = 6

func (app *app) newNoteEditor(face *text.Face, placeholder string, submit func(note string)) *noteEditor {
	theme := app.theme
	scale := app.scale
	result := &noteEditor{}
	result.row = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.NoteBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(int(10*scale), 0),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(8*scale))),
		)),
	)
	result.label = widget.NewText(
		widget.TextOpts.Text("", face, theme.Note),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionStart),
		widget.TextOpts.Padding(&widget.Insets{Top: int(6 * scale)}),
	)
	result.input = app.newTextEditor(face, placeholder, submit)
	result.row.AddChild(result.label, result.input)
	return result
}

// newTextEditor makes a multi-line text editor in the tool's style: Enter
// submits, Shift+Enter breaks the line.
func (app *app) newTextEditor(face *text.Face, placeholder string, submit func(text string)) *editor.Editor {
	return editor.New(app.editorOptions(face, placeholder, submit))
}

// editorOptions are the tool's editor options, for a host to adjust.
func (app *app) editorOptions(face *text.Face, placeholder string, submit func(text string)) editor.Options {
	theme := app.theme
	return editor.Options{
		Face: *face,
		Colours: editor.Colours{
			Background:  theme.Background,
			Text:        theme.Text,
			Placeholder: theme.Dim,
			Caret:       theme.Text,
			Selection:   theme.Selection,
		},
		Padding:     int(6 * app.scale),
		Placeholder: placeholder,
		MaxLines:    noteLines,
		TabWidth:    app.tabWidth,
		Submit:      submit,
		Copy:        app.copyText,
		Paste:       app.pasteText,
	}
}

func (editor *noteEditor) open(file *review.File, change int) {
	editor.file, editor.change, editor.rangeNote, editor.oldNote = file, change, nil, nil
	editor.label.Label = "Note on " + export.Location(file.Diff, file.Changes[change])
	editor.input.SetText(file.Notes[change])
	editor.focusPending = true
}

func (editor *noteEditor) close() {
	editor.file, editor.rangeNote, editor.oldNote = nil, nil, nil
	editor.input.Focus(false)
}

func (editor *noteEditor) isOpen() bool { return editor.file != nil }

// editNote opens the editor on a change's note.
func (app *app) editNote(file *review.File, change int) {
	if !app.editor.isOpen() && !app.editor.removePending {
		app.right.AddChild(app.editor.row)
	}
	app.editor.removePending = false
	app.editor.open(file, change)
	app.view.Suspended = true
}

// finishNote saves the note being edited, or with save false drops the edit.
func (app *app) finishNote(note string, save bool) {
	if !app.editor.isOpen() {
		return
	}
	switch {
	case save && app.editor.rangeNote != nil:
		app.saveRangeNote(*app.editor.rangeNote, note)
	case save && app.editor.oldNote != nil:
		app.saveOldNote(*app.editor.oldNote, note)
	case save:
		if err := app.view.Review().SetNote(app.editor.file, app.editor.change, note); err != nil {
			app.notices.SetProblem("Not saved: " + err.Error())
		}
		app.view.Refresh()
	}
	app.editor.close()
	app.editor.removePending = true
	app.view.Suspended = false
}

// updateEditor runs before the UI each tick: it focuses a freshly opened
// editor, and saves and closes it on a click anywhere but the editor or the
// change being noted. (Escape is handled by app.handleEscape.) Running before the UI means the
// click then does what it would anyway — tick another change, pick a file.
func (app *app) updateEditor() {
	if app.editor.removePending {
		app.right.RemoveChild(app.editor.row)
		app.editor.removePending = false
	}
	if !app.editor.isOpen() {
		return
	}
	if app.editor.focusPending {
		app.editor.input.Focus(true)
		app.editor.focusPending = false
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if app.clickKeepsEditor(cursor) {
			return
		}
		app.finishNote(app.editor.input.GetText(), true)
	}
}

// editorShortcuts gives a one-line input select all, cut, copy and paste,
// which the fork's TextInput leaves to its host. A pasted line break becomes
// a space, since the input holds one line.
func (app *app) editorShortcuts(input *widget.TextInput) {
	if !ebiten.IsKeyPressed(ebiten.KeyControl) && !ebiten.IsKeyPressed(ebiten.KeyMeta) {
		return
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyA):
		input.SelectAll()
	case inpututil.IsKeyJustPressed(ebiten.KeyC), inpututil.IsKeyJustPressed(ebiten.KeyX):
		selected := input.SelectedText()
		if selected == "" {
			return
		}
		if err := app.clipboard.Write(selected); err != nil {
			app.notices.SetProblem(err.Error())
			return
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyX) {
			input.DeleteSelectedText()
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyV):
		pasted, err := app.clipboard.Read()
		if err != nil {
			app.notices.SetProblem(err.Error())
			return
		}
		pasted = strings.Join(strings.Fields(strings.ReplaceAll(pasted, "\r", "")), " ")
		if pasted != "" {
			input.Insert(pasted)
		}
	}
}

// clickKeepsEditor reports whether a click at cursor leaves the editor open:
// one on the editor row, or on the lines or note of the change being noted.
func (app *app) clickKeepsEditor(cursor stdimage.Point) bool {
	if cursor.In(app.editor.row.GetWidget().Rect) {
		return true
	}
	file, change, ok := app.view.ChangeAt(cursor)
	return ok && file == app.editor.file && change == app.editor.change
}

// exportNotes writes the notes as Markdown next to the checks, copies them to
// the clipboard, and says where they went.
func (app *app) exportNotes() {
	markdown := export.Markdown(app.view.Review(), app.title)
	if err := atomicfile.Write(app.exportPath, []byte(markdown), 0o644); err != nil {
		app.notices.SetProblem("Export failed: " + err.Error())
		return
	}
	if err := app.clipboard.Write(markdown); err != nil {
		app.notices.Notify("Notes written to " + app.exportPath + " (" + err.Error() + ")")
		return
	}
	app.notices.Notify("Notes copied, and written to " + app.exportPath)
}

// copyText puts text on the clipboard for an editor, saying when it can't.
func (app *app) copyText(value string) {
	if app.clipboard == nil {
		return
	}
	if err := app.clipboard.Write(value); err != nil {
		app.notices.SetProblem(err.Error())
	}
}

// pasteText reads the clipboard for an editor, saying when it can't.
func (app *app) pasteText() string {
	if app.clipboard == nil {
		return ""
	}
	pasted, err := app.clipboard.Read()
	if err != nil {
		app.notices.SetProblem(err.Error())
		return ""
	}
	return pasted
}
