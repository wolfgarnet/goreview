package activity

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// Totals are what a person did in a period, or over the whole range.
type Totals struct {
	Commits int
	// Lines are added plus removed, generated files left out.
	Lines int
	// Files are the distinct files touched, generated ones left out.
	Files int
	// ActiveDays are the days with a commit, by the author's calendar.
	ActiveDays int
	// Opened and Merged are the pull requests the person opened, and of
	// theirs merged; Reviews, the reviews they gave on others'.
	Opened  int
	Merged  int
	Reviews int
}

// Summary is the commits, pull requests and reviews counted per person
// and period.
type Summary struct {
	// People are everyone who did anything, the most active days first.
	People []Person
	// Periods are the starts of the periods with anything in, oldest first,
	// as dates in UTC: a period is known by the calendar day it starts
	// on, wherever its commits were made.
	Periods []time.Time
	// ByPeriod are each person's totals per period; a period they did
	// nothing in is absent.
	ByPeriod map[Person]map[time.Time]Totals
	// Overall are each person's totals over every period.
	Overall map[Person]Totals
	// SoFar are each person's totals from the start up to and including
	// each of Periods, theirs or not: files and days counted once however
	// many periods they come up in.
	SoFar map[Person]map[time.Time]Totals
}

// Summarize counts commits, and pull requests opened, merged and reviewed
// since a moment, per person and per period, start giving the start of
// the period a moment falls in, as a chart's period does. A pull request
// opened before since counts only what happened to it after. A review of
// one's own pull request is no review.
func Summarize(commits []Commit, pulls []Pull, since time.Time, start func(moment time.Time) time.Time) Summary {
	type key struct {
		person Person
		period time.Time
	}
	type tally struct {
		totals Totals
		files  map[string]bool
		days   map[string]bool
	}
	tallies := map[key]*tally{}
	overall := map[Person]*tally{}
	add := func(into *tally, commit Commit, day string) {
		into.totals.Commits++
		into.totals.Lines += commit.Lines()
		for _, file := range commit.Files {
			if !file.Generated {
				into.files[file.Path] = true
			}
		}
		into.days[day] = true
	}
	newTally := func() *tally { return &tally{files: map[string]bool{}, days: map[string]bool{}} }

	periods := map[time.Time]bool{}
	// at is the tally of a person in the period of a moment, and over the
	// whole range.
	at := func(person Person, moment time.Time) (*tally, *tally) {
		period := calendarDay(start(moment))
		periods[period] = true
		place := key{person, period}
		if tallies[place] == nil {
			tallies[place] = newTally()
		}
		if overall[person] == nil {
			overall[person] = newTally()
		}
		return tallies[place], overall[person]
	}
	for _, pull := range pulls {
		if !pull.Opened.Before(since) {
			inPeriod, whole := at(pull.Author, pull.Opened)
			inPeriod.totals.Opened++
			whole.totals.Opened++
		}
		if !pull.Merged.IsZero() && !pull.Merged.Before(since) {
			inPeriod, whole := at(pull.Author, pull.Merged)
			inPeriod.totals.Merged++
			whole.totals.Merged++
		}
		for _, review := range pull.Reviews {
			if review.Reviewer == pull.Author || review.When.Before(since) {
				continue
			}
			inPeriod, whole := at(review.Reviewer, review.When)
			inPeriod.totals.Reviews++
			whole.totals.Reviews++
		}
	}
	for _, commit := range commits {
		day := commit.When.Format(time.DateOnly)
		inPeriod, whole := at(commit.Author, commit.When)
		add(inPeriod, commit, day)
		add(whole, commit, day)
	}

	summary := Summary{ByPeriod: map[Person]map[time.Time]Totals{}, Overall: map[Person]Totals{}}
	finish := func(from *tally) Totals {
		totals := from.totals
		totals.Files, totals.ActiveDays = len(from.files), len(from.days)
		return totals
	}
	for place, counted := range tallies {
		if summary.ByPeriod[place.person] == nil {
			summary.ByPeriod[place.person] = map[time.Time]Totals{}
		}
		summary.ByPeriod[place.person][place.period] = finish(counted)
	}
	for person, counted := range overall {
		summary.Overall[person] = finish(counted)
		summary.People = append(summary.People, person)
	}
	slices.SortFunc(summary.People, func(first Person, second Person) int {
		firstTotals, secondTotals := summary.Overall[first], summary.Overall[second]
		return cmp.Or(
			cmp.Compare(secondTotals.ActiveDays, firstTotals.ActiveDays),
			cmp.Compare(secondTotals.Commits, firstTotals.Commits),
			cmp.Compare(secondTotals.Opened+secondTotals.Reviews, firstTotals.Opened+firstTotals.Reviews),
			cmp.Compare(first.Name, second.Name),
			cmp.Compare(first.Email, second.Email),
		)
	})
	for period := range periods {
		summary.Periods = append(summary.Periods, period)
	}
	slices.SortFunc(summary.Periods, func(first time.Time, second time.Time) int { return first.Compare(second) })
	summary.SoFar = map[Person]map[time.Time]Totals{}
	for _, person := range summary.People {
		running := newTally()
		summary.SoFar[person] = map[time.Time]Totals{}
		for _, period := range summary.Periods {
			if counted := tallies[key{person, period}]; counted != nil {
				running.totals = running.totals.plus(counted.totals)
				maps.Copy(running.files, counted.files)
				maps.Copy(running.days, counted.days)
			}
			summary.SoFar[person][period] = finish(running)
		}
	}
	return summary
}

// plus is two totals added, but for the files and days, which are counted
// from their sets.
func (totals Totals) plus(other Totals) Totals {
	totals.Commits += other.Commits
	totals.Lines += other.Lines
	totals.Opened += other.Opened
	totals.Merged += other.Merged
	totals.Reviews += other.Reviews
	return totals
}

// calendarDay is the day a moment falls on where it was made, as midnight
// UTC, so moments in different zones on one day meet.
func calendarDay(moment time.Time) time.Time {
	year, month, day := moment.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
