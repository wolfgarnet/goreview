package main

import (
	"fmt"
	stdimage "image"
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/coreframe/textedit/editor"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/themes"
)

// kinds are what ↑ and ↓ step through in the send panel.
var kinds = []github.Kind{github.KindComment, github.KindApprove, github.KindRequestChanges}

// sendPanel is the panel under the code that sends the notes as a review.
// It shows exactly what will be posted before anything is.
type sendPanel struct {
	panel *widgets.FixedHeight
	title *widget.Text
	area  *widget.TextArea
	input *editor.Editor
	open  bool
	// focusPending focuses the message on the next update.
	focusPending bool

	kind int
	// armed is the message an approval or a request for changes was last
	// asked to send with, waiting for Enter again; nil when nothing waits.
	// A verdict is public and can't be taken back, so it goes only once
	// confirmed, and only with the message confirmed.
	armed *string
	// held says the Enter that armed it is still down: a held key repeats,
	// and a repeat must not confirm what one press asked for.
	held bool
	plan reviewPlan
	// head is the commit the plan's lines are on.
	head string
}

func (app *app) newSendPanel(face *text.Face) {
	theme := app.theme
	scale := app.scale
	panel := &sendPanel{}
	app.sender = panel

	panel.title = widget.NewText(
		widget.TextOpts.Text("", face, theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
	)
	background := image.NewNineSliceColor(theme.Background)
	panel.input = app.newTextEditor(face,
		"Overall message (optional) — Ctrl+↑ ↓ comment, approve or request changes, Enter sends (a verdict: Enter twice), Shift+Enter new line, Escape closes",
		app.sendReview,
	)
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(4 * scale)}),
		)),
	)
	row.AddChild(panel.input)
	panel.area = widget.NewTextArea(
		widget.TextAreaOpts.ContainerOpts(widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(0, int(60*scale)))),
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(app.kit.SliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		widget.TextAreaOpts.FontFace(face),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	container := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false}),
		)),
	)
	container.AddChild(panel.title, panel.area, row)
	panel.panel = widgets.NewResizable(container, int(280*scale), scale, &app.theme.Theme)
}

// openSend plans the review on the pull request's whole diff and opens the
// panel on it. Nothing is sent until Enter.
func (app *app) openSend() {
	pull := app.pull
	switch {
	case pull == nil || pull.opened.Pull.Number == 0:
		app.notices.Notify("Ctrl+S sends a review in goreview pr")
		return
	case pull.detected:
		app.notices.Notify(fmt.Sprintf("Open it with goreview pr %d to send a review: this diff is local", pull.opened.Pull.Number))
		return
	}
	panel := app.sender
	posted, err := github.ReadPosted(pull.folder, pull.opened.Pull.Number)
	if err != nil {
		app.notices.SetProblem(err.Error())
		return
	}
	whole := *app.loader
	whole.Arguments, whole.Selected = pull.opened.Arguments(), nil
	full, _, err := whole.Load(nil)
	if err != nil {
		app.notices.SetProblem("Planning the review failed: " + err.Error())
		return
	}
	panel.plan = planReview(full, app.view.Review(), posted)
	directory := app.loader.Directory
	panel.plan.planRangeNotes(rangeTarget{
		full:   full,
		pull:   pull.opened.Pull,
		head:   pull.opened.Head,
		base:   pull.opened.Base,
		number: pull.opened.Pull.Number,
		read:   func(commit string, path string) (string, error) { return showFile(directory, commit, path) },
	}, app.view.Review().AllRangeNotes(), posted)
	panel.head = pull.opened.Head
	// Each send starts as a comment: a verdict from the last one isn't
	// carried over to be sent by a plain Enter.
	panel.kind, panel.armed = 0, nil
	panel.area.SetText(panel.plan.preview(app.theme))
	app.showSendTitle()
	panel.focusPending = true
	if !panel.open {
		app.right.AddChild(panel.panel)
		panel.open = true
	}
}

func (app *app) showSendTitle() {
	panel := app.sender
	if panel.armed != nil {
		panel.title.Label = fmt.Sprintf("Enter again to %s #%d · editing or Ctrl+↑ ↓ cancels", kinds[panel.kind].Label(), app.pull.opened.Pull.Number)
		return
	}
	var choices []string
	for index, kind := range kinds {
		if index == panel.kind {
			choices = append(choices, "["+kind.Label()+"]")
		} else {
			choices = append(choices, kind.Label())
		}
	}
	panel.title.Label = fmt.Sprintf("Send review to #%d as %s", app.pull.opened.Pull.Number, strings.Join(choices, " · "))
}

