// Package codeview is an ebitenui widget that shows one changed file whole,
// with its changes marked and checkable, and unchanged stretches folded.
//
// It draws text straight with ebiten's text/v2 and only the rows on screen,
// so a file's length costs nothing per frame.
package codeview

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/notice"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/syntax"
	"github.com/wolfgarnet/goreview/themes"
)

// CodeView shows the files of a review one at a time.
type CodeView struct {
	widget *widget.Widget
	face   *text.GoTextFace
	// styledFaces are face in bold and italic, made as code needs them.
	styledFaces map[look.Style]*text.GoTextFace
	theme       themes.Theme
	scale       float64

	characterWidth float64
	lineHeight     float64
	textOffset     float64 // from a row's top to the text's top, centring it

	folds    FoldSettings
	tabWidth int

	// split is the layout the reviewer chose: side by side, or unified.
	// splitRows says whether the rows on show are split; a file shows
	// unified while it cannot be split (see wantSplit).
	split     bool
	splitRows bool

	review    *review.Review
	fileIndex int
	file      *review.File
	rows      []Row
	changeRow []int         // per change, the row showing its first line
	segments  [][]Segment   // per line of the file
	words     [][]ByteRange // per line of the file, the words that changed in it
	maxWidth  int           // widest line, in columns

	scroll       float64 // first visible row, fractional while animating
	scrollTarget float64
	scrollColumn int
	current      int // the change in focus, or -1
	dragging     bool

	drawOptions text.DrawOptions

	// Notices are the notice and problem the footer shows. The view sets
	// the problem when a check doesn't save, and clears it when the next
	// one does.
	Notices *notice.Board

	// OnFileShown fires when the view moves to another file by itself, so the
	// host can follow it in its file list.
	OnFileShown func(index int)
	// OnProgress fires when a change in file is checked or unchecked.
	OnProgress func(file *review.File)
	// OnReload fires when the reviewer asks to reload; the host loads and
	// hands the result to SetReview.
	OnReload func()
	// OnEditNote fires when the reviewer asks to write or edit the note on a
	// change; the host shows an editor and calls Refresh when it is saved.
	OnEditNote func(file *review.File, change int)
	// OnEditRangeNote fires on a click on a note on selected lines: the
	// file and the index of the note in its Placed.
	OnEditRangeNote func(file *review.File, index int)
	// OnEditOldNote fires on a click on a note whose change is gone: the
	// file and the index of the note in its Old.
	OnEditOldNote func(file *review.File, index int)
	// OnNoteSelection fires on c with a selection, to note its lines.
	OnNoteSelection func()
	// OnExport fires when the reviewer asks to export the notes.
	OnExport func()

	// Suspended stops the view taking keys, while the host's editor has them.
	Suspended bool

	noteColumns int // the width notes are wrapped to, in characters
	// noteKey opens the note editor when c comes up. See handleNoteKey.
	noteKey releaseTrigger

	// selection is the text selected by dragging in the code; selecting is
	// set while the drag is under way.
	selection Selection
	selecting bool
	widths    []int // per line of the file, its width in columns

	// OnCopy fires with text to put on the clipboard and a description of it
	// for the footer.
	OnCopy func(text string, description string)
	// OnFind fires when the reviewer asks to search; the host shows a search
	// input and feeds it to SetSearch and StepMatch.
	OnFind func()

	// search is the text searched for in the file on show; matches are its
	// hits, matchesByLine indexes them by line, and currentMatch is the one
	// stepped to, or -1.
	search        string
	lastSearch    string // the last query searched, kept for F3 after the search closes
	matches       []Match
	matchesByLine map[int][]int
	currentMatch  int

	// OnNavigate fires on Ctrl+click on code (Ctrl+Shift+click for
	// references); the host looks the identifier up and shows the result
	// with ShowReviewLine, ShowSourceLine or a list of its own.
	OnNavigate func(request Request)
	// OnBack fires when the reviewer asks to go back from a navigation, and
	// OnForward to return to where back came from.
	OnBack    func()
	OnForward func()
	// OnHover asks the host whether the identifier at a place can be
	// navigated, while Ctrl is held over code: its byte span and whether a
	// click would do something (References set when Shift is held too).
	OnHover func(request Request) (start int, length int, clickable bool)
	hover   hoverMark
	// annotations are what the app put under lines, per file; opened holds
	// the ones the reviewer opened or closed, by key.
	annotations map[*review.File][]Annotation
	opened      map[string]bool
	// hiddenNotes are notes an annotation already shows, by file and change.
	hiddenNotes map[*review.File]map[int]bool
	// rangeStates say which notes on selected lines were posted, by id.
	rangeStates map[string]RangeNoteState
	// scopeSlot is each annotation's bar place (see scopeSlots); highlight
	// is the key of an annotation whose scope is boxed though closed.
	scopeSlot []int
	highlight string
	// ExtraHelp are keys the app adds to the footer's help line.
	ExtraHelp []HelpKey
	// OnContextMenu gives the entries for a right-click on a target; none
	// means no menu.
	OnContextMenu func(target Target) []MenuItem
	// menu is the context menu while it is open.
	menu *menu
	// OnSendReview fires on Ctrl+S, to send the notes as a review.
	OnSendReview func()
	// OnPullList fires when p is released, to list pull requests.
	OnPullList func()
	// OnDescription fires on i, to show or hide what the review is about:
	// the pull request's description.
	OnDescription func()
	// OnDiscussion fires on d, to show or hide everything said on the
	// review: comments, reviews and threads.
	OnDiscussion func()
	// OnStepThread fires on . and , to go to the next or previous
	// unresolved review thread: direction is 1 or -1.
	OnStepThread func(direction int)
	// OnAsk fires when the reviewer asks the AI about the change in focus
	// (a), with the selected text if any.
	OnAsk func(file *review.File, change int, selection string)
	// askKey and pullListKey open the question on a and the pull request
	// list on p when the key comes up, as noteKey does.
	askKey, pullListKey releaseTrigger
	// OnStepCommit fires on < and > to review the previous or next commit
	// of the range.
	OnStepCommit func(direction int)
	// OnGroups is g, listing the changes by group or by file, and with
	// regroup, Shift+G, grouping them by what they do.
	OnGroups func(regroup bool)
	// OnFilesByPackage is P, listing the files under their packages or in
	// one list.
	OnFilesByPackage func()
	// OnActivity is A, showing what the team did over time.
	OnActivity func()
	// OnBrowse is B, switching between reviewing and browsing the
	// repository.
	OnBrowse func()
	// OnHistory is L while browsing, the branch's history, and F, the
	// history of the file or folder picked (path true).
	OnHistory func(path bool)
	// OnBlame is b while browsing: the margin of who changed each line.
	OnBlame func()
	// OnMarginHover tells of the margin's run under the mouse, "" when it
	// leaves them; OnMarginClick of a click on one, at a line number.
	OnMarginHover func(key string)
	OnMarginClick func(key string, line int)
	margin        *Margin
	marginFile    *review.File
	marginHover   string
	// Browsing turns the review's keys off: the files shown are read, not
	// reviewed. SourceTag, when set, is what the header says of a file
	// outside the diff in place of "not in the diff".
	Browsing  bool
	SourceTag string
	// Stepper, when set, steps between changes in its own order: n, N, u,
	// Space and x ask it first, and step through the files only when it
	// reports false.
	Stepper func(direction int, unchecked bool) bool
	// OnGroupMark, when set, says how a change shows for the group in
	// focus: a bar beside it, or its code dimmed as outside the group.
	OnGroupMark func(file *review.File, change int) GroupMark
	// OnGroupZoom is - and +: broader groups (-1) or finer (1).
	OnGroupZoom func(direction int)
	// OnGroupOverview is o: every group at a glance, in a modal.
	OnGroupOverview func()
	// scope names the commit reviewed in the header, or "" for the range.
	scope string
	// canBack and canForward say whether there is somewhere to go back
	// and forward to, for the header.
	canBack    bool
	canForward bool
	// reviewPlace is the review file left for a source file, returned to by
	// the review keys; jump marks where navigation landed.
	reviewPlace Place
	jump        jumpMark
	// status is shown at the right of the footer, such as indexing progress.
	status string
}

// Settings shape the view.
type Settings struct {
	Folds    FoldSettings
	TabWidth int
	// Split starts the view in the side-by-side layout.
	Split bool
	// Theme colours the view, and the window around it.
	Theme themes.Theme
}

// DefaultSettings are the view's built-in settings.
var DefaultSettings = Settings{Folds: FoldSettings{Context: 6, Minimum: 4}, TabWidth: 4, Theme: themes.Dark}

