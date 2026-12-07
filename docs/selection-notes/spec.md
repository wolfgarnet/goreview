# Notes on selections — Living Spec

## Goal
Write a note on any lines, not only on a change. Select lines, changed or
unchanged, in the diff or in a file opened by Go to definition, and note
them. The note shows under the lines, goes into the export and the AI's
context, and is sent with the review. Lines in the pull request's diff
become line comments. Lines elsewhere go into the review's message as a
link to those lines, which GitHub shows as a code snippet.

## Non-goals
- Notes on part of a line. GitHub comments on whole lines, so a note covers
  every line the selection touches.
- Checks on selections. Only changes are checked off.
- Starting a thread on a line without writing a note first.
- Notes on lines of both sides at once. A note is on the old file or the
  new.
- A list of every note in the repository. Notes in files outside the review
  show when the file is opened, and in the export and the send panel.

## Assumptions & constraints
- Change notes are keyed by the change's content id. A selection has no id,
  so its note keeps where it was (path, side, line numbers) and what the
  lines read. That way it finds its lines again after a reload or a push.
- GitHub takes line comments only on lines in the pull request's diff: the
  changed lines and 3 unchanged lines around them, in hunks. A comment's
  lines must all be in one hunk.
- goreview diffs with whole files as context, so it can't see GitHub's
  hunks. They are found by diffing the pull request again with 3 lines of
  context.
- GitHub shows a link to lines of a file at a commit
  (`…/blob/<commit>/path#L40-L52`) in the same repository as a code snippet.

## Affected areas
- `store/`: selection notes, format version 3.
- `codeview/`: notes on line ranges as rows; a mark beside the lines a note
  covers; writing one from a selection.
- `cmd/goreview/`: the editor on a selection, placing notes, the menu,
  export, Ask AI, sending.
- `export/`: selection notes in the Markdown.
- `ask/`: selection notes in the code asked about.
- `diff/`: a pull request's hunks with 3 lines of context (phase 2).
- `github/`: links to lines at a commit (phase 2).

## Phases
- [x] **Phase 1 — Notes on selections**: right-click inside a selection for
  "Write note on selection…", or press `c` with a selection. The note shows
  under the selection's last line, with a bar beside the lines it covers.
  Click it to edit; empty removes it. It works on unchanged lines, on
  removed lines (the old side), and in files opened by navigation. Notes
  find their lines again after a reload or a push. The export and Ask AI
  include them.
- [x] **Phase 2 — Sending them**: Ctrl+S sends selection notes with the
  change notes. Lines inside one of GitHub's hunks get a line comment over
  exactly those lines. Other lines, and files the pull request doesn't
  touch, go into the review's message as a link plus the note. The panel
  says which way each one goes. Posted once, and hidden once its thread
  shows it, as change notes are.

## Design notes

### What a note covers (phase 1)
- **The lines**: every line the selection touches, whole.
- **The side**: in the split layout, the pane the selection is in. In the
  unified layout, the new side, with removed lines left out. If every
  selected line is removed, the old side.
- **The path**: the side's path, so a renamed file's old side keeps its old
  name.
- A selection of only blank lines, or none on the side, can't be noted.

### Storing (phase 1)
- `store` format 3 adds `ranges`: a list of
  `{id, path, side, first, last, text, note, written}`. `text` is the lines'
  text when written, `first` and `last` their numbers then. `id` is random,
  so two notes on the same lines are two notes.
- Version 2 files read as having none. A version 3 file is refused by older
  builds, as versions are now.
- Notes are per repository, like checks, not per pull request or range.

### Finding the lines again (phase 1)
- In a file of the review or one opened by navigation, on the note's side:
  1. the lines at the recorded numbers, if they read as recorded;
  2. else the nearest place where the same lines appear in a row, up to
     40 lines away, as threads are placed;
  3. else the note is lost: it shows at the top of the file, with "was
     lines 40–52" and its text quoted, so it can be read and removed.
- A file is matched by the new path for the new side and the old path for
  the old side.

### Showing them (phase 1)
- Rows under the last line, as change notes, with the label `note`. A bar
  in the note colour in the gutter marks every line the note covers.
- Clicking a note row edits it. Right-click it for Edit note and Delete
  note.
- A note under a fold keeps its lines out of the fold, as threads do.
- The file list's note count and the header's include selection notes.

### Writing them (phase 1)
- Right-click inside a selection: "Write note on selection…" goes before
  the AI entries. `c` with a selection does the same. Without one, `c` is
  unchanged.
- The note editor's row is used. Its label says "Note on a.go:40–52".
  Enter or a click elsewhere saves, Escape cancels, as for change notes.
