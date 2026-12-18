package main

import (
	"errors"
	"fmt"
	stdimage "image"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/dropdown"
	"github.com/wolfgarnet/pixframe/keys"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/widgets"

	"github.com/wolfgarnet/goreview/activity"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/session"
)

// activityMeasure is what the activity chart counts.
type activityMeasure struct {
	value string
	label string
	// title says what the chart shows, per period: "Commits per week".
	title string
	of    func(totals activity.Totals) int
}

var activityMeasures = []activityMeasure{
	{value: "commits", label: "Commits", title: "Commits", of: func(totals activity.Totals) int { return totals.Commits }},
	{value: "lines", label: "Lines", title: "Lines changed (added + removed, generated files left out)", of: func(totals activity.Totals) int { return totals.Lines }},
	{value: "files", label: "Files", title: "Files touched", of: func(totals activity.Totals) int { return totals.Files }},
	{value: "days", label: "Active days", title: "Active days (days with a commit)", of: func(totals activity.Totals) int { return totals.ActiveDays }},
	{value: "opened", label: "Opened", title: "Pull requests opened", of: func(totals activity.Totals) int { return totals.Opened }},
	{value: "merged", label: "Merged", title: "Pull requests merged, by their author", of: func(totals activity.Totals) int { return totals.Merged }},
	{value: "reviews", label: "Reviews", title: "Reviews given on others' pull requests", of: func(totals activity.Totals) int { return totals.Reviews }},
}

// activityRange is how far back the activity reaches, and by which period
// it is counted.
type activityRange struct {
	value  string
	label  string
	weeks  int
	period chart.Period
}

var activityRanges = []activityRange{
	{value: "4", label: "4 weeks", weeks: 4, period: chart.Week},
	{value: "12", label: "12 weeks", weeks: 12, period: chart.Week},
	{value: "26", label: "26 weeks", weeks: 26, period: chart.Week},
	// A year of weeks is too many bars to read: months.
	{value: "52", label: "A year", weeks: 52, period: chart.Month},
}

// Defaults: the last 12 weeks, by commits.
const (
	activityDefaultRange   = "12"
	activityDefaultMeasure = "commits"
)

// since is the start of the first period the range shows, the current
// one counted in.
func (shown activityRange) since(now time.Time) time.Time {
	if shown.period == chart.Month {
		return chart.Month.Start(now).AddDate(0, -(shown.weeks/52*12 - 1), 0)
	}
	return chart.Week.Start(now).AddDate(0, 0, -7*(shown.weeks-1))
}

// noun is the period in words, for titles.
func (shown activityRange) noun() string {
	if shown.period == chart.Month {
		return "month"
	}
	return "week"
}

// activityRead is the history read for a range, or why it couldn't be.
type activityRead struct {
	rangeValue string
	commits    []activity.Commit
	err        error
}

// pullsRead are the pull requests read for a range, or why they couldn't
// be.
type pullsRead struct {
	rangeValue string
	pulls      []github.PullActivity
	err        error
}

// activityView shows what the team did over time, in a modal over the
// window: a chart per period split by person, and each person's totals.
// The history is read in the background, once per range while it is open.
type activityView struct {
	ui      *ebitenui.UI
	page    *widget.Container
	heading *widget.Text
	status  *widget.Text
	chart   *chart.View
	people  *widget.List
	measure *dropdown.Dropdown
	span    *widgets.Segmented
	open    bool
	// opening says it opened this tick, so the key that opened it doesn't
	// close it.
	opening bool
	// read are the histories read, by range; reading, the ranges under
	// way; results, where they arrive.
	read    map[string]*activityRead
	reading map[string]bool
	results chan *activityRead
	// pulls, pullsReading and pullsResults are the same for pull requests.
	pulls        map[string]*pullsRead
	pullsReading map[string]bool
	pullsResults chan *pullsRead
	// now is the time the view opened at: every range counts back from
	// it, so switching doesn't move the periods.
	now time.Time
	// aliases make one person of several, from the settings at opening.
	aliases activity.Aliases
	// shown is what the chart shows, to say what a bar holds.
	shown activityShown
}

