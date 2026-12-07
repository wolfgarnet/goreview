package main

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
)

// plannedComment is a note to be posted: the comment, and its key (a
// change id, or rangeKey of a note on selected lines) and text to remember
// it by once posted.
type plannedComment struct {
	comment github.ReviewComment
	key     string
	note    string
	// where says where it goes, for the panel: "a.go:10–12".
	where string
}

// messageEntry is a note on selected lines that can't be a line comment,
// posted in the review's message with a link to its lines.
type messageEntry struct {
	key  string
	note string
	// where says where it is, for the panel; text is it in the message.
	where string
	text  string
}

// reviewPlan is what sending would post: the comments, the notes in the
// message, and the notes that can't go or have gone already.
type reviewPlan struct {
	comments []plannedComment
	entries  []messageEntry
	// unplaced are notes on changes the pull request's diff doesn't have,
	// by location.
	unplaced []string
	// posted counts notes already posted, unchanged since.
	posted int
}

// planReview finds where each note goes on the pull request's whole diff,
// full, by its change's id. Notes in the review on show whose change full
// lacks are listed as unplaced.
func planReview(full *review.Review, shown *review.Review, posted github.Posted) reviewPlan {
	var plan reviewPlan
	inFull := map[string]bool{}
	for _, file := range full.Files {
		for index, change := range file.Changes {
			inFull[change.ID] = true
			note := file.Notes[index]
			if strings.TrimSpace(note) == "" {
				continue
			}
			if posted.Has(change.ID, note) {
				plan.posted++
				continue
			}
			comment := commentFor(file.Diff, change, note)
			plan.comments = append(plan.comments, plannedComment{
				comment: comment,
				key:     change.ID,
				note:    note,
				where:   commentWhere(comment),
			})
		}
	}
	for _, file := range shown.Files {
		for index, change := range file.Changes {
			if file.Notes[index] != "" && !inFull[change.ID] {
				plan.unplaced = append(plan.unplaced, export.Location(file.Diff, change))
			}
		}
		for _, old := range file.Old {
			if !inFull[old.ID] && !posted.Has(old.ID, old.Note) {
				plan.unplaced = append(plan.unplaced, old.Where+" (no longer in the diff)")
			}
		}
	}
	return plan
}

// commentFor places a note on its change's lines: the added ones on the new
// side, or the removed ones on the old side when it only removes.
func commentFor(file *diff.File, change review.Change, note string) github.ReviewComment {
	var added, removed []int
	for index := change.First; index <= change.Last; index++ {
		switch line := file.Lines[index]; line.Kind {
		case diff.Added:
			added = append(added, line.New)
		case diff.Removed:
			removed = append(removed, line.Old)
		}
	}
	side, lines := "RIGHT", added
	if len(added) == 0 {
		side, lines = "LEFT", removed
	}
	comment := github.ReviewComment{Path: file.Path(), Side: side, Body: note}
	if len(lines) == 0 {
		return comment
	}
	comment.Line = lines[len(lines)-1]
	if first := lines[0]; first != comment.Line {
		comment.StartLine, comment.StartSide = first, side
	}
	return comment
}

func commentWhere(comment github.ReviewComment) string {
	where := fmt.Sprintf("%s:%d", comment.Path, comment.Line)
	if comment.StartLine != 0 {
		where = fmt.Sprintf("%s:%d–%d", comment.Path, comment.StartLine, comment.Line)
	}
	if comment.Side == "LEFT" {
		where += " (old)"
	}
	return where
}

// review is the plan as GitHub takes it: the notes in the message follow
// the reviewer's own text.
func (plan reviewPlan) review(commit string, kind github.Kind, body string) github.Review {
	parts := []string{}
	if text := strings.TrimSpace(body); text != "" {
		parts = append(parts, text)
	}
	for _, entry := range plan.entries {
		parts = append(parts, entry.text)
	}
	sent := github.Review{Commit: commit, Kind: kind, Body: strings.Join(parts, "\n\n")}
	for _, planned := range plan.comments {
		sent.Comments = append(sent.Comments, planned.comment)
	}
	return sent
}

// sentNotes are the plan's notes by change id, to remember as posted.
func (plan reviewPlan) sentNotes() map[string]string {
	notes := map[string]string{}
	for _, planned := range plan.comments {
		notes[planned.key] = planned.note
	}
	for _, entry := range plan.entries {
		notes[entry.key] = entry.note
	}
	return notes
}

// refusal says why a review can't be sent as it is, or "".
func (plan reviewPlan) refusal(kind github.Kind, body string) string {
	empty := len(plan.comments) == 0 && len(plan.entries) == 0 && strings.TrimSpace(body) == ""
	if kind == github.KindComment && empty {
		return "Nothing to send: no notes to post and no message"
	}
	if kind == github.KindRequestChanges && empty {
		return "Say what to change: write a message or notes"
	}
	return ""
}
