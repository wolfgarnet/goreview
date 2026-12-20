package main

import (
	"cmp"
	"errors"
	"fmt"
	stdimage "image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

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

// activityRanges are the ranges offered; their period is the one picked
// beside them (by).
var activityRanges = []activityRange{
	{value: "4", label: "4 weeks", weeks: 4},
	{value: "12", label: "12 weeks", weeks: 12},
	{value: "26", label: "26 weeks", weeks: 26},
	{value: "52", label: "A year", weeks: 52},
}

// activityPeriod is what the activity is counted per.
type activityPeriod struct {
	value  string
	label  string
	period chart.Period
}

var activityPeriods = []activityPeriod{
	{value: "day", label: "Day", period: chart.Day},
	{value: "week", label: "Week", period: chart.Week},
	{value: "month", label: "Month", period: chart.Month},
}

// Defaults: the last 12 weeks, by week, by commits.
const (
	activityDefaultRange   = "12"
	activityDefaultPeriod  = "week"
	activityDefaultMeasure = "commits"
)

// by is the range counted per a period.
func (shown activityRange) by(period chart.Period) activityRange {
	shown.period = period
	return shown
}

// key names the range and its period, as what is read for them is kept:
// a month reaches back further than the range's first week.
func (shown activityRange) key() string {
	return shown.value + " " + shown.period.String()
}

// since is the start of the first period the range shows, whole, the
// current one counted in: the range's first week, or for a year its
// first month, from the start of the period holding it.
func (shown activityRange) since(now time.Time) time.Time {
	start := chart.Week.Start(now).AddDate(0, 0, -7*(shown.weeks-1))
	if shown.weeks >= 52 {
		start = chart.Month.Start(now).AddDate(0, -11, 0)
	}
	return shown.period.Start(start)
}

// noun is the period in words, for titles.
func (shown activityRange) noun() string {
	return shown.period.String()
}

// activityRead is the history read for a range, or why it couldn't be.
type activityRead struct {
	rangeValue string
	// generation is the view's when the read began: one begun before the
	// people changed is dropped.
	generation int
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
	badge   badge
	// generation counts the changes to the people while open.
	generation int
	measure    *dropdown.Dropdown
	span       *widgets.Segmented
	by         *widgets.Segmented
	// layout puts each period's people stacked or side by side.
	layout *widgets.Segmented
	// count shows each period's own, or everything up to it added up.
	count *widgets.Segmented
	open  bool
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
	// sorted is how the people's lines are sorted; nameWidth, the width of
	// their name column.
	sorted    activitySort
	nameWidth int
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
		now: time.Now(), sorted: activityDefaultSort, badge: badge{person: -1},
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
	var periods []widgets.Choice
	for _, period := range activityPeriods {
		periods = append(periods, widgets.Choice{Label: period.label, Value: period.value})
	}
	view.by = app.kit.Segmented(periods, activityDefaultPeriod, func(string) { app.showActivity() })
	view.layout = app.kit.Segmented([]widgets.Choice{
		{Label: "stacked", Value: layoutStacked}, {Label: "side by side", Value: layoutSideBySide},
	}, layoutStacked, func(string) { app.showActivity() })
	view.count = app.kit.Segmented([]widgets.Choice{
		{Label: "per period", Value: countPerPeriod}, {Label: "added up", Value: countAddedUp},
	}, countPerPeriod, func(string) { app.showActivity() })
	switches := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(6),
		widget.GridLayoutOpts.Stretch([]bool{true, false, false, false, false, false}, []bool{false}),
		widget.GridLayoutOpts.Spacing(int(12*scale), 0),
		widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(widgets.EntryPadding * scale), Right: int(widgets.EntryPadding * scale), Top: int(6 * scale), Bottom: int(2 * scale)}),
	)))
	switches.AddChild(view.heading, view.measure.Button(), view.span.Container(), view.by.Container(), view.layout.Container(), view.count.Container())

	view.chart = chart.New(app.kit)
	view.chart.Still = true // switching measures redraws at once
	view.chart.OnLink = app.openActivityLink
	view.people = app.kit.List(0,
		func(entry any) string { return entry.(*activityRow).label },
		func(entry any) { app.pickActivityRow(entry.(*activityRow)) },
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
		line("m measure · r range · b by day, week or month · g stacked or side by side · c per period or added up · s sort · t numbers · ← → ↑ ↓ pick, Enter or a click on a bar says what was done · a click on a person shows only them, a right-click says who they are · A or Escape closes"),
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
	shown := app.activityRange()
	read := view.read[shown.key()]
	if read == nil {
		view.status.Label = "Reading the history of the last " + shown.label + "…"
		if shown.weeks == 52 {
			view.status.Label = "Reading the history of the last year…"
		}
		app.readActivity(shown)
		app.readPulls(shown)
		return
	}
	pulls := view.pulls[shown.key()]
	summary, counted := activitySummary(read, pulls, shown, view.now, view.aliases)
	view.shown = activityShown{summary: summary, commits: read.commits, pulls: counted, since: shown.since(view.now), period: shown.period}
	measure := pickedMeasure(view.measure.Value())
	view.status.Label = activityStatus(read, pulls, summary, shown)
	view.heading.Label = "Activity · HEAD"
	made := activityChart(summary, measure, shown, view.now)
	if view.count.Value() == countAddedUp {
		made = activityAddedUp(summary, measure, shown, view.now)
	}
	if view.layout.Value() == layoutSideBySide {
		// Each person's bar of their own, named under it.
		made.Kind, made.BarNames = chart.Bars, true
	}
	view.chart.SetChart(made)
	app.showActivityRows()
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
// names and addresses on the commits each login wrote, in any of them. A
// commit's author GitHub links to no login is taken as the pull request's
// author: most often it is; where not, their own addresses outvote it.
func activityPulls(pulls []github.PullActivity, identities activity.Identities) []activity.Pull {
	accounts := map[string]*activity.Account{}
	votes := map[string]map[github.CommitAuthor]int{}
	account := func(login github.Login) *activity.Account {
		if accounts[login.Login] == nil {
			accounts[login.Login] = &activity.Account{Login: login.Login}
			votes[login.Login] = map[github.CommitAuthor]int{}
		}
		found := accounts[login.Login]
		found.Bot = found.Bot || login.IsBot
		return found
	}
	for _, pull := range pulls {
		account(pull.Author)
		for _, author := range pull.Authors {
			login := author.Login
			if login == "" {
				login = pull.Author.Login
			}
			account(github.Login{Login: login})
			votes[login][github.CommitAuthor{Name: author.Name, Email: author.Email}]++
		}
	}
	for login, counted := range votes {
		authors := make([]github.CommitAuthor, 0, len(counted))
		for author := range counted {
			authors = append(authors, author)
		}
		// The most written first, as the account is found by its first.
		slices.SortFunc(authors, func(first github.CommitAuthor, second github.CommitAuthor) int {
			return cmp.Or(counted[second]-counted[first], strings.Compare(first.Email, second.Email), strings.Compare(first.Name, second.Name))
		})
		for _, author := range authors {
			accounts[login].Names = append(accounts[login].Names, author.Name)
			accounts[login].Emails = append(accounts[login].Emails, author.Email)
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
	if view.reading[shown.key()] {
		return
	}
	view.reading[shown.key()] = true
	directory := app.activityDirectory()
	patterns := app.settings.Generated
	since := shown.since(view.now)
	aliases := view.aliases
	byAddress := app.settings.Activity.ByAddress
	generation := view.generation
	results := view.results
	go func() {
		read := &activityRead{rangeValue: shown.key(), generation: generation}
		commits, err := activity.Read(directory, activity.Options{
			Since:     since,
			Aliases:   aliases,
			ByAddress: byAddress,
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
	if view.pullsReading[shown.key()] {
		return
	}
	view.pullsReading[shown.key()] = true
	client := github.Client{Program: app.ghProgram, Directory: app.activityDirectory()}
	since := shown.since(view.now)
	results := view.pullsResults
	go func() {
		pulls, err := github.Activity(client, since)
		results <- &pullsRead{rangeValue: shown.key(), pulls: pulls, err: err}
	}()
}

// pollActivity takes in the histories read since the last tick.
func (app *app) pollActivity() {
	view := app.activity
	for {
		select {
		case read := <-view.results:
			if read.generation != view.generation {
				continue // read with the people as they were
			}
			view.read[read.rangeValue] = read
			delete(view.reading, read.rangeValue)
			if read.rangeValue == app.activityRange().key() {
				app.showActivity()
			}
		case pulls := <-view.pullsResults:
			view.pulls[pulls.rangeValue] = pulls
			delete(view.pullsReading, pulls.rangeValue)
			if pulls.rangeValue == app.activityRange().key() && view.read[pulls.rangeValue] != nil {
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
	case !typing && keys.Typed('b'):
		view.by.Step(1)
	case !typing && keys.Typed('g'):
		view.layout.Step(1)
	case !typing && keys.Typed('c'):
		view.count.Step(1)
	case !typing && keys.Typed('s'):
		app.sortActivity((view.sorted.column + 1) % (len(activityMeasures) + 1))
	}
	view.ui.Update()
	app.trackBadge(cursor)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		if person := app.personAt(cursor); person >= 0 {
			app.askWhoIs(person)
		}
	}
}

// drawActivity draws the activity over the window.
func (app *app) drawActivity(screen *ebiten.Image) {
	if app.activityOpen() {
		app.activity.ui.Draw(screen)
		app.drawBadge(screen)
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

// activityRange is the range picked, by the period picked.
func (app *app) activityRange() activityRange {
	view := app.activity
	return pickedRange(view.span.Value()).by(pickedPeriod(view.by.Value()))
}

// pickedPeriod is the period of a switch's value, the default for none.
func pickedPeriod(value string) chart.Period {
	for _, period := range activityPeriods {
		if period.value == value {
			return period.period
		}
	}
	return pickedPeriod(activityDefaultPeriod)
}

// pickedRange is the range of a switch's value, the default for none,
// counted by week until given another period.
func pickedRange(value string) activityRange {
	for _, shown := range activityRanges {
		if shown.value == value {
			return shown.by(chart.Week)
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

// The chart's layouts: each period's people stacked in one bar, or each
// in a bar of their own beside the others.
const (
	layoutStacked    = "stacked"
	layoutSideBySide = "side"
)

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

// How the chart counts: each period's own, or everything from the range's
// start up to it.
const (
	countPerPeriod = "period"
	countAddedUp   = "added"
)

// activityAddedUp is a measure added up period by period over the range:
// every period has each person's total so far, carried through those
// they did nothing in. A bar's link still says what they did in it.
func activityAddedUp(summary activity.Summary, measure activityMeasure, shown activityRange, now time.Time) chart.Chart {
	made := activityChart(summary, measure, shown, now)
	made.Title = measure.title + " per " + shown.noun() + ", added up"
	starts := periodStarts(shown.period, shown.since(now), now)
	for index, person := range summary.People {
		series := chart.Series{Name: person.Name}
		value := 0
		for _, start := range starts {
			if totals, ok := summary.SoFar[person][start]; ok {
				value = measure.of(totals)
			}
			point := chart.Point{Time: start, Y: float64(value)}
			if _, did := summary.ByPeriod[person][start]; did {
				point.Link = activityPointLink(index, start)
			}
			series.Points = append(series.Points, point)
		}
		made.Series[index] = series
	}
	return made
}

// periodStarts are the starts of the periods from one moment's to
// another's, as the summary keys them.
func periodStarts(period chart.Period, from time.Time, to time.Time) []time.Time {
	last := calendarDay(period.Start(to))
	var starts []time.Time
	for current := calendarDay(period.Start(from)); !current.After(last); {
		starts = append(starts, current)
		next := current
		for calendarDay(period.Start(next)).Equal(current) {
			next = next.AddDate(0, 0, 1) // a month is the longest: at most 31 steps
		}
		current = calendarDay(period.Start(next))
	}
	return starts
}

// calendarDay is a moment's day as midnight UTC, as the summary keys its
// periods.
func calendarDay(moment time.Time) time.Time {
	year, month, day := moment.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// The widths of the people's number columns, the gap before each included.
const (
	activityNumber  = 14
	activityMaxName = 28
)

// activitySort is how the people's lines are sorted: by a column, 0 the
// name and from 1 the measures in their order, ascending or not.
type activitySort struct {
	column    int
	ascending bool
}

// activityDefaultSort is the summary's own order: the most active days
// first.
var activityDefaultSort = activitySort{column: 4}

// next is the sort a click on a column makes: the same column turned
// round, or another, names from A and numbers from the most.
func (sorted activitySort) next(column int) activitySort {
	if column == sorted.column {
		return activitySort{column: column, ascending: !sorted.ascending}
	}
	return activitySort{column: column, ascending: column == 0}
}

// activityRows are the people's lines: a heading, then each person's
// totals over the range, sorted; people equal by the sort keep the
// summary's order. It gives the name column's width too, to tell which
// column a click is on.
func activityRows(summary activity.Summary, sorted activitySort, mark func(text string) string) ([]any, int) {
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
	arrow := " ↓"
	if sorted.ascending {
		arrow = " ↑"
	}
	person := "Person"
	if sorted.column == 0 {
		person += arrow
	}
	nameWidth = max(nameWidth, utf8.RuneCountInString(person))
	var headings []string
	for index, measure := range activityMeasures {
		heading := measure.label
		if sorted.column == index+1 {
			heading += arrow
		}
		headings = append(headings, heading)
	}
	order := make([]int, len(summary.People))
	for index := range order {
		order[index] = index
	}
	slices.SortStableFunc(order, func(first int, second int) int {
		var compared int
		if sorted.column == 0 {
			compared = strings.Compare(strings.ToLower(summary.People[first].Name), strings.ToLower(summary.People[second].Name))
		} else {
			of := activityMeasures[sorted.column-1].of
			compared = cmp.Compare(of(summary.Overall[summary.People[first]]), of(summary.Overall[summary.People[second]]))
		}
		if !sorted.ascending {
			compared = -compared
		}
		return compared
	})
	rows := []any{&activityRow{label: mark(row(person, headings)), person: -1}}
	for _, index := range order {
		person := summary.People[index]
		totals := summary.Overall[person]
		var cells []string
		for _, measure := range activityMeasures {
			cells = append(cells, strconv.Itoa(measure.of(totals)))
		}
		rows = append(rows, &activityRow{label: row(names[index], cells), person: index})
	}
	return rows, nameWidth
}

// activityColumnAt is the column at a character of a line: 0 the name,
// from 1 the measures.
func activityColumnAt(character int, nameWidth int) int {
	if character < nameWidth {
		return 0
	}
	return min(len(activityMeasures), (character-nameWidth)/activityNumber+1)
}

// sortActivity sorts the people's lines, as a click on a column's name
// does.
func (app *app) sortActivity(column int) {
	view := app.activity
	view.sorted = view.sorted.next(column)
	app.showActivityRows()
}

// showActivityRows lists the people as sorted.
func (app *app) showActivityRows() {
	view := app.activity
	var rows []any
	rows, view.nameWidth = activityRows(view.shown.summary, view.sorted, app.listMark)
	view.people.SetEntries(rows)
}

// pickActivityRow handles a click on the people's list: on the heading it
// sorts by the column clicked, on a person it shows only them.
func (app *app) pickActivityRow(row *activityRow) {
	if row.person >= 0 {
		app.focusActivityPerson(row.person)
		return
	}
	view := app.activity
	x, _ := ebiten.CursorPosition()
	left := float64(view.people.GetWidget().Rect.Min.X) + widgets.EntryPadding*app.scale
	character := int((float64(x) - left) / text.Advance("x", *app.face))
	app.sortActivity(activityColumnAt(character, view.nameWidth))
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

// badge is the card that says who the person under the mouse is, in the
// people's list or the chart's legend, once the mouse rests on them.
type badge struct {
	person int // -1 for none
	since  time.Time
}

// personBadgeDelay is how long the mouse rests on a person before their
// badge shows.
const personBadgeDelay = 300 * time.Millisecond

// trackBadge notes the person under the mouse, and since when.
func (app *app) trackBadge(cursor stdimage.Point) {
	view := app.activity
	person := app.personAt(cursor)
	if person != view.badge.person {
		view.badge = badge{person: person, since: time.Now()}
	}
}

// personAt is the person under the mouse: a line of the people's list, or
// an entry of the chart's legend, whose series are the people in order;
// -1 for none.
func (app *app) personAt(cursor stdimage.Point) int {
	view := app.activity
	if entry, ok := view.people.EntryAt(cursor.X, cursor.Y); ok {
		return entry.(*activityRow).person
	}
	if !view.chart.TableShown() && cursor.In(view.chart.GetWidget().Rect) {
		return view.chart.LegendHovered()
	}
	return -1
}

// drawBadge draws the badge by the mouse, kept inside the window.
func (app *app) drawBadge(screen *ebiten.Image) {
	view := app.activity
	summary := view.shown.summary
	if view.badge.person < 0 || view.badge.person >= len(summary.People) || time.Since(view.badge.since) < personBadgeDelay {
		return
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		return
	}
	theme := app.kit.Theme
	face := *app.kit.TextFace()
	scale := app.kit.Factor()
	lines := strings.Split(personBadgeText(summary, view.shown.commits, view.badge.person), "\n")
	width := 0.0
	for _, line := range lines {
		advance, _ := text.Measure(line, face, 0)
		width = max(width, advance)
	}
	lineHeight := face.Metrics().HAscent + face.Metrics().HDescent + 2*scale
	padding := 8 * scale
	boxWidth, boxHeight := width+2*padding, float64(len(lines))*lineHeight+2*padding
	x, y := ebiten.CursorPosition()
	left, top := float64(x)+12*scale, float64(y)+20*scale
	bounds := screen.Bounds()
	left = max(0, min(left, float64(bounds.Max.X)-boxWidth))
	if top+boxHeight > float64(bounds.Max.Y) {
		top = float64(y) - boxHeight - 4*scale
	}
	border := float32(max(1, int(scale)))
	vector.FillRect(screen, float32(left), float32(top), float32(boxWidth), float32(boxHeight), theme.Border, false)
	vector.FillRect(screen, float32(left)+border, float32(top)+border, float32(boxWidth)-2*border, float32(boxHeight)-2*border, theme.TooltipBackground, false)
	for index, line := range lines {
		colour := theme.Text
		if index > 0 {
			colour = theme.Dim
		}
		drawText(screen, line, face, left+padding, top+padding+float64(index)*lineHeight, colour)
	}
}

// personBadgeText is who a line's person is: name and address, and the
// other names and addresses their commits were written under; for the
// heading, what a click on it does.
func personBadgeText(summary activity.Summary, commits []activity.Commit, person int) string {
	if person < 0 || person >= len(summary.People) {
		return ""
	}
	who := summary.People[person]
	if who.Email == "" {
		return who.Name + "\nA GitHub account no commit's author matched:\nadd @" + strings.TrimSuffix(who.Name, "[bot]") + " to a person in activity.people"
	}
	lines := []string{who.Name, who.Email}
	var names, addresses []string
	for _, commit := range commits {
		if commit.Author != who {
			continue
		}
		if commit.Named != "" && commit.Named != who.Name && !slices.Contains(names, commit.Named) {
			names = append(names, commit.Named)
		}
		if written := strings.ToLower(commit.Written); written != "" && written != strings.ToLower(who.Email) && !slices.Contains(addresses, written) {
			addresses = append(addresses, written)
		}
	}
	slices.Sort(names)
	slices.Sort(addresses)
	if len(names) > 0 {
		lines = append(lines, "Also named: "+strings.Join(names, ", "))
	}
	if len(addresses) > 0 {
		lines = append(lines, "Also wrote as: "+strings.Join(addresses, ", "))
	}
	return strings.Join(lines, "\n")
}
