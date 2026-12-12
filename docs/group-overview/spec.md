# Group overview — Living Spec

## Goal
On a large review the groups fill the narrow file list, and only the
selected group's summary shows. The overview is a modal that shows the
whole map at once: every top-level group with how much it holds and how
far the review of it has come. A group folds out to its subgroups, and
the AI's summary of any group is a key or a click away.

## Non-goals
- Editing groups from the overview. Fixing groups is its own work
  (docs/group-editing).
- Checking changes from the overview. It is for reading the map and
  going somewhere; checks stay in the code view.
- Sorting or filtering the rows. The AI's order, most important first,
  stays, and "Ungrouped" comes last.

## Assumptions & constraints
- The groups on show are `grouper.nodes`, a tree of `groups.Node` placed
  on the review, at most three deep. The overview reads them; it keeps
  nothing of its own but which groups are open.
- `coreframe/table` groups one level by a column, so it can't show the
  tree. The overview is a house-style list in a window modal, as the
  settings page is.
- Go Mono is the only font: no glyph it lacks.

## Phases
1. **The modal.** `o`, a button by the list and the command line open it,
   in the group view and the file view. A row per top-level group: its
   title, its changes, the lines it touches split as `+40 -12`, and how
   many of its changes are checked. Mechanical groups and flagged
   changes are marked as in the list. ↑ ↓ move, Escape, `o` or a click
   outside close. When the AI's grouping ends with more than 8 top-level
   groups, it opens by itself.
2. **Folding and going.** A click on a group with subgroups, or → and
   ←, folds it out and in: its subgroups show indented under it, with
   the same columns, down to the changes' groups. Enter or a double
   click closes the overview and selects the group in the list, as a
   click on its row there does, switching to the group view if need be.
3. **The summary.** `i` or the row's info mark opens a second modal over
   the overview: the group's path, the AI's summary, its counts, and
   whether the AI calls it mechanical; an Explain button asks the AI
   about the group, as the header's does. Escape closes it, back to the
   overview.

## Built (phase 1)
- `groups.Node.Lines()` sums added and removed lines through a group.
- `cmd/goreview/groupoverview.go`: the modal, a list in a window modal
  under a title ("Groups · by <agent>"), the totals of every group, and
  the columns' names. Rows are the top-level groups: title, Changes,
  Lines (`+40 -12`), Checked (`3/12`).
- Opened by `o` (works with no file on show, like `i` and `d`), the
  action "Overview of the groups" on the command line, and an
  "Overview" button beside By file and By group. `o`, Escape or a click
  outside closes it; ↑ ↓ Home End move.
- Opens on the top-level group around the one selected in the list.
- Opens by itself when the AI's grouping ends with more than 8
  top-level groups, unless another modal is open.
- A long title is cut before its notes, " · mechanical" and
  " · 2 not mechanical!", so the warning stays; only a page too narrow
  to keep 8 characters of the title cuts the notes too.

## Built (phase 2)
- Each row has an arrow: ► folds out, ▼ is out, none for a group of
  changes. Groups folded out show their groups under them, indented two
  columns a level, with the same columns.
- → folds out, or on a group already out goes to its first group;
  ← folds in, or goes to the group around. A click on a row folds it
  out or in; a second click within 400 ms goes.
- Enter or a double click closes the overview, switches the list to
  groups, deepens the level shown to the group's if need be, opens the
  groups around it, and selects it as a click in the list does: its
  header, and its first change not checked.
- Which groups are folded out is kept by the grouper, so it lasts from
  one opening to the next, and is forgotten when the groups change.
- Opening the overview folds out the groups around the one selected in
  the list and picks that group itself, not its top-level group.
- The help page has a "Group overview" section.
- Folding in left a gap above the rows: the list kept its scroll from
  when the rows overflowed. Fixed in the ebitenui fork, which now
  scrolls content that fits back to the start; the file list gains too.

## Built (phase 3)
- Each row ends in "(i)". `i`, or a click on it, opens the group's
  detail over the overview, made with coreframe's `detail` stack, which
  goreview now registers over every other modal.
- The detail: the group's path as title; the AI's summary, or why there
  is none (by folder, Ungrouped, or none given); whether it is
  mechanical, and how many changes here are not; its changes, lines,
  checked and files.
- Its links: Go to, Explain and Ask about it (these two only with an
  agent), the groups in it, and the group it is part of. A group link
  opens that group's detail on top; Escape goes back one. Go to,
  Explain and Ask close every modal and select the group first, so the
  answer is read beside its code.
- Links name a group by its place ("1.0"), titles being free to repeat;
  a link to a group gone since says so and changes nothing.

## Design notes
- Lines touched are the sum of `Added` and `Removed` over the changes a
  group holds, all the way down: `Node.Lines()`.
- Columns line up by padding, the font being monospaced: the title
  first, cut to fit, then the counts right-aligned.
- The overview opens on the group selected in the list, if any, the
  groups around it folded out.
- The threshold for opening by itself is fixed at 8. A setting can come
  if it's wanted.

## Open questions
- None yet.

## Decisions
- Opens by itself after grouping when there are more than 8 top-level
  groups.
- Lines are shown split, added and removed.

## Revision history
- v1 (2026-12-12): goal, phases and design.
- v2 (2026-12-12): phase 1 built; a button opens it, there being no
  menu bar; notes kept when a title is cut.
- v3 (2026-12-12): phase 2 built; folds kept between openings.
- v4 (2026-12-12): phase 3 built on coreframe's detail modals, with
  links to the groups in and around a group, and Ask beside Explain.
