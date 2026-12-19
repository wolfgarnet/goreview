# Browse — Living Spec

Status: **phase 3 built**, waiting for confirmation. All phases built.

## Goal
goreview opens a repository to read it, not only to review a change:
`goreview browse` shows the repository's files as a tree, any file whole,
the history of the branch or of one file or folder, and who last changed
each line. From any line or commit, one click goes to the change that
made it, shown as goreview shows a change for review.

## Non-goals
- Reviewing in browse mode. No checks, no notes, no groups, no export:
  a commit opened from history is shown, not reviewed. To review it,
  goreview says the command (`goreview <hash>^!`).
- Branches and tags as a list, ahead and behind (option 4). Later, if
  wanted.
- Editing, staging, committing, checking out. Browse reads.
- Graphs of branches and merges. History is a list, newest first.
- Hosts. Pull requests stay in `goreview pr`.

## Assumptions & constraints
- Started as `goreview browse [revision]`, beside `goreview pr`, or
  from a review with `B`, which switches between the two in the same
  window (see phase 1). Without
  a revision it shows the working tree, so uncommitted files show as they
  are; with one (`HEAD`, a branch, a tag, a hash) it shows that commit's
  tree, read with `git ls-tree` and `git show <revision>:<path>`.
- The same window, panes and code view as a review: the left pane holds
  the tree in place of the changed files; the code view shows a file with
  `review.Source`, as it does now for a file outside the diff.
- Highlighting as everywhere. Go navigation (definitions, references)
  works on the working tree only, since `go/packages` reads files on
  disk; at another revision it is off and says so.
- Generated files show, marked, as in the file list.
- History and blame come from git alone; no `gh`, no AI.
- Large repositories: the tree is read once, folders folded; history is
  read in pages (a few hundred commits), more on scrolling to the end.

## Phases

### Phase 1: the tree and files
- `goreview browse [revision]`: the window opens with the repository's
  files as a tree in the left pane, folders folded except the first
  level; the title says the repository and revision.
- Enter or a click on a folder folds or unfolds it; on a file shows it
  whole in the code view. Arrows move as in the file list.
- The command line's file search (and `/` in the tree) finds any file
  by name and opens it, unfolding its folders.
- Back and forward (as after a jump) go between files shown.
- `B` switches between review and browse inside the app. From a review
  it browses the revision reviewed (the working tree for uncommitted
  changes, the range's last commit otherwise, the pull request's head in
  `goreview pr`), at the file and line on show. `B` in browse returns to
  the review as it was left: checks, place and picked commit kept. Opened
  as `goreview browse`, `B` reviews the uncommitted changes.
- Keys of review (check, note, groups, export) are off in browse mode;
  help lists browse's own keys. The title and the left pane's heading
  say which mode is on.
- Tests: the tree from `git ls-tree` and from the working tree
  (ignored files left out, as `git ls-files --others --exclude-standard`
  plus the index); a file read at a revision; folding; `B` there and
  back keeps the review's checks and place.

### Phase 2: history
- `L` (log) opens history: the branch's commits, newest first, one line
  each: short hash, date, author, subject. In the left pane in place of
  the tree; `L` again or Escape goes back to the tree, where it was.
- With a folder or file picked in the tree, `F` opens the history of
  that path only (`git log -- <path>`, following renames for a file).
- Enter or a click on a commit shows its change in the code view, as a
  review shows it (files whole, changes unfolded), read only. Its
  message shows above, as the commit picker's detail does. Back returns
  to the file and place it came from.
- A commit's files can be stepped as in a review (`<`, `>` and the file
  keys).
- Tests: log parsing with paths and renames; paging; a commit's change
  loaded read only; back returns to the file.

### Phase 3: blame and a file's history
- `b` shows a blame margin beside the code: for each run of lines from
  one commit, the short hash, author and date, dimmed the older they
  are. `b` again hides it.
- Hovering the margin says the commit's subject; a click on it shows
  that commit's change, at the file and line, as in phase 2.
- A file's history (phase 2's `F` on a file) marks, for each commit,
  how many lines of the file it changed.
- Blame at the revision browsed, or the working tree with uncommitted
  lines marked as such (`session.Blame` already reads both).
- Tests: blame runs grouped by commit; a click on the margin opens the
  commit at the line; uncommitted lines.

