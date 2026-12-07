# Discussion panel — Living Spec

## Goal
See everything said on a pull request in one place: the comments in its
conversation, every review with its message, every review thread with its
file, line, state and replies, and the checks run on its head commit (CI,
bots and apps), with their output. Comments and reviews by bots are marked
as such. Today only threads on lines of the files under review show, under
their lines, and checks show as a count in the header and messages on
lines; the rest is never read.

## Non-goals
- Writing a new comment in the conversation, or editing or deleting one.
  Replies to threads and resolving them work as now.
- Reactions, review requests, labels, timeline events (pushes, renames,
  force pushes).
- More than 100 of each kind: the panel says when there are more, with a
  link to the pull request.
- Notifications or polling for new comments or finished checks. `r` reads
  them again.
- Re-running a check, or reading a job's whole log: the panel links to it.
- Deployments and environments.

## Assumptions & constraints
- One GraphQL request, as today: the query gains the conversation's
  `comments` and the `reviews`, `totalCount` of each kind, and more of each
  check run (its output and app).
- Bots are told apart by their author's GraphQL type, `Bot`.
- A review's message and a thread's comments are Markdown, shown with the
  `markdown` package as the description is.
- The panel lives under the code, like the description, references and
  send panels. It is open in `goreview pr` and when a branch's pull request
  is detected (`github.detect`).
- A thread outside the review can still be jumped to: navigation opens its
  file at the pull request's head, as Go to definition does.

## Affected areas
- `github/discussion.go`: the query, `Discussion.Comments`,
  `Discussion.Reviews`, counts.
- `cmd/goreview/`: the panel, its key, jumping to a thread, the header
  counts.
- `README.md`.

## Phases
- [x] **Phase 1 — Read it all and list it**: `d` opens the Discussion
  panel. A list on top, one line per entry in time order: conversation
  comments, reviews, threads. Under it, the selected entry in full. A click
  on a thread jumps to its line. The header line gains a count: "5 threads,
  2 unresolved · 3 comments".
- [x] **Phase 2 — Threads in the panel, and the AI on them**: right-click
  a thread in the list to reply, resolve or unresolve it, as under its
  line. Both places also offer "Explain this thread" and "Ask about this
  thread…".
- [x] **Phase 3 — What a thread is about**: a bar beside every line a
  thread covers (all its lines for a comment on several), dimmed when
  resolved or outdated; a box around those lines while the thread is open
  or picked in the panel.
- [x] **Phase 4 — Checks**: the checks on the head commit head the list,
  failing ones first: name, app or workflow, state and time taken. Selected,
  a check shows its output (title, summary and text, as Markdown), its
  messages on lines, each jumpable, and a link to its page.
- [x] **Phase 5 — Filter and step**: toggles show only unresolved threads,
  or hide bots. Stepping keys go through unresolved threads, jumping to
  each.

## Design notes

### Reading (phase 1)
- The query adds:
  - `comments(first: 100) { totalCount nodes { author { login } body createdAt url } }`
  - `reviews(first: 100) { totalCount nodes { author { login } state body submittedAt url } }`
  - `totalCount` on `reviewThreads`, and `originalLine` on threads, for an
    outdated thread's line.
- `github.Comment` gains `URL`. New `github.Review` (named `PostedReview`, as
  `Review` is what is sent): author, state, body, time, URL.
- A review whose body is empty and that only holds thread comments is left
  out of the list: its comments are in their threads. An approval or a
  request for changes stays even when empty.
- Authors are read as `author { login __typename }`. A `Bot` shows as
  "name (bot)" everywhere, threads under lines included. A deleted account
  shows as "ghost", as GitHub does.

### The list (phase 1)
- One line per entry, newest last:
  - comment: `ana · 2 h ago · first line of the comment`
  - review: `bo · 1 h ago · approved · first line of its message`
  - thread: `ana · 3 h ago · a.go:12 · first line … (2 replies) · resolved`
  State words: approved, changes requested, commented, dismissed;
  resolved, outdated.
- A thread's time is its first comment's.
- The list is a `List` in a `fixedHeight`, as the other panels.

### The detail (phase 1)
- The selected entry in full, as Markdown: each comment of a thread headed
  "author, when:", as the open annotation shows it.
- Selecting a thread also jumps to it: under its line if its file is in the
  review, else in the file opened by navigation at the head, on the new
  side (an outdated thread at its `originalLine`, or the top when gone).
- `Ctrl+C` in the detail copies its text as Markdown.

### Built (phase 1)
- `github.Discussion` gains `Comments`, `Reviews` (`PostedReview`) and
  `Totals`; `Comment` gains `Bot` and `URL`, `Thread` `OriginalLine`.
  Pending reviews, and comment-only reviews with no message, are left out.
- `cmd/goreview/discussionpanel.go`: the panel (title, a 140-pixel list,
  the detail as Markdown), `d` through `CodeView.OnDiscussion`, Escape
  closes it. It refills when the discussion is read again.
- Selecting a thread goes to it: `CodeView.ShowReviewIndex` on its placed
  line in a review file; at the file's top, saying so, when its line is
  gone; else navigation opens the file at the head, at its line (or its
  original line when outdated).
- Bots are marked "(bot)" in the panel, under lines and in questions.
- The header: "· 5 threads, 2 unresolved · 3 comments (d)".
- **Differs from the plan:**
  - The header names the key, "(d)", so the panel can be found.
  - Ctrl+C in the detail is not built: the text area doesn't select. The
    reviewer can open the entry on GitHub; links come with phase 2's.
  - A thread on the old side outside the review opens the head's file at
    the old line number, which may be off.