// New makes a view over a review. scale multiplies every size, for HiDPI.
func New(reviewed *review.Review, face *text.GoTextFace, scale float64, settings Settings, options ...widget.WidgetOpt) *CodeView {
	view := &CodeView{
		widget:    widget.NewWidget(options...),
		face:      face,
		theme:     settings.Theme,
		scale:     scale,
		folds:     settings.Folds,
		tabWidth:  max(1, settings.TabWidth),
		split:     settings.Split,
		review:    reviewed,
		fileIndex: -1,
		current:   -1,
		Notices:   &notice.Board{},
	}
	view.characterWidth = text.Advance("0", face)
	view.lineHeight = math.Round(face.Size * 1.5)
	metrics := face.Metrics()
	view.textOffset = math.Round((view.lineHeight - (metrics.HAscent + metrics.HDescent)) / 2)
	return view
}

// GetWidget is part of ebitenui's widget interface.
func (view *CodeView) GetWidget() *widget.Widget { return view.widget }

// SetLocation is part of ebitenui's widget interface.
func (view *CodeView) SetLocation(rect image.Rectangle) { view.widget.Rect = rect }

// PreferredSize is part of ebitenui's widget interface; the view wants
// whatever room the layout gives it.
func (view *CodeView) PreferredSize() (int, int) {
	return int(400 * view.scale), int(300 * view.scale)
}

// Validate is part of ebitenui's widget interface.
func (view *CodeView) Validate() {}

// ShowFile switches to the file at index in the review.
func (view *CodeView) ShowFile(index int) {
	if index == view.fileIndex || index < 0 || index >= len(view.review.Files) {
		return
	}
	view.fileIndex = index
	view.showFile(view.review.Files[index])
}

// showFile lays out a file, from the review or a source file, at its top.
func (view *CodeView) showFile(file *review.File) {
	view.file = file
	view.jump = jumpMark{}
	view.clearHover()
	view.segments = make([][]Segment, len(view.file.Diff.Lines))
	view.widths = make([]int, len(view.file.Diff.Lines))
	view.maxWidth = 0
	for lineIndex, line := range view.file.Diff.Lines {
		var spans []syntax.Span
		if view.file.Spans != nil {
			spans = view.file.Spans[lineIndex]
		}
		segments, width := LayoutLine(line.Text, spans, view.tabWidth)
		view.segments[lineIndex] = segments
		view.widths[lineIndex] = width
		view.maxWidth = max(view.maxWidth, width)
	}
	view.words = WordChanges(view.file.Diff.Lines, view.file.Changes)
	view.findMatches()
	view.rebuildRows()
	view.scroll, view.scrollTarget, view.scrollColumn = 0, 0, 0
	view.current = -1
	if len(view.file.Changes) > 0 {
		view.focusChange(0, true)
	}
}

// Review is the review on show.
func (view *CodeView) Review() *review.Review { return view.review }

// File is the file shown, or nil.
func (view *CodeView) File() *review.File { return view.file }

// SetReview replaces the review, as after a reload, keeping the reviewer's
// place: the same file by path (or the one now at its position), the same
// change by identity, else the same scroll position.
func (view *CodeView) SetReview(reviewed *review.Review) {
	path, changeID := "", ""
	previousIndex, scroll := view.fileIndex, view.scroll
	if view.file != nil {
		path = view.file.Diff.Path()
		if view.current >= 0 {
			changeID = view.file.Changes[view.current].ID
		}
	}

	view.review = reviewed
	view.file, view.fileIndex = nil, -1
	view.rows, view.segments, view.words = nil, nil, nil
	if len(reviewed.Files) == 0 {
		return
	}
	index := min(max(previousIndex, 0), len(reviewed.Files)-1)
	for candidate, file := range reviewed.Files {
		if file.Diff.Path() == path {
			index = candidate
			break
		}
	}
	view.ShowFile(index)
	if view.file.Diff.Path() == path {
		view.scroll = view.clampScroll(scroll)
		view.scrollTarget = view.scroll
		view.current = -1
		for candidate, change := range view.file.Changes {
			if change.ID == changeID {
				view.focusChange(candidate, true)
				break
			}
		}
	}
	if view.OnFileShown != nil {
		view.OnFileShown(index)
	}
}

// SetScope names the commit reviewed in the header; "" for the whole range.
func (view *CodeView) SetScope(scope string) { view.scope = scope }

// SetStatus sets the text at the right of the footer; "" clears it.
func (view *CodeView) SetStatus(status string) { view.status = status }

// Status is the status line's text.
func (view *CodeView) Status() string { return view.status }

// FileIndex is the file on show, or -1 for a file outside the diff.
func (view *CodeView) FileIndex() int { return view.fileIndex }

// Current is the change in focus in the file on show, -1 for none.
func (view *CodeView) Current() int { return view.current }

// Refresh lays the file out again, keeping the scroll position, after
// something the rows show has changed, such as a note.
func (view *CodeView) Refresh() {
	if view.file != nil {
		view.rebuildRows()
	}
}

// SetSplit chooses the side-by-side layout, or unified, keeping the line at
// the top of the view in place.
// SetTheme colours the view with theme from the next frame.
func (view *CodeView) SetTheme(theme themes.Theme) {
	view.theme = theme
}

func (view *CodeView) SetSplit(split bool) {
	view.split = split
	if view.file != nil {
		view.relayout()
	}
}

// SetFolds changes how unchanged lines fold, keeping the line at the top
// of the view in place.
func (view *CodeView) SetFolds(folds FoldSettings) {
	view.folds = folds
	if view.file != nil {
		view.relayout()
	}
}

// SetTabWidth changes the columns a tab spans.
func (view *CodeView) SetTabWidth(width int) {
	view.tabWidth = max(1, width)
	if view.file != nil {
		view.relayout()
	}
}

// Split reports whether the reviewer chose the side-by-side layout.
func (view *CodeView) Split() bool { return view.split }

// wrapColumns is how wide notes are wrapped: the code area, less a margin.
func (view *CodeView) wrapColumns() int {
	geometry := view.layout()
	return max(20, int((float64(geometry.body.Max.X)-geometry.codeX)/view.characterWidth)-2)
}

func (view *CodeView) rebuildRows() {
	view.selection, view.selecting = Selection{}, false
	view.splitRows = view.wantSplit()
	view.noteColumns = view.wrapColumns()
	annotations := view.annotations[view.file]
	shown := append(annotatedLines(annotations), rangeLines(view.file)...)
	shown = append(shown, scopeLines(annotations)...)
	view.scopeSlot = scopeSlots(annotations)
	view.rows = AddNotes(view.file, BuildRows(view.file, view.folds, shown...), view.noteColumns, view.tabWidth, view.hiddenNotes[view.file])
	if view.splitRows {
		view.rows = SplitRows(view.rows, view.file.Diff.Lines)
	}
	view.rows = AddRangeNotes(view.rows, view.file.Placed, view.noteColumns, view.tabWidth, view.splitRows, view.rangeStates)
	view.rows = AddOldNotes(view.rows, view.file.Old, view.noteColumns, view.tabWidth)
	view.rows = AddAnnotations(view.rows, annotations, view.isOpen, view.noteColumns, view.tabWidth, view.splitRows)
	view.changeRow = make([]int, len(view.file.Changes))
	for index, change := range view.file.Changes {
		view.changeRow[index] = view.rowOfLine(change.First)
	}
}

// geometry ---------------------------------------------------------------

type layout struct {
	header    image.Rectangle
	body      image.Rectangle
	footer    image.Rectangle
	scrollbar image.Rectangle
	// marginX and marginEnd bound the margin, when one is shown.
	marginX    float64
	marginEnd  float64
	freshX     float64 // centre of the dot marking a fresh change
	checkboxX  float64
	oldNumberX float64 // right edge of the old line number
	newNumberX float64 // right edge of the new line number
	markerX    float64
	codeX      float64
	// codeEnd is the right edge of the code codeX starts: the divider when
	// split, else the body's edge.
	codeEnd float64

	// split places two panes: the old file from leftPaneX, with its number
	// at oldNumberX, marker at markerX and code at codeX; the new file from
	// dividerX, with its number at newNumberX, marker at rightMarkerX and code
	// at rightCodeX.
	split        bool
	leftPaneX    float64
	dividerX     float64
	rightMarkerX float64
	rightCodeX   float64
	// paneColumns is how many columns of code a pane would hold, split or not.
	paneColumns int
}

// minimumPaneColumns is the narrowest pane worth splitting for; below it the
// view shows unified.
const minimumPaneColumns = 60