## Built (phase 1)
- `browse/`: `Top`, `Files` (a commit's with `git ls-tree`; the working
  tree's tracked and untracked, ignored and deleted left out), `Read`
  (`git show <rev>:<path>`, or the file on disk), `Resolve`, and `Tree`:
  rows of folders then files by name, case aside; a folder holding only
  one folder is one line (`cmd/goreview`); every folder starts folded,
  so a large repository opens as its top level; `Toggle`, `Reveal`.
- `cmd/goreview/browse.go`: the browser. `goreview browse [revision]`
  starts in it, over a review of the uncommitted changes. `B` (the code
  view's `OnBrowse`, working with no file on show too) switches: the left
  pane gets a heading ("Browsing <rev> · B: review") and the tree in
  place of the picker, toggle and files; the review's back stack is put
  aside and browsing's own swapped in, both kept; the review's place is
  restored on return. The revision from a review: the commit picked, the
  `^!` commit, the range's last commit, or the working tree when the
  review holds uncommitted changes. The file on show opens at the line at
  the top of the view (`TopLine`, `ShowSourceTop`).
- The code view's `Browsing` turns its review keys and actions off (`n`,
  `u`, `x`, Space, `[ ]`, `c`, `a`, `m`, `r`, `< >`, `g`, `P`, `p`, `i`,
  `d`, Ctrl+S); moving, finding, back and forward, copying and `A` stay.
  The header says the revision ("working tree", a short hash or the name
  given) in place of "not in the diff". The context menu keeps go to
  definition, references and copy; notes and AI are left out.
- Jumps (Go navigation, the command line's files and text) land in the
  browsed files. Go navigation at another commit says it works in the
  working tree. A reload under browsing (as when `github.detect` finds a
  pull request) keeps the file browsed on show. Opening a commit or pull
  request from Activity leaves browsing first.
- Generated files carry " · gen" in the tree and "generated" in the
  header, by name (`session.GeneratedByName`).
- Help has a Browsing section; README a Browse section.
- Tests: `browse` (files at a commit and in the working tree, reading,
  resolving, the tree's rows, folding and revealing); the revision from
  each kind of review; there and back keeping checks, place and history;
  the working tree, the file search and jumps; reloads; navigation at a
  commit; a missing commit; the list's echo settling; the code view's
  actions while browsing; `ShowSourceTop`.
- Differed from the plan:
  - No arrow keys in the tree: the file list has none either (the
    arrows scroll the code). No `/` in the tree: `/` finds in the file;
    `Shift Shift` finds files.
  - The command line lists the files tracked in the working tree, also
    when browsing a commit; one not in that commit says it can't open.
  - In `goreview pr`, `B` browses the pull request's head commit, so Go
    navigation is off there although the worktree is at that commit.
  - The tree is read when `B` is pressed, not in the background.
  - A bug found on the way: a list tells of a selection the code made a
    tick later. Two files shown in one tick swapped for ever, and the
    file list and commit picker could act while hidden. Each selection
    the code makes is marked and its echo ignored; the hidden lists
    ignore selections while browsing.

## Built (phase 2)
- `browse.Log`: the history at the revision browsed, newest first, of
  the branch or one path (`--follow` for a file), a page at a time
  (`--skip`, `--max-count`), each commit with hash, author, time,
  subject, body and whether it is a first commit.
- `cmd/goreview/history.go`: `L` puts the branch's history in the left
  pane in place of the tree; `F` that of the file or folder picked in
  the tree (else the file on show). `L` again, `F` on the same path, or
  Escape puts the tree back as it was. Lines: hash, day, author (cut to
  14), subject. 300 commits a page; a last line, "Older commits…",
  reads the next.
- A click on a commit loads its change through a loader of its own,
  without checks or notes (against its first parent; a first commit
  against the empty tree), once per commit, and shows it as a review
  does: the file on show when the commit changed it, else the history's
  file or folder, else the first. Its message (who, when, subject, body
  cut to 8 lines) shows above the code while one of its files is on
  show, gone over a file browsed.
- In a commit's change: `<` `>` step the history's commits (reading
  more at its end), `[` `]` its files, `n` `N` and F7 its changes, `e`
  its folds; checks are refused, by key or click. Back and forward go
  between commits and files: a place now remembers its review, and
  while browsing going back to it brings that review back.
- Leaving browse puts the review back, its group header too (hidden
  while browsing); a reload under browsing makes the new review the
  one returned to.
- Help and README updated.
- Tests: `Log` (order, bodies, first commit, paging, following a rename,
  a folder, from a revision); the history in the pane, a commit's
  change shown read only, its banner, stepping to the first commit,
  back through commits to the file, a file's and a folder's history,
  paging, back to the review; places across reviews; the browse
  actions.
- Differed from the plan:
  - The message shows in a banner above the code, as a pull request's
    header does: the commit picker has no detail to borrow.
  - More commits are read by a last line, not on scrolling to the end:
    the list says nothing of its scroll.
  - A commit's change is against its first parent, so a merge shows
    what it brought to the branch.
  - Found on the way: a place saved before a reload must not bring the
    old review back; only while browsing does a place switch reviews.

## Built (phase 3)
- `browse.ReadBlame`: porcelain blame at the revision browsed or on
  disk: per line, the commit, the line's number in that commit and the
  file's path there; per commit, author, time, subject and whether blame
  stopped there (a first commit). `browse.LineCounts`: the lines each
  commit of a file's history added and removed in it, renames followed.
- The code view's `Margin`: text per line beside the code, unified only,
  on the first line of each run of one key, dimmed where asked; the code
  moves right of it. Hovering a run tells the host once
  (`OnMarginHover`) and colours it; a click on it (`OnMarginClick`) is
  its own, with the line's number.
- `cmd/goreview/blame.go`: `b` turns blame on for the files browsed: the
  file on show's blame is read in the background, once per file and
  revision, and shown beside it; it follows from file to file while on,
  and hides over a commit's change and in the review. Runs say hash,
  day and author; the older half of the file's commits is dimmed; lines
  changed on disk say "not committed". Hovering a run shows the
  commit's whole message above the code, in the banner a commit's
  change has (its body read once per commit: blame gives the subject
  alone); a click shows its change at that line, its message above, and
  `Alt+←` comes back.
- A file's history (`F` on a file) gives each commit's lines added and
  removed ("+12 -3") before its subject.
- Help and README updated.
- Tests: blame (commit, line there, path, author, subject, a first
  commit, lines not committed), line counts; the margin's layout, hover
  once per run, clicks; blame in the app: reading, following files,
  hover, a click to the commit and back, hiding, none in the review;
  the counts in a file's history.
- Differed from the plan:
  - Blame shows beside files browsed, not beside a commit's change.
  - Dimming is two steps, newer and older half, not a gradient: the
    theme has two text colours to keep it readable in every theme.
  - On hover the commit's message shows in the banner above the code,
    not a tooltip: a whole message is too long for one (asked for on
    trying it).

## Design notes
- Browse is a mode of the app, not a second app: the loader gets a
  "browse" source beside diff arguments and pull requests, so the
  window, code view, themes, search and navigation are shared. What
  differs is the left pane and which keys are on.
- The tree is a list of rows, folders and files, as the file list's
  package grouping already draws headings; folding adds and removes rows
  (a hidden widget still takes space in a grid).
- A commit shown from history loads through the same loader as
  `goreview <hash>^!`, into a read-only review: no checks are kept for
  it in `.git/goreview/`.
- Blame is read once per file and revision, on first `b`, in the
  background; the margin shows "reading…" meanwhile.

## Open questions
- None. Defaults taken where not answered: the working tree without a
  revision; keys `B`, `L`, `F`, `b`, all free in a review (`h` and `l`
  scroll the code sideways and stay on).

## Decisions
- 2026-12-19: browse is a mode (`goreview browse`), not a panel in the
  review. Parts 1 (tree), 2 (history) and 3 (blame, a file's history);
  not 4 (branches and tags).
- 2026-12-19: browse is also reached from inside the app: `B` switches
  between review and browse, each kept as left.

## Revision history
- v1 (2026-12-19): spec written.
- v2 (2026-12-19): `B` switches between review and browse in the app;
  history keys `L` and `F`, since `h` scrolls; open questions settled.
- v3 (2026-12-19): phase 1 built.
- v4 (2026-12-19): on trying it: every folder starts folded; a folder
  clicked stays picked, since picking the file on show again scrolled
  the list to it, often to the end (top-level files come last).
- v5 (2026-12-19): phase 2 built.
- v6 (2026-12-19): phase 3 built; on request, a blame's commit message
  above the code while its lines are hovered.
