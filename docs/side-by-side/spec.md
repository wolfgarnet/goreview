# Side by side — Living Spec

## Goal
Show a changed file as two columns: the old file on the left and the new
file on the right, row by row. Removed lines line up beside the lines that
replaced them. Everything the unified view does still works: folds, checks,
notes, search, selection and code navigation. One key switches between the
two layouts, and the configuration sets the default.

## Non-goals
- Folding the two sides apart. Both sides fold together, row for row.
- Separate scrolling per side. One vertical and one horizontal scroll.
- Moving or editing code. The tool stays read-only.
- Detecting moved blocks.

## Phases
- [x] **Phase 1 — Split rows and drawing**: pair lines into split rows,
  draw two panes with their own line numbers, `s` to switch layouts, and a
  `display.layout` setting (`unified` or `split`). Folds, checkboxes, focus,
  notes, `n` / `u` / `x` and search highlights all work in the split layout.
- [x] **Phase 2 — Mouse in the split layout**: selection and copy within
  one side, Ctrl-click navigation and hover on either side, and clicks that
  map to the right line.
- [x] **Phase 3 — Word highlights**: within each paired
  removed / added line, highlight the words that changed. In both layouts.

## Design notes
- **Rows.** `Row` gets a second line index. In the split layout, a
  `RowLine` row has `Line` (the left, old-side line, or -1) and `Right` (the
  new-side line, or -1). An unchanged line is the same index on both sides.
- **Pairing.** Within a change, the k-th removed line goes beside the k-th
  added line, in order. Lines left over get an empty cell on the other side.
  A change keeps its own rows, so changes never share a row.
- **What stays the same.** Folds, notes and the change model don't move.
  `BuildRows` decides what is visible as it does now. A second pass,
  `SplitRows`, pairs the visible lines. Fold rows and note rows span the full
  width.
- **What is keyed by line.** Checks, notes, search matches, jump and hover
  marks all key on a line index into `Diff.Lines`. A split row shows up to
  two lines, so drawing and `rowOfLine` look at both of its sides.
- **Geometry.** The checkbox and focus bar stay at the far left. Each pane
  has its own number gutter and marker, and is half of the code width.
  Long lines are cut at the pane's edge. The horizontal scroll moves both
  panes together.
- **Added and deleted files.** One side would be empty, so these files show
  unified even in the split layout.
- **Narrow windows.** When a pane would hold fewer than 60 columns of code
  (`minimumPaneColumns`), the view shows unified. It goes back to split once
  the window is wide enough, keeping the line at the top in place. 80 was
  planned, but by estimate a laptop-width window at 14 pt holds fewer than
  80 per pane, so it would rarely split. Not measured; adjust when tried.
  With split chosen, the header says `split`, or `too narrow to split`. Source files outside the diff always show unified.
- **Built.** `SplitRows` runs after `AddNotes`, so notes still follow their
  change's last row. A change's checkbox goes on its row in `changeRow`, in
  both layouts. `Row.AnyLine` gives a line for a row whose left cell is
  empty. `relayout` rebuilds rows on a switch or a resize and keeps the top
  line where it was. Each pane clips its own code. An empty cell is shaded
  with the fold colour, and a thin line marks the divider.
- **Selection.** A selection belongs to one side, the side where the drag
  started (`Selection.Right`). Columns count from that pane's code even when
  the mouse crosses the divider. Copy takes that side's text and skips its
  empty cells. A drag that starts in a gutter selects nothing.
- **Panes under the mouse.** `layout.codeAt` says which pane's code a
  screen x is over, if any. `lineAt` gives the line a row shows in a pane.
  Ctrl-click and hover work from either pane. From the left, a removed
  line gives the "removed lines" notice, and an unchanged line navigates
  by its new line number.
- **Marks know their pane.** An unchanged line shows on both sides, so the
  hover and jump marks carry a pane (`jumpMark.pane`): the hover shows in the
  pane it was made in, and navigation lands in the right pane. Unified, the
  pane is ignored. Search matches still show on both sides.
- **Word highlights.** `WordChanges` pairs lines the way `SplitRows` does
  (the k-th removed with the k-th added, per change), so the marked words
  match what sits side by side. They show in the unified layout too, since
  the pairs are the same there. Each line is cut into tokens: words, runs of
  spaces, and single other characters. A longest common subsequence of the
  tokens finds the rest, and adjacent changed tokens join into one range.
  Whole words only: `counter` to `count` marks the whole word.
- **When not to mark.** A pair where more than 75% of either line's
  non-space text changed is just a different line, so nothing is marked.
  60% was tried first, but it skipped a renamed name in a short line. A
  line over 400 tokens isn't compared, and a file stops comparing after 20
  million token comparisons, about 120 ms. A checked change shows no word
  marks, since the whole change fades.
- **Computed per file shown,** not at load, so loading costs nothing more.

## Open questions
- Should the minimum pane width be a setting, or stay fixed? Fixed for now.
- An unchanged line shows on both sides, so a search match on it shows
  twice. Fine so far.

## Revision history
- v1 (2026-12-06): draft. Three phases proposed; four open questions.
- v2 (2026-12-06): decided: `s` switches layouts; added and deleted files
  show unified; narrow windows fall back to unified; word highlights are
  phase 3.
- v3 (2026-12-06): phase 1: split rows, two panes, `s`, `display.layout`,
  fallback to unified below 60 columns per pane (planned 80); the mouse
  waits for phase 2.
- v4 (2026-12-06): phase 2: selection keeps to one pane, Ctrl-click and
  hover from either pane, marks carry their pane.
- v5 (2026-12-06): phase 3: word highlights in both layouts, token LCS,
  skipped past 75% changed, capped per line and per file.
