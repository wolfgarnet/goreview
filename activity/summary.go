package activity

import (
	"cmp"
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
}

// Summary is the commits counted per person and period.
type Summary struct {
	// People are everyone who committed, the most active days first.
	People []Person
	// Periods are the starts of the periods with a commit, oldest first,
	// as dates in UTC: a period is known by the calendar day it starts
	// on, wherever its commits were made.
	Periods []time.Time
	// ByPeriod are each person's totals per period; a period they did
	// nothing in is absent.
	ByPeriod map[Person]map[time.Time]Totals
	// Overall are each person's totals over every period.
	Overall map[Person]Totals
}

// Summarize counts commits per person and per period, start giving the
// start of the period a moment falls in, as a chart's period does.
func Summarize(commits []Commit, start func(moment time.Time) time.Time) Summary {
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
	for _, commit := range commits {
		period := calendarDay(start(commit.When))
		periods[period] = true
		day := commit.When.Format(time.DateOnly)
		at := key{commit.Author, period}
		if tallies[at] == nil {
			tallies[at] = newTally()
		}
		add(tallies[at], commit, day)
		if overall[commit.Author] == nil {
			overall[commit.Author] = newTally()
		}
		add(overall[commit.Author], commit, day)
	}

	summary := Summary{ByPeriod: map[Person]map[time.Time]Totals{}, Overall: map[Person]Totals{}}
	finish := func(from *tally) Totals {
		totals := from.totals
		totals.Files, totals.ActiveDays = len(from.files), len(from.days)
		return totals
	}
	for at, counted := range tallies {
		if summary.ByPeriod[at.person] == nil {
			summary.ByPeriod[at.person] = map[time.Time]Totals{}
		}
		summary.ByPeriod[at.person][at.period] = finish(counted)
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
			cmp.Compare(first.Name, second.Name),
			cmp.Compare(first.Email, second.Email),
		)
	})
	for period := range periods {
		summary.Periods = append(summary.Periods, period)
	}
	slices.SortFunc(summary.Periods, func(first time.Time, second time.Time) int { return first.Compare(second) })
	return summary
}

// calendarDay is the day a moment falls on where it was made, as midnight
// UTC, so moments in different zones on one day meet.
func calendarDay(moment time.Time) time.Time {
	year, month, day := moment.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
