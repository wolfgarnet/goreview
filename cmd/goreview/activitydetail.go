package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/detail"

	"github.com/wolfgarnet/goreview/activity"
)

// The kinds of link the activity has.
const (
	// linkActivity is a person's bar in a period: "<person> <period>", the
	// person's place among the people and the period's start in Unix
	// seconds.
	linkActivity = "activity"
	// linkActivityCommit opens a commit for review; its ID is the hash.
	linkActivityCommit = "activity commit"
	// linkActivityPull opens a pull request; its ID is the number.
	linkActivityPull = "activity pull"
)

// activityDetailMost is the most commits, pull requests or reviews a
// detail lists of each; the rest are counted.
const activityDetailMost = 40

// activityShown is what the activity shows, kept to say what a bar holds.
type activityShown struct {
	summary activity.Summary
	commits []activity.Commit
	pulls   []activity.Pull
	since   time.Time
	period  chart.Period
}

// activityPointLink is the link of a person's bar in a period.
func activityPointLink(person int, period time.Time) *detail.Link {
	return &detail.Link{Kind: linkActivity, ID: fmt.Sprintf("%d %d", person, period.Unix())}
}

// openActivityLink opens what a link in the activity names: a bar's
// detail, over the activity; a commit or pull request, closing both.
func (app *app) openActivityLink(link detail.Link) {
	switch link.Kind {
	case linkActivity:
		view := app.activity
		if view == nil {
			return
		}
		var person int
		var seconds int64
		if _, err := fmt.Sscanf(link.ID, "%d %d", &person, &seconds); err != nil || person < 0 || person >= len(view.shown.summary.People) {
			return
		}
		app.details.Show(activityDetail(view.shown, view.shown.summary.People[person], time.Unix(seconds, 0).UTC()))
	case linkActivityCommit:
		app.openActivityCommit(link.ID)
	case linkActivityPull:
		number, err := strconv.Atoi(link.ID)
		if err == nil {
			app.openActivityPull(number)
		}
	}
}

// openActivityCommit goes to a commit's change: picked in the commit
// picker when the range under review holds it, as < and > pick one; else
// reviewed in place of what is on show, as goreview <hash>^! would. A
// pull request opened with goreview pr keeps its review, so there it says
// how instead.
func (app *app) openActivityCommit(hash string) {
	short := hash[:min(len(hash), 10)]
	if app.picker != nil {
		commits := app.picker.commitRange.Commits
		if len(commits) == 1 && commits[0].Hash == hash && pickerKeys(app.picker.commitRange) == nil {
			// The range is that commit alone: it is on show already.
			app.closeActivity()
			app.notices.Notify("Reviewing " + short + ": the range is this commit")
			return
		}
		for index, key := range pickerKeys(app.picker.commitRange) {
			if key != hash {
				continue
			}
			app.closeActivity()
			picker := app.picker
			picker.following = true
			picker.list.SetSelectedEntry(picker.entries[index])
			picker.following = false
			app.pickCommit(index)
			return
		}
	}
	if app.pull != nil && !app.pull.detected {
		app.cantOpen("Can't open "+short, "The commit isn't in the pull request under review, and goreview pr reviews only that.",
			"goreview "+short+"^!")
		return
	}
	parent := exec.Command("git", "-C", app.loader.Directory, "rev-parse", "--verify", "--quiet", hash+"^")
	if parent.Run() != nil {
		app.cantOpen("Can't open "+short, "It is the first commit: there is nothing before it to compare with.", "")
		return
	}
	app.closeActivity()
	app.loader.Arguments = []string{hash + "^!"}
	app.loader.Selected = nil
	app.rangeTitle = short
	app.reloadReview("")
	app.notices.Notify("Reviewing " + short + " · r reloads it; run goreview again for what you were reviewing")
}

// cantOpen says, over the activity's detail, why something can't open
// here, and the command that opens it, to copy: a notice under the
// modals goes unseen.
func (app *app) cantOpen(title string, why string, command string) {
	fields := []detail.Field{{Label: "Why", Value: why}}
	if command != "" {
		fields = append(fields, detail.Field{Label: "Instead, run", Value: command, Copy: true})
	}
	app.details.Show(detail.Detail{Title: title, Sections: []detail.Section{{Name: "Not opened", Fields: fields}}})
}