// activityRow is a line of the people's list: a person's place among the
// people, -1 for the heading.
type activityRow struct {
	label  string
	person int
}

// openActivity shows the activity of the history under review; with it
// open, it closes it.
func (app *app) openActivity() {
	if app.activityOpen() {
		app.activity.open = false
		return
	}
	theme := app.theme
	scale := app.scale
	face := app.face
	view := &activityView{
		read: map[string]*activityRead{}, reading: map[string]bool{}, results: make(chan *activityRead, len(activityRanges)),
		pulls: map[string]*pullsRead{}, pullsReading: map[string]bool{}, pullsResults: make(chan *pullsRead, len(activityRanges)),
		now: time.Now(),
	}
	// The settings were checked as they were read: they parse.
	view.aliases, _ = activity.ParseAliases(app.settings.Activity.People)
	padding := &widget.Insets{Left: int(widgets.EntryPadding * scale), Right: int(widgets.EntryPadding * scale), Top: int(4 * scale), Bottom: int(4 * scale)}
	line := func(label string) *widget.Text {
		return widget.NewText(widget.TextOpts.Text(label, face, theme.Dim), widget.TextOpts.Padding(padding))
	}
	view.heading = widget.NewText(widget.TextOpts.Text("Activity", face, theme.Text), widget.TextOpts.Padding(padding))
	view.status = line("")

	var measures, ranges []widgets.Choice
	for _, measure := range activityMeasures {
		measures = append(measures, widgets.Choice{Label: measure.label, Value: measure.value})
	}
	for _, shown := range activityRanges {
		ranges = append(ranges, widgets.Choice{Label: shown.label, Value: shown.value})
	}
	view.measure = app.popup.Dropdown("", measures, activityDefaultMeasure, func(string) { app.showActivity() })
	view.span = app.kit.Segmented(ranges, activityDefaultRange, func(string) { app.showActivity() })
	switches := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(3),
		widget.GridLayoutOpts.Stretch([]bool{true, false, false}, []bool{false}),
		widget.GridLayoutOpts.Spacing(int(12*scale), 0),
		widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(widgets.EntryPadding * scale), Right: int(widgets.EntryPadding * scale), Top: int(6 * scale), Bottom: int(2 * scale)}),
	)))
	switches.AddChild(view.heading, view.measure.Button(), view.span.Container())

	view.chart = chart.New(app.kit)
	view.chart.Still = true // switching measures redraws at once
	view.chart.OnLink = app.openActivityLink
	view.people = app.kit.List(0,
		func(entry any) string { return entry.(*activityRow).label },
		func(entry any) { app.focusActivityPerson(entry.(*activityRow).person) },
		widget.ListOpts.EntryProcessBBCode(true),
	)
	peopleBox := &widgets.FixedHeight{
		Container: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		))),
		Height: int(150 * scale),
	}
	peopleBox.AddChild(view.people)

	view.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			// The switches, what is shown, the chart, the people, the keys.
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, true, false, false}),
		)),
	)
	view.page.AddChild(
		switches,
		view.status,
		view.chart,
		peopleBox,
		line("m measure · r range · t numbers · ← → ↑ ↓ pick, Enter or a click on a bar says what was done · a click on a person shows only them · A or Escape closes"),
	)
	view.ui = app.kit.WindowModal(view.page)
	view.open, view.opening = true, true
	app.activity = view
	app.showActivity()
}

// activityOpen says whether the activity is on show.
func (app *app) activityOpen() bool {
	return app.activity != nil && app.activity.open
}

// activityDirectory is the repository whose history is read.
func (app *app) activityDirectory() string {
	if root := app.repositoryRoot(); root != "" {
		return root
	}
	return app.loader.Directory
}

