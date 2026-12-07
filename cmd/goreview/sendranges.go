package main

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/export"
	"github.com/wolfgarnet/goreview/github"
	"github.com/wolfgarnet/goreview/review"
)

// hunkContext is the unchanged lines GitHub's diff keeps around a change:
// only lines in its hunks take line comments.
const hunkContext = 3

// rangeKey is how a note on selected lines is remembered as posted.
func rangeKey(note review.RangeNote) string { return "range:" + note.ID }

// rangeTarget is where the notes on selected lines of a pull request go:
// its whole diff, its commits, and how to read a file the diff doesn't
// have at a commit.
type rangeTarget struct {
	full   *review.Review
	pull   github.Pull
	head   string
	base   string
	number int
	read   func(commit string, path string) (string, error)
}

// planRangeNotes adds the notes on selected lines to the plan: as a line
// comment when their lines lie in one of GitHub's hunks, else in the
// message as a link. A note on a file the diff lacks goes only with the
// pull request it was written for.
func (plan *reviewPlan) planRangeNotes(target rangeTarget, notes []review.RangeNote, posted github.Posted) {
	for _, note := range notes {
		if strings.TrimSpace(note.Note) == "" {
			continue
		}
		file := fileOn(target.full, note)
		if file == nil && note.Pull != target.number {
			continue
		}
		if posted.Has(rangeKey(note), note.Note) {
			plan.posted++
			continue
		}
		commit := target.head
		if note.Side == review.SideOld {
			commit = target.base
		}
		if file == nil {
			content, err := target.read(commit, note.Path)
			if err == nil {
				file = review.Source(note.Path, content)
			}
		}
		first, last := -1, -1
		if file != nil {
			first, last = file.Locate(note)
		}
		if first < 0 {
			plan.unplaced = append(plan.unplaced, export.RangeLocation(note))
			continue
		}
		start, end := sideNumber(file.Diff, first, note.Side), sideNumber(file.Diff, last, note.Side)
		if inOneHunk(file.Diff, first, last) {
			side := "RIGHT"
			if note.Side == review.SideOld {
				side = "LEFT"
			}
			comment := github.ReviewComment{Path: note.Path, Side: side, Line: end, Body: note.Note}
			if start != end {
				comment.StartLine, comment.StartSide = start, side
			}
			plan.comments = append(plan.comments, plannedComment{comment: comment, key: rangeKey(note), note: note.Note, where: commentWhere(comment)})
			continue
		}
		moved := note
		moved.First, moved.Last = start, end
		where := export.RangeLocation(moved)
		lines := fmt.Sprintf("line %d", start)
		if end != start {
			lines = fmt.Sprintf("lines %d–%d", start, end)
		}
		text := fmt.Sprintf("**`%s` %s**\n%s\n\n%s", note.Path, lines, target.pull.BlobURL(commit, note.Path, start, end), note.Note)
		plan.entries = append(plan.entries, messageEntry{key: rangeKey(note), note: note.Note, where: where, text: text})
	}
}

// fileOn is the file of the diff a note is on, by its side's path, or nil.
func fileOn(full *review.Review, note review.RangeNote) *review.File {
	for _, file := range full.Files {
		switch {
		case note.Side == review.SideNew && file.Diff.NewPath == note.Path && file.Diff.Status != diff.DeletedFile,
			note.Side == review.SideOld && file.Diff.OldPath == note.Path && file.Diff.Status != diff.AddedFile:
			return file
		}
	}
	return nil
}

// sideNumber is a diff line's number on a side.
func sideNumber(file *diff.File, index int, side string) int {
	if side == review.SideOld {
		return file.Lines[index].Old
	}
	return file.Lines[index].New
}

// inOneHunk says whether diff lines first to last all lie in one hunk of
// the diff with hunkContext lines of context, as git makes them: a change's
// context runs hunkContext lines either side, so two changes at most twice
// that apart share a hunk, and a run of covered lines is one hunk. A file
// without changes has none.
func inOneHunk(file *diff.File, first int, last int) bool {
	inHunk := make([]bool, len(file.Lines))
	for index, line := range file.Lines {
		if line.Kind == diff.Context {
			continue
		}
		for covered := max(0, index-hunkContext); covered <= min(len(file.Lines)-1, index+hunkContext); covered++ {
			inHunk[covered] = true
		}
	}
	for index := first; index <= last; index++ {
		if index < 0 || index >= len(inHunk) || !inHunk[index] {
			return false
		}
	}
	return true
}

// showFile reads a file as it is at a commit.
func showFile(directory string, commit string, path string) (string, error) {
	command := exec.Command("git", "show", commit+":"+path)
	command.Dir = directory
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("reading %s at %s: %w", path, commit, err)
	}
	return string(output), nil
}