func (view *CodeView) layout() layout {
	rect := view.widget.Rect
	headerHeight := int(view.lineHeight * 1.6)
	footerHeight := int(view.lineHeight * 1.4)
	scrollbarWidth := int(12 * view.scale)

	var result layout
	result.header = image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+headerHeight)
	result.footer = image.Rect(rect.Min.X, rect.Max.Y-footerHeight, rect.Max.X, rect.Max.Y)
	result.body = image.Rect(rect.Min.X, result.header.Max.Y, rect.Max.X-scrollbarWidth, result.footer.Min.Y)
	result.scrollbar = image.Rect(result.body.Max.X, result.body.Min.Y, rect.Max.X, result.body.Max.Y)

	digits := 3
	if view.file != nil {
		digits = max(digits, len(strconv.Itoa(len(view.file.Diff.Lines))))
	}
	numberWidth := float64(digits) * view.characterWidth
	gap := view.characterWidth
	x := float64(rect.Min.X) + 6*view.scale
	if view.marginShown() {
		result.marginX = x + 6*view.scale
		result.marginEnd = result.marginX + float64(view.margin.Width)*view.characterWidth
		x = result.marginEnd + gap
	}
	result.freshX = x + 4*view.scale
	x += 10 * view.scale
	result.checkboxX = x
	x += view.lineHeight + gap
	result.oldNumberX = x + numberWidth
	x += numberWidth + gap
	result.newNumberX = x + numberWidth
	x += numberWidth + gap
	result.markerX = x
	x += 2 * view.characterWidth
	result.codeX = x
	result.codeEnd = float64(result.body.Max.X)

	paneX := result.checkboxX + view.lineHeight + gap
	paneWidth := (float64(result.body.Max.X) - paneX) / 2
	result.paneColumns = int((paneWidth - numberWidth - gap - 2*view.characterWidth) / view.characterWidth)
	if !view.splitRows {
		return result
	}
	result.split = true
	result.leftPaneX = paneX - gap/2
	result.oldNumberX = paneX + numberWidth
	result.markerX = result.oldNumberX + gap
	result.codeX = result.markerX + 2*view.characterWidth
	result.dividerX = math.Round(paneX + paneWidth)
	result.codeEnd = result.dividerX
	result.newNumberX = result.dividerX + gap + numberWidth
	result.rightMarkerX = result.newNumberX + gap
	result.rightCodeX = result.rightMarkerX + 2*view.characterWidth
	return result
}

// codeAt says which pane's code a screen x is over: right for the new
// file's pane when split, ok false over the gutters. Unified has one pane,
// the left.
func (geometry layout) codeAt(x int) (right bool, ok bool) {
	position := float64(x)
	switch {
	case geometry.split && position >= geometry.rightCodeX:
		return true, true
	case position >= geometry.codeX && position < geometry.codeEnd:
		return false, true
	}
	return false, false
}

// paneCodeX is where the code of a pane starts.
func (geometry layout) paneCodeX(right bool) float64 {
	if right {
		return geometry.rightCodeX
	}
	return geometry.codeX
}

// markPane is the pane a mark made in a pane shows in: either, unified.
func (view *CodeView) markPane(right bool) pane {
	switch {
	case !view.splitRows:
		return bothPanes
	case right:
		return rightPane
	}
	return leftPane
}

// wantSplit reports whether the file on show should be split: the reviewer
// chose split, the file has two sides (not added, deleted, or a source file
// outside the diff), and the panes are wide enough.
func (view *CodeView) wantSplit() bool {
	if !view.split || view.file == nil || view.InSource() {
		return false
	}
	if status := view.file.Diff.Status; status == diff.AddedFile || status == diff.DeletedFile {
		return false
	}
	return view.layout().paneColumns >= minimumPaneColumns
}

// relayout rebuilds the rows after the layout changed, keeping the line at
// the top of the view in place.
func (view *CodeView) relayout() {
	top := -1
	if index := int(view.scroll); index >= 0 && index < len(view.rows) {
		top = view.rows[index].AnyLine()
	}
	view.rebuildRows()
	if top >= 0 {
		view.scroll = view.clampScroll(float64(view.rowOfLine(top)))
		view.scrollTarget = view.scroll
	}
}

func (view *CodeView) visibleRows() float64 {
	return float64(view.layout().body.Dy()) / view.lineHeight
}

// rowAt is the row under a screen y within the body, or -1.
func (view *CodeView) rowAt(y int) int {
	body := view.layout().body
	row := int(view.scroll + float64(y-body.Min.Y)/view.lineHeight)
	if row < 0 || row >= len(view.rows) {
		return -1
	}
	return row
}

func (view *CodeView) clampScroll(value float64) float64 {
	limit := math.Max(0, float64(len(view.rows))-view.visibleRows()+1)
	return math.Max(0, math.Min(value, limit))
}

// navigation -------------------------------------------------------------

// rowOfLine is the row showing line, or the fold hiding it.
func (view *CodeView) rowOfLine(line int) int {
	for index, row := range view.rows {
		if row.Line == line || (view.splitRows && row.Kind == RowLine && row.Right == line) ||
			(row.Kind == RowFold && line >= row.Line && line <= row.FoldEnd) {
			return index
		}
	}
	return 0
}

// focusChange puts change index in focus and scrolls it to a quarter of the
// way down the view, so the code above it is in sight too.
func (view *CodeView) focusChange(index int, instant bool) {
	view.current = index
	row := view.changeRow[index]
	view.scrollTarget = view.clampScroll(float64(row) - math.Floor(view.visibleRows()/4))
	if instant {
		view.scroll = view.scrollTarget
	}
}

// step moves to the next (direction 1) or previous (-1) change, crossing into
// the next file that has changes. With unchecked set it skips checked ones.
func (view *CodeView) step(direction int, unchecked bool) {
	view.returnToReview()
	if view.Stepper != nil && view.Stepper(direction, unchecked) {
		return
	}
	fileIndex, change := view.fileIndex, view.current
	for visited := 0; visited <= len(view.review.Files); {
		file := view.review.Files[fileIndex]
		for change += direction; change >= 0 && change < len(file.Changes); change += direction {
			if !unchecked || !file.Checked[change] {
				view.goTo(fileIndex, change)
				return
			}
		}
		fileIndex = (fileIndex + direction + len(view.review.Files)) % len(view.review.Files)
		visited++
		if direction > 0 {
			change = -1
		} else {
			change = len(view.review.Files[fileIndex].Changes)
		}
	}
}

// ToggleCurrent checks or unchecks the change in focus. Checked, it is
// done with: on to the next unchecked change, as x goes. Unchecked, it
// stays, to be looked at again.
func (view *CodeView) ToggleCurrent() {
	if view.current < 0 {
		return
	}
	checked := !view.file.Checked[view.current]
	view.setChecked(view.current, checked)
	if checked {
		view.step(1, true)
	}
}

// FocusChange shows the review's file at fileIndex with its change in
// focus, as stepping to it does.
func (view *CodeView) FocusChange(fileIndex int, change int) {
	view.returnToReview()
	view.goTo(fileIndex, change)
}

func (view *CodeView) goTo(fileIndex int, change int) {
	if fileIndex != view.fileIndex {
		view.ShowFile(fileIndex)
		if view.OnFileShown != nil {
			view.OnFileShown(fileIndex)
		}
	}
	view.focusChange(change, false)
}

func (view *CodeView) stepFile(direction int) {
	view.returnToReview()
	count := len(view.review.Files)
	if count == 0 {
		return
	}
	index := (view.fileIndex + direction + count) % count
	view.ShowFile(index)
	if view.OnFileShown != nil {
		view.OnFileShown(index)
	}
}

func (view *CodeView) setChecked(change int, checked bool) {
	if view.Browsing || view.file.Checked[change] == checked {
		return // a commit browsed is read, not reviewed
	}
	if err := view.review.SetChecked(view.file, change, checked); err != nil {
		view.Notices.SetProblem("Not saved: " + err.Error())
	} else {
		view.Notices.SetProblem("")
	}
	if view.OnProgress != nil {
		view.OnProgress(view.file)
	}
}

// CheckChanges checks some changes of a file, or unchecks them, with one
// progress event at the end.
func (view *CodeView) CheckChanges(file *review.File, changes []int, checked bool) {
	view.Notices.SetProblem("")
	if err := view.review.SetCheckedMany(file, changes, checked); err != nil {
		view.Notices.SetProblem("Not saved: " + err.Error())
	}
	if view.OnProgress != nil {
		view.OnProgress(file)
	}
}

// CheckFile checks every change of a file, or unchecks every one, with one
// progress event at the end.
func (view *CodeView) CheckFile(file *review.File, checked bool) {
	view.Notices.SetProblem("")
	all := make([]int, len(file.Changes))
	for change := range all {
		all[change] = change
	}
	if err := view.review.SetCheckedMany(file, all, checked); err != nil {
		view.Notices.SetProblem("Not saved: " + err.Error())
	}
	if view.OnProgress != nil {
		view.OnProgress(file)
	}
}

// ToggleFile checks a whole file, or unchecks it when it is all checked.
func (view *CodeView) ToggleFile(file *review.File) {
	if len(file.Changes) == 0 {
		return
	}
	view.CheckFile(file, !file.Done())
}