// showActivity shows the measure and range picked, reading the range's
// history first if it isn't read yet.
func (app *app) showActivity() {
	view := app.activity
	shown := pickedRange(view.span.Value())
	read := view.read[shown.value]
	if read == nil {
		view.status.Label = "Reading the history of the last " + shown.label + "…"
		if shown.weeks == 52 {
			view.status.Label = "Reading the history of the last year…"
		}
		app.readActivity(shown)
		app.readPulls(shown)
		return
	}
	pulls := view.pulls[shown.value]
	summary, counted := activitySummary(read, pulls, shown, view.now, view.aliases)
	view.shown = activityShown{summary: summary, commits: read.commits, pulls: counted, since: shown.since(view.now), period: shown.period}
	measure := pickedMeasure(view.measure.Value())
	view.status.Label = activityStatus(read, pulls, summary, shown)
	view.heading.Label = "Activity · HEAD"
	view.chart.SetChart(activityChart(summary, measure, shown, view.now))
	view.people.SetEntries(activityRows(summary, app.listMark))
}

// activitySummary counts what was read for a range: the commits, and the
// pull requests once read, bots left out. It gives the pull requests as
// counted, their people joined to the history's.
func activitySummary(read *activityRead, pulls *pullsRead, shown activityRange, now time.Time, aliases activity.Aliases) (activity.Summary, []activity.Pull) {
	var counted []activity.Pull
	if pulls != nil && pulls.err == nil {
		counted = activityPulls(pulls.pulls, activity.NewIdentities(read.commits, aliases))
	}
	summary := activity.Summarize(read.commits, counted, shown.since(now), shown.period.Start)
	people := summary.People[:0:0]
	for _, person := range summary.People {
		if !person.Bot() {
			people = append(people, person)
		}
	}
	summary.People = people
	return summary, counted
}

// activityPulls are pull requests as the activity counts them, their
// authors and reviewers joined to the people of the history: by the
// names and addresses on the commits each login wrote, in any of them.
func activityPulls(pulls []github.PullActivity, identities activity.Identities) []activity.Pull {
	accounts := map[string]*activity.Account{}
	account := func(login github.Login) *activity.Account {
		if accounts[login.Login] == nil {
			accounts[login.Login] = &activity.Account{Login: login.Login}
		}
		found := accounts[login.Login]
		found.Bot = found.Bot || login.IsBot
		return found
	}
	for _, pull := range pulls {
		account(pull.Author)
		for _, author := range pull.Authors {
			if author.Login == "" {
				continue
			}
			found := account(github.Login{Login: author.Login})
			found.Names = append(found.Names, author.Name)
			found.Emails = append(found.Emails, author.Email)
		}
	}
	person := func(login github.Login) activity.Person { return identities.Person(*account(login)) }
	counted := make([]activity.Pull, 0, len(pulls))
	for _, pull := range pulls {
		made := activity.Pull{Number: pull.Number, Title: pull.Title, URL: pull.URL, State: pull.State,
			Author: person(pull.Author), Opened: pull.CreatedAt, Merged: pull.MergedAt}
		for _, review := range pull.Reviews {
			// A review still pending isn't given yet.
			if review.State == "PENDING" || review.SubmittedAt.IsZero() {
				continue
			}
			made.Reviews = append(made.Reviews, activity.Review{Reviewer: person(review.Author), When: review.SubmittedAt})
		}
		counted = append(counted, made)
	}
	return counted
}

// readActivity reads a range's history in the background, once.
func (app *app) readActivity(shown activityRange) {
	view := app.activity
	if view.reading[shown.value] {
		return
	}
	view.reading[shown.value] = true
	directory := app.activityDirectory()
	patterns := app.settings.Generated
	since := shown.since(view.now)
	aliases := view.aliases
	results := view.results
	go func() {
		read := &activityRead{rangeValue: shown.value}
		commits, err := activity.Read(directory, activity.Options{
			Since:   since,
			Aliases: aliases,
			Generated: func(paths []string) map[string]bool {
				return session.GeneratedByName(directory, paths, patterns)
			},
		})
		read.commits, read.err = commits, err
		results <- read
	}()
}

