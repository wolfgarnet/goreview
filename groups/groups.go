// Package groups sorts a review's changes into groups by what they do: a
// tree of titled groups, each change in exactly one, made by an AI agent or
// by folder. The groups are a map for reading; checks stay on the changes.
package groups

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// MaxDepth is how deep groups nest: broad themes, then parts, then single
// behaviours.
const MaxDepth = 3

// UngroupedTitle heads the changes no group holds.
const UngroupedTitle = "Ungrouped"

// Ref names a change: its file's path and its content identity, so it is
// found again after a reload.
type Ref struct {
	Path string `json:"path"`
	ID   string `json:"id"`
}

// Group is a group of changes: either of groups or of changes, never both.
type Group struct {
	Title string `json:"title"`
	// Summary says what the group does, from the AI; "" for groups made by
	// folder.
	Summary string `json:"summary,omitempty"`
	// Mechanical is the AI's claim that the group holds only renames,
	// formatting, moves or generated code.
	Mechanical bool     `json:"mechanical,omitempty"`
	Groups     []*Group `json:"groups,omitempty"`
	Changes    []Ref    `json:"changes,omitempty"`
}

// Set is a review's groups and how they were made.
type Set struct {
	Groups []*Group `json:"groups"`
	// Agent is the agent that made them, "" when made by folder.
	Agent string    `json:"agent,omitempty"`
	Made  time.Time `json:"made"`
	// Repairs are what was fixed in the agent's answer.
	Repairs Repairs `json:"repairs"`
	// Moved are the changes the reviewer moved to another group by hand.
	Moved []Ref `json:"moved,omitempty"`
}

// Move puts a change in target, out of the group it was in, and records
// it as moved by hand. A target the set doesn't hold, a new group or
// Ungrouped, joins it at the top. A group left empty is dropped. Two
// changes of the same content share a Ref, and move together.
func (set *Set) Move(ref Ref, target *Group) {
	count := 0
	var takeOut func(groups []*Group) []*Group
	takeOut = func(groups []*Group) []*Group {
		var kept []*Group
		for _, group := range groups {
			hadAny := len(group.Changes) > 0 || len(group.Groups) > 0
			remaining := group.Changes[:0:0]
			for _, held := range group.Changes {
				if held == ref {
					count++
					continue
				}
				remaining = append(remaining, held)
			}
			group.Changes = remaining
			group.Groups = takeOut(group.Groups)
			if group == target || !hadAny || len(group.Changes) > 0 || len(group.Groups) > 0 {
				kept = append(kept, group)
			}
		}
		return kept
	}
	set.Groups = takeOut(set.Groups)
	if !set.holds(target) {
		set.Groups = append(set.Groups, target)
	}
	for range max(count, 1) {
		target.Changes = append(target.Changes, ref)
	}
	if !slices.Contains(set.Moved, ref) {
		set.Moved = append(set.Moved, ref)
	}
}

// holds says whether target is one of the set's groups, at any depth.
func (set *Set) holds(target *Group) bool {
	var find func(groups []*Group) bool
	find = func(groups []*Group) bool {
		for _, group := range groups {
			if group == target || find(group.Groups) {
				return true
			}
		}
		return false
	}
	return find(set.Groups)
}

// Repairs count what was wrong in an agent's answer and was fixed.
type Repairs struct {
	// Duplicates are changes listed again after their first group.
	Duplicates int `json:"duplicates,omitempty"`
	// Unknown are IDs that name no change.
	Unknown int `json:"unknown,omitempty"`
	// Ungrouped are changes no group listed.
	Ungrouped int `json:"ungrouped,omitempty"`
	// Empty are groups left with nothing in them.
	Empty int `json:"empty,omitempty"`
	// Mixed are groups holding both groups and changes.
	Mixed int `json:"mixed,omitempty"`
	// Deep are groups nested past MaxDepth, folded in.
	Deep int `json:"deep,omitempty"`
}

// String says what was repaired, "" for nothing.
func (repairs Repairs) String() string {
	var parts []string
	add := func(count int, one string, many string) {
		switch {
		case count == 1:
			parts = append(parts, one)
		case count > 1:
			parts = append(parts, fmt.Sprintf(many, count))
		}
	}
	add(repairs.Ungrouped, "1 change placed in "+UngroupedTitle, "%d changes placed in "+UngroupedTitle)
	add(repairs.Duplicates, "1 change listed twice", "%d changes listed twice")
	add(repairs.Unknown, "1 unknown change dropped", "%d unknown changes dropped")
	add(repairs.Mixed, "1 group split", "%d groups split")
	add(repairs.Deep, "1 group too deep folded in", "%d groups too deep folded in")
	add(repairs.Empty, "1 empty group dropped", "%d empty groups dropped")
	return strings.Join(parts, ", ")
}