// toggleAllFolds opens every fold, or closes them all when none is closed.
func (view *CodeView) toggleAllFolds() {
	anyFolded := false
	for _, row := range view.rows {
		if row.Kind == RowFold {
			anyFolded = true
			view.file.Expanded[row.Line] = true
		}
	}
	if !anyFolded {
		clear(view.file.Expanded)
	}
	view.rebuildRows()
	if view.current >= 0 {
		view.focusChange(view.current, true)
	}
}

// input ------------------------------------------------------------------

// Update is part of ebitenui's widget interface.
func (view *CodeView) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	view.Notices.Tick()
	if view.handleMenu() {
		view.noteKey.cancel()
		view.askKey.cancel()
		view.pullListKey.cancel()
		return // the open menu has the mouse and keys
	}
	if !view.Suspended && view.handleFileless() {
		return
	}
	if !view.Browsing {
		view.handlePullListKey()
	}
	if view.file == nil {
		return
	}
	view.handleMenuOpening()
	if view.menu != nil {
		return
	}
	if view.wantSplit() != view.splitRows {
		view.relayout() // the view was resized past the split width
	} else if view.file.NoteCount() > 0 && view.wrapColumns() != view.noteColumns {
		view.rebuildRows() // the view was resized: rewrap the notes
	}
	if !view.Browsing {
		view.handleNoteKey()
		view.handleAskKey()
	}
	if !view.Suspended {
		view.handleKeys()
	}
	view.handleMouse()

	view.scrollTarget = view.clampScroll(view.scrollTarget)
	view.scroll += (view.scrollTarget - view.scroll) * 0.35
	if math.Abs(view.scrollTarget-view.scroll) < 0.01 {
		view.scroll = view.scrollTarget
	}
	view.scrollColumn = max(0, min(view.scrollColumn, view.maxWidth-10))
}

// handleFileless handles the keys that work with no file on show. They come
// before the check for a file: a commit with nothing to show must not trap
// the reviewer in it. It reports whether the commit changed.
func (view *CodeView) handleFileless() bool {
	if typed('B') && view.OnBrowse != nil {
		view.OnBrowse()
		return true
	}
	if view.Browsing {
		// < and > step the commits of the history.
		switch {
		case typed('<') && view.OnStepCommit != nil:
			view.OnStepCommit(-1)
			return true
		case typed('>') && view.OnStepCommit != nil:
			view.OnStepCommit(1)
			return true
		}
		return false
	}
	switch {
	case typed('r') && view.OnReload != nil:
		view.OnReload()
	case typed('i') && view.OnDescription != nil:
		view.OnDescription()
	case typed('d') && view.OnDiscussion != nil:
		view.OnDiscussion()
	case typed('o') && view.OnGroupOverview != nil:
		view.OnGroupOverview()
	case typed('.') && view.OnStepThread != nil:
		view.OnStepThread(1)
	case typed(',') && view.OnStepThread != nil:
		view.OnStepThread(-1)
	case typed('<') && view.OnStepCommit != nil:
		view.OnStepCommit(-1)
		return true
	case typed('>') && view.OnStepCommit != nil:
		view.OnStepCommit(1)
		return true
	}
	return false
}

func (view *CodeView) handleKeys() {
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	page := math.Max(1, view.visibleRows()-3)

	// With Control (or Command) held, letters are shortcuts, not the
	// review keys: Ctrl+X must not mark a change reviewed.
	// + and - are matched by character: they sit on different keys per
	// layout.
	if view.Browsing {
		view.handleBrowseKeys(shift, page)
		return
	}
	if view.OnGroupZoom != nil && (typed('-') || typed('+')) {
		view.OnGroupZoom(map[bool]int{true: -1, false: 1}[typed('-')])
		return
	}
	if typed('/') && view.OnFind != nil {
		view.OnFind()
		return
	}
	// [ and ] come before the Control check: AltGr, which types them on
	// many layouts, reads as Control+Alt on some systems.
	if typed(']') {
		view.StepFile(1)
		return
	}
	if typed('[') {
		view.StepFile(-1)
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		if shift {
			view.FindAgain(-1)
		} else {
			view.FindAgain(1)
		}
		return
	}
	// F7 steps changes, as diff tools do.
	if repeating(ebiten.KeyF7) {
		if shift {
			view.StepChange(-1)
		} else {
			view.StepChange(1)
		}
		return
	}
	// Alt+Left or Backspace goes back, Alt+Right forward; checked before the
	// arrow keys scroll.
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) || (alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft)) {
		if view.OnBack != nil {
			view.OnBack()
		}
		return
	}
	if alt && inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		if view.OnForward != nil {
			view.OnForward()
		}
		return
	}
	if controlPressed() {
		if inpututil.IsKeyJustPressed(ebiten.KeyF) && view.OnFind != nil {
			view.OnFind()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyS) && view.OnSendReview != nil {
			view.OnSendReview()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyC) {
			if shift {
				view.copyChangeMarkdown()
			} else {
				view.copy()
			}
		}
		return
	}

	// j k h l stay physical keys: they are kept for where they sit, not for
	// their letters. The letters named for what they do are matched typed.
	switch {
	case repeating(ebiten.KeyJ), repeating(ebiten.KeyArrowDown):
		view.scrollTarget += 2
	case repeating(ebiten.KeyK), repeating(ebiten.KeyArrowUp):
		view.scrollTarget -= 2
	case repeating(ebiten.KeyPageDown):
		view.scrollTarget += page
	case repeating(ebiten.KeyPageUp):
		view.scrollTarget -= page
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		view.ScrollToTop()
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		view.ScrollToEnd()
	case repeating(ebiten.KeyH), repeating(ebiten.KeyArrowLeft):
		view.scrollColumn -= 4
	case repeating(ebiten.KeyL), repeating(ebiten.KeyArrowRight):
		view.scrollColumn += 4
	case typed('n'):
		view.StepChange(1)
	case typed('N'):
		view.StepChange(-1)
	case typed('u'):
		view.StepUnreviewed()
	case shift && inpututil.IsKeyJustPressed(ebiten.KeySpace):
		view.ToggleFile(view.file)
	case inpututil.IsKeyJustPressed(ebiten.KeySpace):
		view.ToggleCurrent()
	case typed('x'), inpututil.IsKeyJustPressed(ebiten.KeyEnter):
		view.ReviewAndNext()
	case typed('e'):
		view.ToggleAllFolds()
	case typed('t'):
		view.ToggleAllAnnotations()
	case typed('s'):
		view.SetSplit(!view.split)
	case typed('g') && view.OnGroups != nil:
		view.OnGroups(false)
	case typed('G') && view.OnGroups != nil:
		view.OnGroups(true)
	case typed('A') && view.OnActivity != nil:
		view.OnActivity()
	case typed('P') && view.OnFilesByPackage != nil:
		view.OnFilesByPackage()
	case typed('m') && view.OnExport != nil:
		view.OnExport()
	}
}

// ChangeAt is the file on show and the change whose lines or note are at a
// screen point, with ok false when the point is on anything else.
func (view *CodeView) ChangeAt(point image.Point) (*review.File, int, bool) {
	if view.file == nil || !point.In(view.layout().body) {
		return nil, 0, false
	}
	index := view.rowAt(point.Y)
	if index < 0 || view.rows[index].Change < 0 {
		return nil, 0, false
	}
	return view.file, view.rows[index].Change, true
}

// SetSearch searches the file for query, highlights every match and steps
// to the first one at or after the top of the view. An empty query clears
// the search.
func (view *CodeView) SetSearch(query string) {
	view.search = query
	if query != "" {
		view.lastSearch = query
	}
	view.findMatches()
	if view.file == nil || len(view.matches) == 0 {
		return
	}
	line := 0
	if top := int(view.scroll); top < len(view.rows) {
		line = view.rows[top].AnyLine()
	}
	view.currentMatch = NextMatch(view.matches, line, 0, 1)
	view.revealMatch()
}

// StepMatch steps to the next match (direction 1) or the previous (-1),
// wrapping around the file.
func (view *CodeView) StepMatch(direction int) {
	if len(view.matches) == 0 {
		return
	}
	line, offset := 0, 0
	if view.currentMatch >= 0 {
		current := view.matches[view.currentMatch]
		line, offset = current.Line, current.Start
		if direction > 0 {
			offset++
		}
	}
	view.currentMatch = NextMatch(view.matches, line, offset, direction)
	view.revealMatch()
}

// FindAgain steps to the next match (direction 1) or the previous (-1). With
// no search highlighted it brings back the last query first, stepping from
// the top of the view; it does nothing if nothing was ever searched.
func (view *CodeView) FindAgain(direction int) {
	if view.search != "" {
		view.StepMatch(direction)
		return
	}
	if view.lastSearch == "" || view.file == nil {
		return
	}
	view.search = view.lastSearch
	view.findMatches()
	if len(view.matches) == 0 {
		return
	}
	line := 0
	if top := int(view.scroll); top < len(view.rows) {
		line = view.rows[top].AnyLine()
	}
	view.currentMatch = NextMatch(view.matches, line, 0, direction)
	view.revealMatch()
}