// preview lists what sending posts, and what it leaves.
func (plan reviewPlan) preview(theme themes.Theme) string {
	dim := hexColour(theme.Dim)
	note := hexColour(theme.Note)
	var builder strings.Builder
	switch count := len(plan.comments); count {
	case 0:
		builder.WriteString(markdown.Text("No notes to post.", dim) + "\n")
	case 1:
		builder.WriteString("1 note becomes a line comment:\n")
	default:
		fmt.Fprintf(&builder, "%d notes become line comments:\n", count)
	}
	for _, planned := range plan.comments {
		builder.WriteString("  " + markdown.Text(planned.where, note) + "  " + markdown.Text(firstLine(planned.note), "") + "\n")
	}
	if count := len(plan.entries); count > 0 {
		label := "1 note goes in the message, with a link to its lines:"
		if count > 1 {
			label = fmt.Sprintf("%d notes go in the message, with links to their lines:", count)
		}
		builder.WriteString("\n" + label + "\n")
		for _, entry := range plan.entries {
			builder.WriteString("  " + markdown.Text(entry.where, note) + "  " + markdown.Text(firstLine(entry.note), "") + "\n")
		}
	}
	if len(plan.unplaced) > 0 {
		builder.WriteString("\n" + markdown.Text("Not posted — their lines aren't in the pull request:", dim) + "\n")
		for _, where := range plan.unplaced {
			builder.WriteString("  " + markdown.Text(where, dim) + "\n")
		}
	}
	if plan.posted > 0 {
		builder.WriteString("\n" + markdown.Text(fmt.Sprintf("Already posted, unchanged: %d", plan.posted), dim) + "\n")
	}
	return builder.String()
}

// sendReview sends the planned review with the message, blocking the window
// until it is on GitHub.
func (app *app) sendReview(message string) {
	panel, pull := app.sender, app.pull
	kind := kinds[panel.kind]
	if refusal := panel.plan.refusal(kind, message); refusal != "" {
		app.notices.Notify(refusal)
		return
	}
	if kind != github.KindComment && (panel.armed == nil || *panel.armed != message) {
		panel.armed, panel.held = &message, true
		app.showSendTitle()
		return
	}
	if kind != github.KindComment && panel.held {
		return // Enter held since it armed: a repeat, not a second press
	}
	panel.armed = nil
	app.showSendTitle()
	plan, client, opened, folder := panel.plan, pull.client, pull.opened, pull.folder
	sent := plan.review(panel.head, kind, message)
	app.window.RunBlocked(fmt.Sprintf("Sending the review to #%d", opened.Pull.Number),
		func() error { return client.SendReview(opened.Pull, sent) },
		func(err error) {
			if err != nil {
				app.notices.SetProblem("Sending failed: " + err.Error())
				return
			}
			if err := github.AddPosted(folder, opened.Pull.Number, plan.sentNotes()); err != nil {
				app.notices.SetProblem("Sent, but not remembered as sent: " + err.Error())
			}
			app.closeSend()
			app.notices.Notify(fmt.Sprintf("Review sent to #%d as %s, with %d comments", opened.Pull.Number, kind.Label(), len(sent.Comments)))
			app.readDiscussion()
		})
}

func (app *app) closeSend() {
	panel := app.sender
	if panel == nil || !panel.open {
		return
	}
	panel.input.Focus(false)
	panel.input.SetText("")
	app.right.RemoveChild(panel.panel)
	panel.open = false
}

func (app *app) sendOpen() bool { return app.sender != nil && app.sender.open }

// sendHasKeys reports whether typing goes to the message.
func (app *app) sendHasKeys() bool {
	return app.sendOpen() && (app.sender.focusPending || app.sender.input.IsFocused())
}

// updateSend runs before the UI each tick: it focuses the message, steps
// the kind on ↑ and ↓, and gives the keys back on a click outside.
func (app *app) updateSend() {
	if !app.sendOpen() {
		return
	}
	panel := app.sender
	if panel.focusPending {
		panel.input.Focus(true)
		panel.focusPending = false
	}
	if panel.held && !ebiten.IsKeyPressed(ebiten.KeyEnter) && !ebiten.IsKeyPressed(ebiten.KeyNumpadEnter) {
		panel.held = false
	}
	if panel.armed != nil && *panel.armed != panel.input.Text().String() {
		panel.armed = nil // edited: what was asked to send is not this
		app.showSendTitle()
	}
	// The kind steps with Control held: plain arrows move in the message.
	if app.sendHasKeys() && (ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)) {
		switch {
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown):
			panel.kind, panel.armed = (panel.kind+1)%len(kinds), nil
			app.showSendTitle()
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
			panel.kind, panel.armed = (panel.kind+len(kinds)-1)%len(kinds), nil
			app.showSendTitle()
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		cursor := stdimage.Pt(ebiten.CursorPosition())
		if !cursor.In(panel.panel.GetWidget().Rect) {
			panel.input.Focus(false)
		} else if !panel.input.IsFocused() {
			panel.focusPending = true
		}
	}
}