// readPulls reads a range's pull requests in the background, once.
func (app *app) readPulls(shown activityRange) {
	view := app.activity
	if view.pullsReading[shown.value] {
		return
	}
	view.pullsReading[shown.value] = true
	client := github.Client{Program: app.ghProgram, Directory: app.activityDirectory()}
	since := shown.since(view.now)
	results := view.pullsResults
	go func() {
		pulls, err := github.Activity(client, since)
		results <- &pullsRead{rangeValue: shown.value, pulls: pulls, err: err}
	}()
}

// pollActivity takes in the histories read since the last tick.
func (app *app) pollActivity() {
	view := app.activity
	for {
		select {
		case read := <-view.results:
			view.read[read.rangeValue] = read
			delete(view.reading, read.rangeValue)
			if read.rangeValue == view.span.Value() {
				app.showActivity()
			}
		case pulls := <-view.pullsResults:
			view.pulls[pulls.rangeValue] = pulls
			delete(view.pullsReading, pulls.rangeValue)
			if pulls.rangeValue == view.span.Value() && view.read[pulls.rangeValue] != nil {
				app.showActivity()
			}
		default:
			return
		}
	}
}

// updateActivity runs while the activity is the top overlay.
func (app *app) updateActivity() {
	view := app.activity
	opening := view.opening
	view.opening = false
	app.pollActivity()
	cursor := stdimage.Pt(ebiten.CursorPosition())
	outside := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !cursor.In(view.page.GetWidget().Rect)
	// The numbers' table owns the letters, m marking rows.
	typing := view.chart.Typing() || view.chart.TableShown()
	switch {
	case opening:
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		if !view.chart.Escape() {
			view.open = false
		}
		return
	case outside, !view.chart.Typing() && keys.Typed('A'):
		view.open = false
		return
	case !typing && keys.Typed('m'):
		view.measure.Pick(nextMeasure(view.measure.Value()))
	case !typing && keys.Typed('r'):
		view.span.Step(1)
	}
	view.ui.Update()
}

// drawActivity draws the activity over the window.
func (app *app) drawActivity(screen *ebiten.Image) {
	if app.activityOpen() {
		app.activity.ui.Draw(screen)
	}
}

// pickedMeasure is the measure of a switch's value, the first for none.
func pickedMeasure(value string) activityMeasure {
	for _, measure := range activityMeasures {
		if measure.value == value {
			return measure
		}
	}
	return activityMeasures[0]
}

// nextMeasure is the measure after one, round to the first.
func nextMeasure(value string) string {
	for index, measure := range activityMeasures {
		if measure.value == value {
			return activityMeasures[(index+1)%len(activityMeasures)].value
		}
	}
	return activityMeasures[0].value
}

// pickedRange is the range of a switch's value, the default for none.
func pickedRange(value string) activityRange {
	for _, shown := range activityRanges {
		if shown.value == value {
			return shown
		}
	}
	return pickedRange(activityDefaultRange)
}

// activityStatus says what was read, or why nothing was: the commits,
// then the pull requests.
func activityStatus(read *activityRead, pulls *pullsRead, summary activity.Summary, shown activityRange) string {
	label := "the last " + shown.label
	if shown.weeks == 52 {
		label = "the last year"
	}
	if read.err != nil {
		return "Can't read the history: " + read.err.Error()
	}
	people := plural(len(summary.People), "person")
	if len(summary.People) != 1 {
		people = fmt.Sprintf("%d people", len(summary.People))
	}
	commits := fmt.Sprintf("%s in %s", plural(len(read.commits), "commit"), label)
	if len(read.commits) == 0 {
		commits = "No commits in " + label
	}
	switch {
	case pulls == nil:
		return commits + " · reading the pull requests…"
	case errors.Is(pulls.err, github.ErrNoGH):
		return commits + " · no pull requests: gh is not installed"
	case pulls.err != nil:
		return commits + " · no pull requests: " + pulls.err.Error()
	}
	note := ""
	if len(pulls.pulls) >= github.ActivityLimit {
		note = fmt.Sprintf(" (the latest %d)", github.ActivityLimit)
	}
	return fmt.Sprintf("%s · %s%s · by %s, merges and bots left out", commits, plural(len(pulls.pulls), "pull request"), note, people)
}