// SearchActive reports whether a search is highlighted.
func (view *CodeView) SearchActive() bool { return view.search != "" }

func (view *CodeView) findMatches() {
	view.matches, view.matchesByLine, view.currentMatch = nil, nil, -1
	if view.file == nil || view.search == "" {
		return
	}
	view.matches = FindMatches(view.file.Diff.Lines, view.search)
	view.matchesByLine = map[int][]int{}
	for index, match := range view.matches {
		view.matchesByLine[match.Line] = append(view.matchesByLine[match.Line], index)
	}
}

// revealMatch brings the current match into view, opening the fold that
// hides it if there is one.
func (view *CodeView) revealMatch() {
	if view.currentMatch < 0 {
		return
	}
	match := view.matches[view.currentMatch]
	view.revealAt(match.Line, match.Start)
}

// HasSelection reports whether text is selected.
func (view *CodeView) HasSelection() bool { return !view.selection.Empty() }

// ClearSelection drops the selection.
func (view *CodeView) ClearSelection() { view.selection, view.selecting = Selection{}, false }

// copy hands the selection to the host for the clipboard, or with nothing
// selected the change in focus.
func (view *CodeView) copy() {
	if view.OnCopy == nil {
		return
	}
	if !view.selection.Empty() {
		text := SelectedText(view.rows, view.file.Diff.Lines, view.selection, view.tabWidth)
		view.OnCopy(text, describeLines(text, "selection"))
		return
	}
	if view.current >= 0 {
		change := view.file.Changes[view.current]
		text := ChangeText(view.file.Diff.Lines, change.First, change.Last)
		view.OnCopy(text, describeLines(text, "change"))
	}
}

// copyChangeMarkdown hands the host the change in focus as Markdown — its
// location, the change as a diff, and its note — to paste to the author.
func (view *CodeView) copyChangeMarkdown() {
	if view.OnCopy == nil || view.current < 0 {
		return
	}
	description := "change as Markdown"
	if view.file.Notes[view.current] != "" {
		description = "change and note as Markdown"
	}
	view.OnCopy(export.Change(view.file, view.current), description)
}

func describeLines(text string, what string) string {
	count := strings.Count(text, "\n") + 1
	if count == 1 {
		return what + " (1 line)"
	}
	return fmt.Sprintf("%s (%d lines)", what, count)
}

// controlPressed reports Control, or Command on a Mac.
func controlPressed() bool {
	return ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
}

// positionAt is the caret position under a screen point in the code of a
// pane, clamped to the rows and to column 0, for selecting by dragging.
func (view *CodeView) positionAt(point image.Point, geometry layout, right bool) Position {
	row := int(view.scroll + float64(point.Y-geometry.body.Min.Y)/view.lineHeight)
	row = max(0, min(row, len(view.rows)-1))
	column := view.scrollColumn + int(math.Round((float64(point.X)-geometry.paneCodeX(right))/view.characterWidth))
	return Position{Row: row, Column: max(0, column)}
}

// handleNoteKey opens the note editor when the key that typed c comes up,
// not when it goes down. The character can reach ebitenui a tick after the
// key reads as pressed, so opening sooner let the editor, focused by then,
// catch the "c". By the release it has been delivered, and key repeat has
// stopped. A "c" typed into the editor disarms it, so the editor cannot
// reopen when that key comes up after Enter.
func (view *CodeView) handleNoteKey() {
	if !view.noteKey.update('c', !view.Suspended) || view.Suspended {
		return
	}
	if !view.selection.Empty() && view.OnNoteSelection != nil {
		view.OnNoteSelection()
		return
	}
	if view.current >= 0 && view.OnEditNote != nil {
		view.OnEditNote(view.file, view.current)
	}
}

// handleAskKey opens the AI question when a comes up, for the reason
// handleNoteKey gives.
func (view *CodeView) handleAskKey() {
	if !view.askKey.update('a', !view.Suspended) || view.Suspended || view.OnAsk == nil {
		return
	}
	if view.current < 0 {
		view.Notices.Notify("Put a change in focus (n) to ask about it")
		return
	}
	view.OnAsk(view.file, view.current, view.SelectedText())
}

// handlePullListKey lists pull requests when p comes up, for the reason
// handleNoteKey gives: the list's filter takes the keys. It works with no
// file on show, as when goreview pr starts with no pull request.
func (view *CodeView) handlePullListKey() {
	if view.pullListKey.update('p', !view.Suspended) && !view.Suspended && view.OnPullList != nil {
		view.OnPullList()
	}
}

// SelectedText is the selected code, "" when nothing is selected.
func (view *CodeView) SelectedText() string {
	if view.file == nil {
		return ""
	}
	return SelectedText(view.rows, view.file.Diff.Lines, view.selection, view.tabWidth)
}

func (view *CodeView) handleMouse() {
	geometry := view.layout()
	cursorX, cursorY := ebiten.CursorPosition()
	cursor := image.Pt(cursorX, cursorY)

	if cursor.In(view.widget.Rect) {
		wheelX, wheelY := ebiten.Wheel()
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			wheelX, wheelY = -wheelY, 0
		}
		view.scrollTarget -= wheelY * 3
		view.scrollColumn -= int(math.Round(wheelX * 4))
	}

	// right says which pane the cursor is over, onCode whether it is over
	// code at all.
	right, onCode := geometry.codeAt(cursor.X)
	onCode = onCode && cursor.In(geometry.body)

	// With Ctrl held, the identifier under the mouse is marked when a click
	// would navigate, and the cursor becomes a hand.
	if controlPressed() && !view.selecting && onCode {
		column := view.scrollColumn + int(math.Floor((float64(cursor.X)-geometry.paneCodeX(right))/view.characterWidth))
		view.hoverAt(view.rowAt(cursor.Y), column, right, ebiten.IsKeyPressed(ebiten.KeyShift))
	} else if view.hover.active || view.hover.queryValid {
		view.clearHover()
	}
	if view.hover.active {
		// Every tick: the UI puts the cursor back to the arrow on each
		// update and sets the shape asked for during it.
		input.SetCursorShape(input.CURSOR_POINTER)
	}

	// The mouse's back button goes back, as in a browser.
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButton3) && cursor.In(view.widget.Rect) && view.OnBack != nil {
		view.OnBack()
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButton4) && cursor.In(view.widget.Rect) && view.OnForward != nil {
		view.OnForward()
	}
	if view.handleMarginMouse(cursor, geometry, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)) {
		return // a click on the margin goes to its commit
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		view.selection = Selection{}
		view.jump.active = false
		switch {
		case controlPressed() && onCode:
			// Ctrl+click navigates; it neither selects nor clicks the row.
			column := view.scrollColumn + int(math.Floor((float64(cursor.X)-geometry.paneCodeX(right))/view.characterWidth))
			request, ok := view.requestAt(view.rowAt(cursor.Y), column, right, ebiten.IsKeyPressed(ebiten.KeyShift))
			if view.hover.active {
				// Mark what was clicked: for references it says what the
				// list is of, and going back from any of them marks it again.
				view.jump = view.hover.jumpMark
			}
			if ok && view.OnNavigate != nil {
				view.OnNavigate(request)
			}
		case cursor.In(geometry.scrollbar):
			view.dragging = true
		case cursor.In(geometry.body):
			view.click(cursor, geometry)
			if onCode && len(view.rows) > 0 {
				// A selection keeps to the pane it started in.
				position := view.positionAt(cursor, geometry, right)
				view.selection = Selection{Anchor: position, Head: position, Right: right}
				view.selecting = true
			}
		}
	}
	if view.selecting {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			view.selecting = false
		} else {
			view.selection.Head = view.positionAt(cursor, geometry, view.selection.Right)
			// Dragging past the top or bottom scrolls, faster the further out.
			if cursor.Y < geometry.body.Min.Y {
				view.scrollTarget -= math.Min(3, float64(geometry.body.Min.Y-cursor.Y)/view.lineHeight+0.3)
			} else if cursor.Y >= geometry.body.Max.Y {
				view.scrollTarget += math.Min(3, float64(cursor.Y-geometry.body.Max.Y)/view.lineHeight+0.3)
			}
		}
	}
	if view.dragging {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			view.dragging = false
		} else if geometry.scrollbar.Dy() > 0 {
			fraction := float64(cursorY-geometry.scrollbar.Min.Y) / float64(geometry.scrollbar.Dy())
			view.scrollTarget = fraction*float64(len(view.rows)) - view.visibleRows()/2
			view.scroll = view.clampScroll(view.scrollTarget)
		}
	}
}