- The selection clears once the note is saved.

### Export and Ask AI (phase 1)
- The export lists selection notes with change notes, in file and line
  order, each with its lines quoted as code.
- Asking about a change, unit or selection includes the selection notes on
  its lines, as "The reviewer's notes on these lines".

### Built (phase 1)
- `review.RangeNote` holds a note; `review.RangeNoteOn` makes one from diff
  line indexes and a side; `File.PlaceRangeNotes` finds its lines
  (`File.Placed`). The store keeps them (format 3); the loader places them
  when its note store keeps them, and navigation places them on the files it
  opens.
- The view draws note rows under the last line (`RowRangeNote`) and a bar
  left of the +/- marker on every covered line, on the note's pane when
  split. Covered lines stay out of folds.
- `c` with a selection, or the menu's first entry, opens the note editor
  labelled with the lines. The note is trimmed; empty deletes it. A
  right-click on a note offers Edit note and Delete note.
- The export lists them in line order with change notes, quoting their
  lines as code; notes on files outside the review come last under
  "Other files". Changes, units and selections asked about carry the notes
  on their lines.
- **Differs from the plan:**
  - Locations read like change locations, `a.go:40-52`, with
    "(old line numbers)" for the old side.
  - A lost note shows at the top as "(on lines 40–52, no longer found)" and
    its note, without its old lines; the export still quotes them.
  - No footer count of notes in other files: the footer's status slot is
    taken by indexing. The export's "Other files" lists them instead.
  - Asking about a selection outside any change or unit also carries the
    notes on its lines.

### Sending (phase 2)
- **GitHub's hunks**: `git diff -U3 base...head` for the pull request,
  parsed into line ranges per file and side. A note whose lines, found
  again on the head (new side) or base (old side), lie in one hunk is a
  line comment: `line` and `start_line` on its side.
- **Everything else goes in the review's message**, after the reviewer's
  own text, one entry per note:
  ```
  **`navigate/index.go` lines 40–52**
  https://github.com/owner/repo/blob/<head>/navigate/index.go#L40-L52

  The note.
  ```
  The new side links at the head, the old side at the base. This covers
  lines near a change but outside its hunk, files the pull request doesn't
  touch, and lines across two hunks.
- A note whose lines aren't found on the head or base is listed as not
  postable, as change notes off the diff are.
- **The panel** groups them: line comments, notes in the message, not
  postable. With message entries, a comment review is never empty, so the
  refusal of an empty one doesn't apply.
- **Posted once**: `github.Posted` keys them `range:<id>`. A note in the
  message can't be hidden by a thread. Once posted it shows `note · posted`
  instead.

### Built (phase 2)
- `planRangeNotes` (cmd/goreview/sendranges.go) adds them to the review
  plan. A note is found on the pull request's whole diff, or for a file the
  diff lacks, in the file at the head (new side) or base (old side) through
  `git show`. In one hunk it is a line comment; otherwise a message entry
  with `Pull.BlobURL`; not found, it is listed as not posted.
- The send panel lists the message entries between the line comments and
  the notes not posted. A review with only message entries is not empty.
- Posted notes are recorded as `range:<id>`. After reading the threads, a
  posted note is hidden when a thread on its lines has a comment that reads
  as the note; otherwise its label reads `posted`.
- **Differs from the plan:**
  - GitHub's hunks are worked out from the whole diff already loaded
    (changes 6 or fewer lines apart share a hunk, as in git), not from a
    second `git diff -U3`. GitHub's own diff may still differ from git's.
  - A note on a file the pull request doesn't touch is sent only with the
    pull request it was written for: notes keep a `pull` number (set when
    written in `goreview pr`). Without this, every such note in the
    repository would go with every review. Notes on the pull request's own
    files go regardless.
  - The posted label is `posted`, not `note · posted`, to fit the gutter. A
    line comment whose thread isn't read yet is labelled `posted` too.

## Open questions
- Notes in files outside the review are easy to forget, and there's no
  count of them in the window yet. Show one in the header, or in the send
  panel in phase 2?
- 40 lines as the furthest a note's lines may move, as threads use. Revisit
  together.

## Revision history
- v1 (2026-12-07): draft. Two phases: notes on selections, then sending
  them (line comments inside GitHub's hunks, links in the review's message
  outside them).
- v2 (2026-12-07): phase 1 built. `c` with a selection notes it (decided).
  No footer count of notes elsewhere; the export lists them.
- v3 (2026-12-07): phase 2 built. Hunks from the loaded diff; notes on
  untouched files only go with their own pull request.
