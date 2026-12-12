# Fixing groups by hand — Living Spec

## Goal
When the AI files a change in the wrong group, or a push leaves new
changes in "Ungrouped", the reviewer puts the change where it belongs
with one command, while reading. The groups are a reading aid, not
something to review: fixing them is incidental, never a pass of its
own.

It pays most in three cases:
- After a push, new changes land in Ungrouped. Moving a few by hand is
  quicker than regrouping, which costs an AI run and reshuffles a map
  the reviewer has learnt.
- Over a review of several sittings, the map stays fixed once fixed.
- Stepping through a group (n, u) no longer stops on a change that
  doesn't belong in it.

## Non-goals
- Reviewing the groups. Scrutiny goes to the claims that lower
  attention: the mechanical flags and Explain already check those.
- Renaming groups, folding one into another, reordering them, or
  changing the AI's summaries.
- Keeping hand moves through a regroup. Regrouping replaces the set; a
  bad grouping is fixed by regrouping, a few misfiles by hand.
- Dragging changes in the list. Moving is a command with a picker.
- Sending groups to GitHub. They stay the reviewer's own.

## Assumptions & constraints
- A review's groups are a `groups.Set`, saved as JSON beside the checks,
  one file per review. Changes are named by `Ref` (path and content ID),
  so they are found again after a reload.
- `groups.Place` lays a set on the review: changes gone are left out,
  empty groups dropped, and changes no group holds go to "Ungrouped".
  A change moved by hand is just a `Ref` in another group's list.
- Groups nest at most three deep and hold either groups or changes,
  never both.

## Phases
1. **Move a change.** "Move to group…" on the change in focus, from the
   code's context menu and the command line, in the group view and the
   file view. A picker lists the groups that hold changes, by their
   path ("Settings › Saving"), fuzzy matched as the command line is;
   typing a name no group has offers "New group: …", made at the top
   level. The change moves, the set is saved, and the list shows it in
   its new place, still selected. Moving every change of a group out
   drops it. A change moved by hand has a small mark beside it in the
   group view.

## Design notes
- A group with groups can't take a change: the picker leaves those out,
  so the rule can't be broken by hand.
- The set keeps a `Moved` list of the `Ref`s moved by hand, for the
  mark; a reload or restart shows the moves and the marks.
- A group made by hand has no summary and isn't mechanical. A change
  moved into a mechanical group is checked as any change there is, so
  the "not mechanical" flag still warns of a real change filed there.
- Regrouping after hand moves says how many it replaces, in the status
  line, so they aren't lost unnoticed.

## Open questions
- None yet.

## Decisions
- One phase: moving a change, with "New group: …" in the picker.
  Rename, fold and keeping moves on regroup are left out until missed.
- A change moved by hand is marked in the group view.

## Revision history
- v1 (2026-12-08): goal, phases and design.
- v2 (2026-12-08): hand moves kept on regroup; hand edits marked.
- v3 (2026-12-12): cut to moving a change. The groups are a reading
  aid, not something to review; rename, fold and keeping moves on
  regroup left out until missed.