func (view *CodeView) click(cursor image.Point, geometry layout) {
	index := view.rowAt(cursor.Y)
	if index < 0 {
		return
	}
	row := view.rows[index]
	if row.Kind == RowFold {
		view.file.Expanded[row.Line] = true
		view.rebuildRows()
		return
	}
	if row.Kind == RowAnnotation {
		view.toggleAnnotation(row)
		return
	}
	if row.Kind == RowRangeNote {
		if view.OnEditRangeNote != nil {
			view.OnEditRangeNote(view.file, row.RangeNote)
		}
		return
	}
	if row.Kind == RowOldNote {
		if view.OnEditOldNote != nil {
			view.OnEditOldNote(view.file, row.OldNote)
		}
		return
	}
	if row.Change < 0 {
		return
	}
	view.current = row.Change
	if row.Kind == RowNote {
		if view.OnEditNote != nil {
			view.OnEditNote(view.file, row.Change)
		}
		return
	}
	if float64(cursor.X) < geometry.checkboxX+view.lineHeight*1.2 {
		view.setChecked(row.Change, !view.file.Checked[row.Change])
	}
}

// repeating reports a key press, repeating while it is held.
func repeating(key ebiten.Key) bool {
	const delay, interval = 18, 3
	duration := inpututil.KeyPressDuration(key)
	return duration == 1 || (duration >= delay && (duration-delay)%interval == 0)
}

// drawing ----------------------------------------------------------------

// Render is part of ebitenui's widget interface.
func (view *CodeView) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	canvas := screen.SubImage(rect).(*ebiten.Image)
	fill(canvas, rect, view.theme.Background)

	geometry := view.layout()
	if view.file == nil {
		view.drawText(canvas, "No changes.", float64(geometry.body.Min.X)+20*view.scale, float64(geometry.body.Min.Y), view.theme.Dim, text.AlignStart)
		return
	}
	view.drawBody(screen, geometry)
	view.drawScrollbar(screen, geometry)
	view.drawHeader(screen, geometry)
	view.drawFooter(screen, geometry)
	view.drawMenu(screen)
}

func (view *CodeView) drawBody(screen *ebiten.Image, geometry layout) {
	body := screen.SubImage(geometry.body).(*ebiten.Image)
	theme := view.theme

	if len(view.rows) == 0 {
		message := "No content changes (a rename or a mode change)."
		if view.file.Diff.Binary {
			message = "Binary file."
		}
		view.drawText(body, message, geometry.codeX, float64(geometry.body.Min.Y)+view.lineHeight, theme.Dim, text.AlignStart)
		return
	}

	first := int(view.scroll)
	last := min(len(view.rows)-1, first+int(view.visibleRows())+1)
	left := float64(geometry.body.Min.X)
	width := float64(geometry.body.Dx())

	for index := first; index <= last; index++ {
		row := view.rows[index]
		top := math.Round(float64(geometry.body.Min.Y) + (float64(index)-view.scroll)*view.lineHeight)

		switch {
		case row.Kind == RowFold:
			fillFloat(body, left, top, width, view.lineHeight, theme.FoldBackground)
			hidden := row.FoldEnd - row.Line + 1
			label := fmt.Sprintf("···  %d unchanged lines  ···", hidden)
			view.drawText(body, label, geometry.codeX, top, theme.Dim, text.AlignStart)
		case row.Kind == RowNote:
			fillFloat(body, left, top, width, view.lineHeight, theme.NoteBackground)
			if row.Change == view.current {
				fillFloat(body, left, top, 4*view.scale, view.lineHeight, theme.Accent)
			}
			if row.NoteFirst {
				labelX := geometry.newNumberX
				if geometry.split {
					labelX = geometry.oldNumberX
				}
				view.drawText(body, "note", labelX, top, theme.Note, text.AlignEnd)
			}
			view.drawText(body, row.Note, geometry.codeX, top, theme.Text, text.AlignStart)
		case row.Kind == RowAnnotation:
			view.drawAnnotationRow(body, geometry, row, left, top, width)
		case row.Kind == RowRangeNote, row.Kind == RowOldNote:
			view.drawRangeNoteRow(body, geometry, row, left, top, width)
		case geometry.split:
			view.drawSplitRow(screen, body, geometry, index, row, top)
		default:
			view.drawUnifiedRow(screen, body, geometry, index, row, top)
		}
	}
	view.drawScopeBoxes(body, geometry)
	if view.marginShown() {
		view.drawMargin(body, geometry, first, last)
	}
}

// lineBackground is the background of a changed line, or nil for an
// unchanged one.
func (view *CodeView) lineBackground(kind diff.LineKind, checked bool) color.Color {
	switch {
	case kind == diff.Added && checked:
		return view.theme.AddedChecked
	case kind == diff.Added:
		return view.theme.AddedBackground
	case kind == diff.Removed && checked:
		return view.theme.RemovedChecked
	case kind == diff.Removed:
		return view.theme.RemovedBackground
	}
	return nil
}

func (view *CodeView) drawMarker(body *ebiten.Image, kind diff.LineKind, x float64, top float64) {
	switch kind {
	case diff.Added:
		view.drawText(body, "+", x, top, view.theme.AddedMarker, text.AlignStart)
	case diff.Removed:
		view.drawText(body, "-", x, top, view.theme.RemovedMarker, text.AlignStart)
	}
}

// drawGutter draws the focus bar, and on a change's first row its checkbox
// and the dot that marks it fresh.
func (view *CodeView) drawGutter(body *ebiten.Image, geometry layout, index int, row Row, top float64, checked bool) {
	if row.Change < 0 {
		return
	}
	if row.Change == view.current {
		fillFloat(body, float64(geometry.body.Min.X), top, 4*view.scale, view.lineHeight, view.theme.Accent)
	}
	if mark := view.groupMark(row.Change); mark.Colour != nil {
		fillFloat(body, float64(geometry.body.Min.X)+5*view.scale, top, 3*view.scale, view.lineHeight, mark.Colour)
	}
	if view.changeRow[row.Change] == index {
		view.drawCheckbox(body, geometry.checkboxX, top, checked)
		if view.file.Fresh[row.Change] {
			radius := float32(math.Max(2, 3*view.scale))
			vector.FillCircle(body, float32(geometry.freshX), float32(top+view.lineHeight/2), radius, view.theme.Fresh, true)
		}
		// A ring, so it shows around the fresh dot as well as alone.
		if mark := view.groupMark(row.Change); mark.Moved && mark.Colour != nil {
			radius := float32(math.Max(3, 5*view.scale))
			vector.StrokeCircle(body, float32(geometry.freshX), float32(top+view.lineHeight/2), radius, float32(math.Max(1, view.scale)), mark.Colour, true)
		}
	}
}

// groupMark is how a change shows for the group in focus; none for no
// change or no group.
func (view *CodeView) groupMark(change int) GroupMark {
	if change < 0 || view.OnGroupMark == nil || view.InSource() {
		return GroupMark{}
	}
	return view.OnGroupMark(view.file, change)
}

func (view *CodeView) drawUnifiedRow(screen *ebiten.Image, body *ebiten.Image, geometry layout, index int, row Row, top float64) {
	line := view.file.Diff.Lines[row.Line]
	checked := row.Change >= 0 && view.file.Checked[row.Change]
	faded := checked || view.groupMark(row.Change).Outside
	if background := view.lineBackground(line.Kind, checked); background != nil {
		fillFloat(body, float64(geometry.body.Min.X), top, float64(geometry.body.Dx()), view.lineHeight, background)
	}
	view.drawGutter(body, geometry, index, row, top, checked)
	if line.Old > 0 {
		view.drawText(body, strconv.Itoa(line.Old), geometry.oldNumberX, top, view.theme.LineNumber, text.AlignEnd)
	}
	if line.New > 0 {
		view.drawText(body, strconv.Itoa(line.New), geometry.newNumberX, top, view.theme.LineNumber, text.AlignEnd)
	}
	view.drawMarker(body, line.Kind, geometry.markerX, top)
	if view.covered(row.Line, "") {
		view.drawRangeBar(body, geometry.markerX, top)
	}
	view.drawScopeBars(body, geometry.codeX, top, row.Line, scopeEither)
	view.drawCode(screen, geometry, false, float64(geometry.body.Max.X), index, row.Line, top, faded)
}

