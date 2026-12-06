package main

import (
	stdimage "image"
	"os"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/codereview/codeview"
	"github.com/wolfgarnet/codereview/export"
	"github.com/wolfgarnet/codereview/review"
)

// noteEditor is the row under the code view where a note is written. It is
// added to the layout only while a note is being edited.
type noteEditor struct {
	row   *widget.Container
	label *widget.Text
	input *widget.TextInput

	// file and change are the note being edited; file is nil when closed.
	file   *review.File
	change int
	// focusPending focuses the input on the next update rather than the one
	// that opened it. (The view opens the editor on c's release, which is
	// what keeps the "c" out of the note; see CodeView.handleNoteKey.)
	focusPending bool
	// removePending takes the row out of the layout on the next update: it
	// closes from inside the input's own submit handler, while ebitenui is
	// still walking the container's children.
	removePending bool
}

func newNoteEditor(face *text.Face, scale float64, submit func(note string)) *noteEditor {
	theme := codeview.DarkTheme
	editor := &noteEditor{}
	editor.row = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.NoteBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(int(10*scale), 0),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(8*scale))),
		)),
	)
	editor.label = widget.NewText(
		widget.TextOpts.Text("", face, theme.Note),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	)
	editor.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle:          theme.Text,
			Disabled:      theme.Dim,
			Caret:         theme.Text,
			DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{
			Idle:     image.NewNineSliceColor(theme.Background),
			Disabled: image.NewNineSliceColor(theme.Background),
		}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder("Write a note — Enter or a click elsewhere saves, Escape cancels, empty removes"),
		widget.TextInputOpts.SubmitOnEnter(true),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			submit(args.InputText)
		}),
	)
	editor.row.AddChild(editor.label, editor.input)
	return editor
}

func (editor *noteEditor) open(file *review.File, change int) {
	editor.file, editor.change = file, change
	editor.label.Label = "Note on " + export.Location(file.Diff, file.Changes[change])
	editor.input.SetText(file.Notes[change])
	editor.focusPending = true
}

func (editor *noteEditor) close() {
	editor.file = nil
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
	if save {
		if err := app.view.Review().SetNote(app.editor.file, app.editor.change, note); err != nil {
			app.view.SetProblem("Not saved: " + err.Error())
		}
		app.view.Refresh()
	}
	app.editor.close()
	app.editor.removePending = true
	app.view.Suspended = false
}

// updateEditor runs before the UI each tick: it focuses a freshly opened
// editor, cancels on Escape, and saves and closes on a click anywhere but
// the editor or the change being noted. Running before the UI means the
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
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		app.finishNote("", false)
		return
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if app.clickKeepsEditor(cursor) {
			return
		}
		app.finishNote(app.editor.input.GetText(), true)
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

// exportNotes writes the notes as Markdown next to the checks and says where.
func (app *app) exportNotes() {
	if err := os.WriteFile(app.exportPath, []byte(export.Markdown(app.view.Review(), app.title)), 0o644); err != nil {
		app.view.SetProblem("Export failed: " + err.Error())
		return
	}
	app.view.Notify("Notes written to " + app.exportPath)
}