// activityChart is a measure per period, a stack per person, over the
// whole range: periods with nothing in them show, as gaps.
func activityChart(summary activity.Summary, measure activityMeasure, shown activityRange, now time.Time) chart.Chart {
	made := chart.Chart{
		Kind:   chart.StackedBars,
		Title:  measure.title + " per " + shown.noun(),
		YLabel: measure.label,
		X:      chart.Times,
		Period: shown.period,
		Format: func(value float64) string { return strconv.Itoa(int(math.Round(value))) },
	}
	for index, person := range summary.People {
		series := chart.Series{Name: person.Name}
		for period, totals := range summary.ByPeriod[person] {
			series.Points = append(series.Points, chart.Point{Time: period, Y: float64(measure.of(totals)), Link: activityPointLink(index, period)})
		}
		made.Series = append(made.Series, series)
	}
	if len(made.Series) > 0 {
		// Zeros at both ends, so the range shows whole.
		ends := []chart.Point{{Time: calendarDay(shown.since(now))}, {Time: calendarDay(shown.period.Start(now))}}
		made.Series[0].Points = append(made.Series[0].Points, ends...)
	}
	return made
}

// calendarDay is a moment's day as midnight UTC, as the summary keys its
// periods.
func calendarDay(moment time.Time) time.Time {
	year, month, day := moment.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// The widths of the people's number columns, the gap before each included.
const (
	activityNumber  = 12
	activityMaxName = 28
)

// activityRows are the people's lines: a heading, then each person's
// totals over the range, in the summary's order.
func activityRows(summary activity.Summary, mark func(text string) string) []any {
	// A name is anyone's text: what reads as a colour tag stays text.
	// Escaped before measured, so the columns line up after it.
	names := make([]string, len(summary.People))
	nameWidth := len("Person")
	for index, person := range summary.People {
		names[index] = markdown.Text(person.Name, "")
		nameWidth = max(nameWidth, min(activityMaxName, utf8.RuneCountInString(names[index])))
	}
	row := func(name string, cells []string) string {
		var line strings.Builder
		line.WriteString(fitName(name, nameWidth))
		for _, cell := range cells {
			line.WriteString(fmt.Sprintf("%*s", activityNumber, cell))
		}
		return line.String()
	}
	var headings []string
	for _, measure := range activityMeasures {
		headings = append(headings, measure.label)
	}
	rows := []any{&activityRow{label: mark(row("Person", headings)), person: -1}}
	for index, person := range summary.People {
		totals := summary.Overall[person]
		var cells []string
		for _, measure := range activityMeasures {
			cells = append(cells, strconv.Itoa(measure.of(totals)))
		}
		rows = append(rows, &activityRow{label: row(names[index], cells), person: index})
	}
	return rows
}

// fitName pads or cuts a name to width characters.
func fitName(name string, width int) string {
	runes := []rune(name)
	if len(runes) > width {
		return string(runes[:width-1]) + "…"
	}
	return name + strings.Repeat(" ", width-len(runes))
}

// focusActivityPerson shows only a person's series in the chart, or
// everyone's again when theirs is the only one shown. The heading, -1,
// shows everyone.
func (app *app) focusActivityPerson(person int) {
	view := app.activity
	series := view.chart.Chart().Series
	target := -1
	if person >= 0 && person < len(view.shown.summary.People) {
		name := view.shown.summary.People[person].Name
		for index, one := range series {
			if one.Name == name && !one.Rest {
				target = index
			}
		}
	}
	alone := target >= 0 && !view.chart.Hidden(target)
	for index := range series {
		if index != target && !view.chart.Hidden(index) {
			alone = false
		}
	}
	for index := range series {
		view.chart.SetHidden(index, target >= 0 && !alone && index != target)
	}
}