// drawSplitRow draws the old line in the left pane and the new line in the
// right, each with its own number, marker and code; an empty cell is shaded.
func (view *CodeView) drawSplitRow(screen *ebiten.Image, body *ebiten.Image, geometry layout, index int, row Row, top float64) {
	theme := view.theme
	checked := row.Change >= 0 && view.file.Checked[row.Change]
	faded := checked || view.groupMark(row.Change).Outside
	paneLeft := float64(geometry.body.Min.X)
	paneRight := float64(geometry.body.Max.X)

	if row.Line >= 0 {
		if background := view.lineBackground(view.file.Diff.Lines[row.Line].Kind, checked); background != nil {
			fillFloat(body, paneLeft, top, geometry.dividerX-paneLeft, view.lineHeight, background)
		}
	} else {
		fillFloat(body, geometry.leftPaneX, top, geometry.dividerX-geometry.leftPaneX, view.lineHeight, theme.FoldBackground)
	}
	if row.Right >= 0 {
		if background := view.lineBackground(view.file.Diff.Lines[row.Right].Kind, checked); background != nil {
			fillFloat(body, geometry.dividerX, top, paneRight-geometry.dividerX, view.lineHeight, background)
		}
	} else {
		fillFloat(body, geometry.dividerX, top, paneRight-geometry.dividerX, view.lineHeight, theme.FoldBackground)
	}
	fillFloat(body, geometry.dividerX, top, math.Max(1, math.Round(view.scale)), view.lineHeight, theme.HeaderBackground)
	view.drawGutter(body, geometry, index, row, top, checked)

	if row.Line >= 0 {
		line := view.file.Diff.Lines[row.Line]
		view.drawText(body, strconv.Itoa(line.Old), geometry.oldNumberX, top, theme.LineNumber, text.AlignEnd)
		view.drawMarker(body, line.Kind, geometry.markerX, top)
		if view.covered(row.Line, review.SideOld) {
			view.drawRangeBar(body, geometry.markerX, top)
		}
		view.drawScopeBars(body, geometry.codeX, top, row.Line, scopeOld)
		view.drawCode(screen, geometry, false, geometry.dividerX, index, row.Line, top, faded)
	}
	if row.Right >= 0 {
		line := view.file.Diff.Lines[row.Right]
		view.drawText(body, strconv.Itoa(line.New), geometry.newNumberX, top, theme.LineNumber, text.AlignEnd)
		view.drawMarker(body, line.Kind, geometry.rightMarkerX, top)
		if view.covered(row.Right, review.SideNew) {
			view.drawRangeBar(body, geometry.rightMarkerX, top)
		}
		view.drawScopeBars(body, geometry.rightCodeX, top, row.Right, scopeNew)
		view.drawCode(screen, geometry, true, paneRight, index, row.Right, top, faded)
	}
}

// drawCode draws a line's code in a pane, from its code's start to endX,
// clipped there, with its marks: the jump, the hover, search matches and the
// selection, each only in the pane it belongs to. Checked, or outside the
// group in focus, its code fades.
func (view *CodeView) drawCode(screen *ebiten.Image, geometry layout, right bool, endX float64, index int, lineIndex int, top float64, checked bool) {
	theme := view.theme
	codeX := geometry.paneCodeX(right)
	clip := image.Rect(int(codeX), geometry.body.Min.Y, int(endX), geometry.body.Max.Y)
	code := screen.SubImage(clip).(*ebiten.Image)
	line := view.file.Diff.Lines[lineIndex]
	mark := func(start int, end int, colour color.Color) float64 {
		first := ColumnAtOffset(line.Text, start, view.tabWidth)
		last := ColumnAtOffset(line.Text, end, view.tabWidth)
		x := codeX + float64(first-view.scrollColumn)*view.characterWidth
		fillFloat(code, x, top, float64(last-first)*view.characterWidth, view.lineHeight, colour)
		return x
	}

	// Words that changed stand out from the line's own background, until
	// the change is checked and the whole of it fades.
	if !checked {
		wordColour := theme.AddedWord
		if line.Kind == diff.Removed {
			wordColour = theme.RemovedWord
		}
		for _, word := range view.words[lineIndex] {
			mark(word.Start, word.End, wordColour)
		}
	}
	if view.jump.shows(lineIndex, right) {
		mark(view.jump.start, view.jump.end, theme.Jump)
	}
	if view.hover.shows(lineIndex, right) {
		x := mark(view.hover.start, view.hover.end, theme.Hover)
		first := ColumnAtOffset(line.Text, view.hover.start, view.tabWidth)
		last := ColumnAtOffset(line.Text, view.hover.end, view.tabWidth)
		thickness := math.Max(1, math.Round(view.scale))
		fillFloat(code, x, top+view.lineHeight-thickness-math.Round(view.scale), float64(last-first)*view.characterWidth, thickness, theme.Accent)
	}
	for _, matchIndex := range view.matchesByLine[lineIndex] {
		match := view.matches[matchIndex]
		colour := theme.Match
		if matchIndex == view.currentMatch {
			colour = theme.MatchCurrent
		}
		mark(match.Start, match.End, colour)
	}
	if view.selection.Right == right {
		if first, last, ok := view.selection.ColumnsOnRow(index, view.widths[lineIndex]); ok {
			x := codeX + float64(first-view.scrollColumn)*view.characterWidth
			fillFloat(code, x, top, float64(last-first)*view.characterWidth, view.lineHeight, theme.Selection)
		}
	}

	// A theme may colour the text of the words that changed, to read on
	// their highlight.
	var words [][2]int
	if _, _, _, alpha := theme.WordText.RGBA(); !checked && alpha > 0 {
		for _, word := range view.words[lineIndex] {
			words = append(words, [2]int{ColumnAtOffset(line.Text, word.Start, view.tabWidth), ColumnAtOffset(line.Text, word.End, view.tabWidth)})
		}
	}
	lastColumn := view.scrollColumn + int((endX-codeX)/view.characterWidth) + 1
	for _, segment := range view.segments[lineIndex] {
		if segment.Column > lastColumn {
			break
		}
		if segment.Column+len(segment.Text) < view.scrollColumn {
			continue
		}
		colour := theme.Code(segment.Kind, segment.Base)
		style := theme.CodeStyle(segment.Kind, segment.Base)
		if checked {
			colour = theme.Dimmed(colour)
		}
		for _, piece := range splitAtWords(segment, words) {
			x := codeX + float64(piece.Column-view.scrollColumn)*view.characterWidth
			pieceColour := colour
			if piece.inWord {
				pieceColour = theme.WordText
			}
			view.drawStyled(code, piece.Text, x, top, pieceColour, style)
		}
	}
}

// piece is part of a segment, inside a changed word or outside all.
type piece struct {
	Segment
	inWord bool
}

// splitAtWords cuts a segment where it enters or leaves a changed word,
// given as columns from first up to last. A segment holds no tabs, so a
// character is a column.
func splitAtWords(segment Segment, words [][2]int) []piece {
	if len(words) == 0 {
		return []piece{{Segment: segment}}
	}
	inWord := func(column int) bool {
		for _, word := range words {
			if column >= word[0] && column < word[1] {
				return true
			}
		}
		return false
	}
	var pieces []piece
	runes := []rune(segment.Text)
	start := 0
	for index := 1; index <= len(runes); index++ {
		if index < len(runes) && inWord(segment.Column+index) == inWord(segment.Column+start) {
			continue
		}
		pieces = append(pieces, piece{
			Segment: Segment{Column: segment.Column + start, Text: string(runes[start:index]), Kind: segment.Kind, Base: segment.Base},
			inWord:  inWord(segment.Column + start),
		})
		start = index
	}
	return pieces
}

func (view *CodeView) drawCheckbox(destination *ebiten.Image, x float64, top float64, checked bool) {
	size := math.Round(view.lineHeight * 0.7)
	boxX := float32(x + (view.lineHeight-size)/2)
	boxY := float32(top + (view.lineHeight-size)/2)
	side := float32(size)
	stroke := float32(math.Max(1, 1.5*view.scale))
	if checked {
		vector.FillRect(destination, boxX, boxY, side, side, view.theme.Accent, true)
		vector.StrokeLine(destination, boxX+side*0.22, boxY+side*0.52, boxX+side*0.42, boxY+side*0.72, stroke*1.4, view.theme.CheckMark, true)
		vector.StrokeLine(destination, boxX+side*0.42, boxY+side*0.72, boxX+side*0.78, boxY+side*0.3, stroke*1.4, view.theme.CheckMark, true)
		return
	}
	vector.StrokeRect(destination, boxX, boxY, side, side, stroke, view.theme.Text, true)
}

func (view *CodeView) drawScrollbar(screen *ebiten.Image, geometry layout) {
	track := geometry.scrollbar
	fill(screen, track, view.theme.ScrollTrack)
	if len(view.rows) == 0 {
		return
	}
	height := float64(track.Dy())
	rowCount := float64(len(view.rows))
	trackX := float64(track.Min.X)
	trackWidth := float64(track.Dx())

	// One tick per change, so the reviewer sees where the work is and what is left.
	for index, change := range view.file.Changes {
		row := float64(view.changeRow[index])
		top := float64(track.Min.Y) + row/rowCount*height
		tickHeight := math.Max(3*view.scale, float64(change.Last-change.First+1)/rowCount*height)
		colour := view.theme.AddedMarker
		switch {
		case view.file.Checked[index]:
			colour = view.theme.TickChecked
		case view.file.Fresh[index]:
			colour = view.theme.Fresh
		case change.Added == 0:
			colour = view.theme.RemovedMarker
		case change.Removed > 0:
			colour = view.theme.ModifiedMarker
		}
		fillFloat(screen, trackX+2*view.scale, top, trackWidth-4*view.scale, tickHeight, colour)
	}

	thumbTop := float64(track.Min.Y) + view.scroll/rowCount*height
	thumbHeight := math.Min(height, math.Max(12*view.scale, view.visibleRows()/rowCount*height))
	fillFloat(screen, trackX, thumbTop, trackWidth, thumbHeight, view.theme.ScrollThumb)
}