### Built (phase 2)
- Pulled forward on request, before checks.
- The fork's `List` gains `EntryAt(x, y)`, the entry under a point: a
  right-click on the list opens the thread's menu through
  `CodeView.OpenMenuAt`, which keeps the menu inside the view (at its
  bottom edge, just above the panel).
- `threadActions` gives the same menu under a line and in the panel:
  Reply…, Resolve or Unresolve, then Explain this thread and Ask about this
  thread….
- The AI is given the thread alone (every comment, its state), the pull
  request, and the change its line is in, or 15 lines either side when it
  is in none or outside the review. An answer about a thread on a change
  can be saved as the change's note.
- New setting `ai.explain.thread`.

### Built (phase 3)
- The query reads `startLine originalStartLine startDiffSide`; the start
  line's text comes from the first comment's hunk (`hunkLineBack`), so a
  start that moved is found as the last line is.
- `placeStart` places the start; one not found, or after the last line,
  falls back to the last line.
- `codeview.Annotation` gains `Scope`, `First` and `Old`. Scoped lines
  stay out of folds. Bars sit just left of the code, in the thread's tone;
  `scopeSlots` gives each thread a slot by its first line, so overlapping
  threads stand side by side (three, then they share the last) and a bar
  keeps its slot down its lines. In split rows, bar and box are in the
  thread's own pane.
- The box is drawn after the rows, around the lines from the first to the
  last (rows between, such as notes, inside it), for open threads and the
  one picked in the Discussion panel (`HighlightAnnotation`), cleared when
  the panel closes.

### Checks (phase 4)
- The query reads more of each `CheckRun`: `title summary text startedAt
  completedAt`, and `checkSuite { app { name } workflowRun { workflow {
  name } } }`. A `StatusContext` has its `description`.
- Entries come before the discussion, under a "Checks on abc1234" line:
  failing, then running or waiting, then passed and skipped.
  - `✗ test · GitHub Actions / CI · failed after 3 m`
  - `● lint · running for 40 s`
  - `✓ coverage · codecov · passed`
- The detail shows the output's title, summary and text as Markdown, then
  its messages: `a.go:12 · warning · message`, one per line. A click on one
  jumps to its line, as a thread does. Output longer than 64 kB is cut,
  saying so.
- A check's page link is in the detail; Ctrl+C copies it with the rest.
- The header's checks summary stays as it is.

### Built (phase 4)
- `github.Check` gains `App`, `Workflow`, `Title`, `Summary`, `Text`,
  `Started` and `Completed`; a status's description is its `Summary`.
- `cmd/goreview/checks.go`: checks follow the discussion in the list, so
  threads stay on top; failing, then running or waiting, then passed, then
  skipped:
  - `× test · GitHub Actions / CI · failed after 3 m`
  - `● lint · GitHub Actions / CI · running for 40 s`
  - `√ coverage · passed in 1 m`, `– fmt · skipped`
- A check's line counts its messages ("· 4 messages"). Selecting the
  check lists them under it, indented, and folds the last one's, so the
  list stays short and the threads below stay in reach:
  `    a.go:12 · warning · title`. Selecting one shows it in full and goes
  to its line: in a review file when its line is in the diff (else the
  file's top, saying so), else the file at the head through navigation.
- A check's detail: name, source and progress; its output as Markdown
  (title, summary, text), cut at 64 kB saying so; its page's link.
- **Differs from the plan:**
  - The code font has no ✓ or ✗: the marks are × ● √ –.
  - Messages are list entries, not lines in the detail: the detail is a
    text area and can't be clicked.
  - No "Checks on abc1234" heading line: the marks set checks apart.
  - Checks come after the discussion, not before it: threads first, on
    request.
  - Ctrl+C copies nothing, as in phase 1.
- The detail, the selected entry in full, has a lighter background than
  the list, to set it apart.

### Built (phase 5)
- Two buttons in the panel's title row: "Unresolved only" (then "All
  entries") keeps unresolved threads only, dropping comments, reviews and
  resolved threads; "Hide bots" (then "Show bots") drops comments, reviews
  and threads a bot started. Checks stay either way. The filters are the
  panel's: threads under lines all still show.
- `.` and `,` step to the next and previous unresolved thread
  (`CodeView.OnStepThread`), wrapping round: the review's files in order,
  each by line, then threads in files outside the review by path and line.
  Bots' threads are skipped while the panel hides bots. The notice says
  "Unresolved thread 2 of 5 · a.go:12"; the panel, when open, selects the
  thread and shows it in full.
- Stepping goes on from the thread last stepped to, not from where the
  view is.
- **Differs from the plan:** the plan named neither keys nor controls;
  `.`/`,` were free and sit side by side, typed as characters so other
  layouts work.

### The header (phase 1)
- After the checks summary: "· 5 threads, 2 unresolved · 3 comments". No
  threads and no comments adds nothing.

## Open questions
- Bots that post the same comment again on every push (coverage reports)
  fill the list. Fold repeats from one bot into the latest, with a count?
  Decide once seen on real pull requests.

## Revision history
- v1 (2026-12-07): draft. Two phases: read and list everything, then reply,
  resolve and step through unresolved threads from the panel.
- v2 (2026-12-07): checks and bots added: checks as phase 2, acting on
  entries moves to phase 3. Decided: a panel of its own at `d`, newest
  last, not opened by itself.
- v3 (2026-12-07): phase 1 built.
- v4 (2026-12-07): thread actions and the AI pulled forward as phase 2;
  checks are phase 3, filters and stepping phase 4.
- v5 (2026-12-07): phase 3 is a thread's scope, bar and box; checks move
  to phase 4, filters and stepping to phase 5.
- v6 (2026-12-07): phase 4 built: checks with their output and messages.
- v7 (2026-12-07): phase 5 built: filters and stepping through unresolved
  threads.