// closeActivity closes the activity and the details over it.
func (app *app) closeActivity() {
	app.details.CloseAll()
	if app.browsing() {
		app.stopBrowse() // what opens is reviewed
	}
	if app.activity != nil {
		app.activity.open = false
	}
}

// openActivityPull opens a pull request as the pull list does, in goreview
// pr; elsewhere it says how.
func (app *app) openActivityPull(number int) {
	if app.pull == nil || app.pull.detected {
		app.cantOpen(fmt.Sprintf("Can't open #%d here", number), "Pull requests open in goreview pr, which this isn't.",
			fmt.Sprintf("goreview pr %d", number))
		return
	}
	app.closeActivity()
	app.switchPull(number)
}

// activityDetail is what a person did in a period: the totals, then the
// commits, pull requests and reviews, each linked.
func activityDetail(shown activityShown, person activity.Person, period time.Time) detail.Detail {
	in := func(moment time.Time) bool {
		return !moment.IsZero() && !moment.Before(shown.since) && calendarDay(shown.period.Start(moment)) == period
	}
	totals := shown.summary.ByPeriod[person][period]
	numbers := []detail.Field{
		{Label: "Commits", Value: strconv.Itoa(totals.Commits)},
		{Label: "Lines", Value: strconv.Itoa(totals.Lines) + " added and removed, generated files left out"},
		{Label: "Files", Value: strconv.Itoa(totals.Files)},
		{Label: "Active days", Value: strconv.Itoa(totals.ActiveDays)},
		{Label: "Pull requests", Value: fmt.Sprintf("%d opened, %d merged", totals.Opened, totals.Merged)},
		{Label: "Reviews", Value: strconv.Itoa(totals.Reviews) + " given"},
	}
	if person.Email != "" {
		numbers = append([]detail.Field{{Label: "Address", Value: person.Email}}, numbers...)
	}
	sections := []detail.Section{{Name: "In all", Fields: numbers}}

	var commits []detail.Field
	for _, commit := range shown.commits {
		if commit.Author != person || !in(commit.When) {
			continue
		}
		added, removed := 0, 0
		for _, file := range commit.Files {
			if !file.Generated {
				added, removed = added+file.Added, removed+file.Removed
			}
		}
		commits = append(commits, detail.Field{
			Label: commit.When.Format("Mon 2 Jan"),
			Value: fmt.Sprintf("%s · +%d -%d · %s", commit.Subject, added, removed, plural(len(commit.Files), "file")),
			Link:  &detail.Link{Kind: linkActivityCommit, ID: commit.Hash},
		})
	}
	var pulls, reviews []detail.Field
	for _, pull := range shown.pulls {
		var done []string
		if pull.Author == person && in(pull.Opened) {
			done = append(done, "opened")
		}
		if pull.Author == person && in(pull.Merged) {
			done = append(done, "merged")
		}
		link := &detail.Link{Kind: linkActivityPull, ID: strconv.Itoa(pull.Number)}
		if len(done) > 0 {
			pulls = append(pulls, detail.Field{Label: fmt.Sprintf("#%d", pull.Number), Value: pull.Title + " · " + strings.Join(done, " and "), Link: link})
		}
		given := 0
		for _, review := range pull.Reviews {
			if review.Reviewer == person && review.Reviewer != pull.Author && in(review.When) {
				given++
			}
		}
		if given > 0 {
			value := pull.Title + " · by " + pull.Author.Name
			if given > 1 {
				value += fmt.Sprintf(" · %d reviews", given)
			}
			reviews = append(reviews, detail.Field{Label: fmt.Sprintf("#%d", pull.Number), Value: value, Link: link})
		}
	}
	for _, part := range []struct {
		name   string
		fields []detail.Field
	}{{"Commits", commits}, {"Pull requests", pulls}, {"Reviews given", reviews}} {
		if len(part.fields) == 0 {
			continue
		}
		fields := part.fields
		if len(fields) > activityDetailMost {
			fields = append(fields[:activityDetailMost:activityDetailMost], detail.Field{Value: fmt.Sprintf("and %d more", len(part.fields)-activityDetailMost)})
		}
		sections = append(sections, detail.Section{Name: part.name, Fields: fields})
	}
	return detail.Detail{Title: person.Name + " · " + shown.period.Label(period), Sections: sections}
}