func (view *CodeView) drawHeader(screen *ebiten.Image, geometry layout) {
	header := geometry.header
	fill(screen, header, view.theme.HeaderBackground)
	file := view.file.Diff
	top := float64(header.Min.Y) + (float64(header.Dy())-view.lineHeight)/2
	x := float64(header.Min.X) + 12*view.scale

	if view.scope != "" {
		view.drawText(screen, view.scope, x, top, view.theme.Dim, text.AlignStart)
		x += text.Advance(view.scope, view.face) + 2*view.characterWidth
	}
	if view.InSource() {
		tag := "not in the diff"
		if view.SourceTag != "" {
			tag = view.SourceTag
		}
		view.drawText(screen, tag, x, top, view.theme.Fresh, text.AlignStart)
		x += text.Advance(tag, view.face) - 2*view.characterWidth
	} else {
		view.drawText(screen, file.Status.Letter(), x, top, view.theme.Accent, text.AlignStart)
	}
	name := file.Path()
	if file.Status == diff.Renamed {
		name = file.OldPath + "  ->  " + file.NewPath
	}
	view.drawText(screen, name, x+3*view.characterWidth, top, view.theme.Text, text.AlignStart)
	if generated := view.file.Generated; generated != "" {
		label := "generated"
		if generated != "generated" {
			label = "generated by " + generated
		}
		nameEnd := x + 3*view.characterWidth + text.Advance(name, view.face)
		view.drawText(screen, label, nameEnd+2*view.characterWidth, top, view.theme.Dim, text.AlignStart)
	}

	progress := fmt.Sprintf("%d / %d in file", view.file.Reviewed(), len(view.file.Changes))
	if view.InSource() {
		progress = "read only"
	}
	if view.search != "" {
		switch {
		case len(view.matches) == 0:
			progress = "no matches   " + progress
		case view.currentMatch < 0:
			progress = fmt.Sprintf("%d matches   ", len(view.matches)) + progress
		default:
			progress = fmt.Sprintf("match %d / %d   ", view.currentMatch+1, len(view.matches)) + progress
		}
	}
	if notes := view.file.NoteCount(); notes > 0 {
		progress = fmt.Sprintf("%d %s   ", notes, map[bool]string{true: "note", false: "notes"}[notes == 1]) + progress
	}
	if fresh := view.file.FreshOpen(); fresh > 0 {
		progress = fmt.Sprintf("%d new   ", fresh) + progress
	}
	if layout := view.layoutLabel(); layout != "" {
		progress = layout + "   " + progress
	}
	colour := view.theme.Dim
	if view.file.Done() {
		colour = view.theme.AddedMarker
	}

	// The whole review's progress sits at the far right, the file's before it.
	reviewed, total := view.review.Progress()
	overall := fmt.Sprintf("%d / %d overall", reviewed, total)
	overallColour := view.theme.Text
	if reviewed == total {
		overallColour = view.theme.AddedMarker
	}
	right := float64(header.Max.X) - 12*view.scale
	view.drawText(screen, overall, right, top, overallColour, text.AlignEnd)
	right -= text.Advance(overall, view.face) + 3*view.characterWidth
	view.drawText(screen, progress, right, top, colour, text.AlignEnd)
	var history []string
	if view.canBack {
		history = append(history, "alt+←")
	}
	if view.canForward {
		history = append(history, "alt+→")
	}
	if len(history) > 0 {
		right -= text.Advance(progress, view.face) + 3*view.characterWidth
		view.drawText(screen, strings.Join(history, "   "), right, top, view.theme.Fresh, text.AlignEnd)
	}
}

// layoutLabel names the layout for the header when the reviewer chose split:
// "split", or why this file shows unified when that is not plain to see.
func (view *CodeView) layoutLabel() string {
	switch {
	case !view.split || view.InSource():
		return ""
	case view.splitRows:
		return "split"
	case view.file.Diff.Status == diff.AddedFile || view.file.Diff.Status == diff.DeletedFile:
		return ""
	}
	return "too narrow to split"
}

func (view *CodeView) drawFooter(screen *ebiten.Image, geometry layout) {
	footer := geometry.footer
	fill(screen, footer, view.theme.HeaderBackground)
	top := float64(footer.Min.Y) + (float64(footer.Dy())-view.lineHeight)/2
	switch {
	case view.Notices.Problem() != "":
		view.drawText(screen, view.Notices.Problem(), float64(footer.Min.X)+12*view.scale, top, view.theme.Problem, text.AlignStart)
	case view.Notices.Fresh():
		view.drawText(screen, view.Notices.Notice(), float64(footer.Min.X)+12*view.scale, top, view.theme.Notice, text.AlignStart)
	default:
		limit := float64(footer.Max.X) - 12*view.scale
		if view.status != "" {
			limit -= text.Advance(view.status, view.face) + 3*view.characterWidth
		}
		view.drawHelp(screen, float64(footer.Min.X)+12*view.scale, limit, top)
	}
	if view.status != "" {
		view.drawText(screen, view.status, float64(footer.Max.X)-12*view.scale, top, view.theme.Dim, text.AlignEnd)
	}
}

// GroupMark is how a change shows for the group in focus.
type GroupMark struct {
	// Colour is the bar beside a change in the group; nil for none.
	Colour color.Color
	// Outside fades a change that is not in the group.
	Outside bool
	// Moved rings the change's dot place: the reviewer put it in the group
	// by hand.
	Moved bool
}

// HelpKey is a key and what it does, for the help line in the footer.
type HelpKey struct {
	Key   string
	Label string
}

// help is the footer's keys, most useful first: those that don't fit the
// width are left off the end.
var help = []HelpKey{
	{"n N", "change"}, {"u", "unreviewed"}, {"x", "review+next"}, {"space", "toggle+next"}, {"shift shift", "anything"}, {"?", "keys"}, {"shift+space", "file"},
	{"right-click", "menu"}, {"a", "ask AI"}, {"c", "note"},
	{"/", "find"}, {"< >", "commit"}, {"ctrl+click", "definition"}, {"alt+←", "back"},
	{"g G", "groups"}, {"o", "overview"}, {"- +", "zoom"}, {"m", "export"}, {"e", "folds"}, {"s", "split"}, {"[ ]", "file"}, {"ctrl+q", "quit"},
}

// helpExtraAt is where ExtraHelp goes in the help line: after the review
// keys, before the rest.
const helpExtraAt = 9

// drawHelp draws the keys bright and what they do dim, entries a short gap
// apart, as many as fit before limit.
func (view *CodeView) drawHelp(screen *ebiten.Image, x float64, limit float64, top float64) {
	entries := append(append(append([]HelpKey{}, help[:helpExtraAt]...), view.ExtraHelp...), help[helpExtraAt:]...)
	gap := 2 * view.characterWidth
	for _, entry := range entries {
		keyWidth := text.Advance(entry.Key, view.face)
		width := keyWidth + view.characterWidth + text.Advance(entry.Label, view.face)
		if x+width > limit {
			return
		}
		view.drawText(screen, entry.Key, x, top, view.theme.Text, text.AlignStart)
		view.drawText(screen, entry.Label, x+keyWidth+view.characterWidth, top, view.theme.Dim, text.AlignStart)
		x += width + gap
	}
}

func (view *CodeView) drawText(destination *ebiten.Image, value string, x float64, top float64, colour color.Color, align text.Align) {
	options := &view.drawOptions
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(x), math.Round(top+view.textOffset))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = align
	text.Draw(destination, value, view.face, options)
}

// drawStyled draws code in its style's face. Go Mono's faces share their
// widths, so a style changes no column.
func (view *CodeView) drawStyled(destination *ebiten.Image, value string, x float64, top float64, colour color.Color, style look.Style) {
	options := &view.drawOptions
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(x), math.Round(top+view.textOffset))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = text.AlignStart
	text.Draw(destination, value, view.styledFace(style), options)
}

func fill(destination *ebiten.Image, rect image.Rectangle, colour color.Color) {
	vector.FillRect(destination, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}

func fillFloat(destination *ebiten.Image, x float64, y float64, width float64, height float64, colour color.Color) {
	vector.FillRect(destination, float32(x), float32(y), float32(width), float32(height), colour, false)
}
