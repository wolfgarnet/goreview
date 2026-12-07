# GitHub pull requests — Living Spec

## Goal
Review a GitHub pull request with everything goreview already does for a
local diff: whole files, folds by code unit, checks that survive new
pushes, notes, the commit picker, code navigation and Ask AI.
`goreview pr <number>` fetches the pull request's commits, shows what it is
about, and reloads when the author pushes. In a checkout of a branch with a
pull request, `goreview pr` finds it without a number. Later phases show what is already
on GitHub (review threads, CI results) beside the code. Phase 4 writes
back: notes as a review, replies, resolving, viewed files.

## Non-goals
- Writing to GitHub in phases 1–3. Phase 4 writes, decided after phase 3,
  and never without the reviewer asking, except viewed marks, which are
  opt-in.
- Merging, editing or deleting comments, and starting a thread on a line
  without a note.
- Hosts other than GitHub (GitLab, Gitea, Bitbucket).
- Reviewing without a local clone. Navigation, scope and whole files need
  the repository on disk.
- Talking to the GitHub API directly. Everything goes through `gh`, which
  already handles sign-in, hosts and enterprise servers.
- Merging, closing or checking out the pull request in the reviewer's own
  working tree.

## Assumptions & constraints
- `gh` is installed and signed in. Without it, `goreview pr` stops with a
  message saying what to run (`gh auth login`). Nothing else changes.
- goreview runs inside a clone of the pull request's base repository, or a
  fork with a remote pointing at it. `gh` resolves the repository the same
  way it does for `gh pr view`.
- Loading speed stays as it is: the fetch happens before the diff, and a
  reload that finds no new push costs one `gh` call and one `git fetch`.

## Affected areas
- `github/` (new): runs `gh`, parses its JSON, fetches the refs.
- `session/`: a pull request becomes a source of diff arguments, so
  `Loader` and `Commits` work on it unchanged.
- `cmd/goreview/`: the `pr` command, header, description panel and reload.
- `store/`: what each pull request was last reviewed at (phase 2).
- `codeview/`: review threads and annotations as rows (phase 3).
- `ask/`: the description and threads in the prompt (phase 3).

## Phases
- [x] **Phase 1 — Open a pull request**: `goreview pr <number|url>` reads
  the pull request through `gh`, fetches its head and base into
  `refs/goreview/`, and reviews `base...head`. `goreview pr` alone opens
  the current branch's pull request. A header shows number,
  title, author, branches and state; a key opens the description. `r`
  fetches again. The commit picker, checks, notes and export work as for
  any range. Navigation uses the checkout when it is at the pull request's
  head, else a worktree at the head.
- [x] **Phase 2 — Pull request list, switching, "since last review"**: `p`
  lists open pull requests, those waiting for your review first, and opens
  the one picked in place: review, header, description, worktree and
  commit picker follow it, and returning to one reopens the file you were
  on. The list also shows at startup when `goreview pr` finds no pull
  request for the branch. Each pull request remembers the head it was last
  reviewed at, and the commit picker gets "since last review" as a range.
- [x] **Phase 3 — What is already on GitHub**: review threads shown
  read-only under the lines they are on, with author, replies and
  resolved state; CI results in the header, and check annotations on their
  lines. Ask AI gets the description and the threads. With
  `github.detect`, a plain `goreview` looks up the branch's pull request
  in the background and shows its header, threads and CI beside the local
  diff.
- [x] **Phase 4 — Write back**: Ctrl+S opens a panel listing the notes
  that will be posted as line comments, and those that can't be. An overall
  message and the kind (comment, approve, request changes) go with it, and
  Enter sends it as one review. Notes already posted are not posted again.
  Right-click a thread to reply to it or resolve it. With
  `github.markViewed`, a file is marked viewed on GitHub when every change in
  it is checked.

## Design notes

### Command
- `goreview [-C dir] pr [number|url|branch]`, the forms `gh pr view`
  takes. With none, `gh pr view` finds the pull request of the current
  branch, by its upstream or its name. If there is none, phase 1 stops
  with a message and phase 2 opens the picker. Without `pr` the arguments still go to git diff, as now. A
  revision named `pr` would be shadowed; `goreview -- pr` reaches it.
- The window title and the export title become `#123 Title`.
- `-export` works too: it fetches, loads and prints the notes.

### Reading the pull request (phase 1)
- One call: `gh pr view <arg> --json number,title,url,author,body,state,
  isDraft,baseRefName,headRefName,headRefOid,
  headRepositoryOwner,isCrossRepository`. Parsed into `github.Pull`.
- The fetch uses the base repository's remote: the git remote whose URL
  matches the repository `gh` resolved. With no match, goreview stops and
  names the repository, rather than fetching from a guess.
- `git fetch <remote> +refs/pull/<n>/head:refs/goreview/pr/<n>/head
  +refs/heads/<base>:refs/goreview/pr/<n>/base`. GitHub serves
  `refs/pull/<n>/head` from the base repository for forks too, so forks
  need no extra remote. Own refs leave the reviewer's branches and working
  tree alone, and keep the commits safe from `git gc`.
- After fetching, the head ref must match `headRefOid`. If a
  push lands between the two calls, goreview reads the pull request again,
  once.
- The diff is `refs/goreview/pr/<n>/base...refs/goreview/pr/<n>/head`, which
  is GitHub's own comparison (from the merge base). It goes to the existing
  `Loader` as arguments, so scope, checks, notes and reload work unchanged.
  `session.Commits` already handles `A...B`, so the commit picker lists the
  pull request's commits.

### Checks and notes
- Same store, same content ids. A change reviewed locally before the pull
  request was opened is still checked in it, and the reverse. After a
  rebase or force-push only changes whose content or surroundings changed
  come back, as for any new revision.

### Navigation (phase 1)
- Navigation reads files from disk. When the checkout's `HEAD` is the pull
  request's head commit (the reviewer is on the branch and up to date),
  navigation and Ask AI use the checkout, and no worktree is made.
  Uncommitted work in the checkout is ignored by the diff but seen by
  navigation, as for any range today.
- Otherwise the checkout is on another branch or behind, and goreview keeps
  a detached worktree at the head:
  `git worktree add --detach <common-dir>/goreview/pr/<n> <head>`, moved
  with `git checkout --detach` on reload. The navigator and Ask AI run
  there.
- A worktree is visible in `git worktree list`. `goreview pr -prune`
  removes those of closed pull requests. Open question whether to prune
  without being asked.
- On reload, if the checkout no longer matches the head (a new push), the
  view switches to a worktree, and back when it matches again.
- Making the worktree takes about as long as a checkout. It is made in the
  background, so the diff shows first and navigation waits for it, as it
  already waits for its index.

### Header and description (phase 1)
- The header line above the code: `#123 Title · author · base ← head ·
  open` (or `draft`, `merged`, `closed`). Merged and closed pull requests
  still load. The state is just shown.
- `i` opens the description in a panel like Ask AI's: Markdown shown as
  text, wrapped, scrollable, Escape closes. `i` is free today.

### Reload (phase 1)
- `r` reads the pull request again and fetches. If the head moved, the
  footer says `New push: abc1234 → def5678` along with the usual
  "n new, m gone" summary. If not, the summary says nothing changed.
- A selected commit that is gone after a force-push falls back to all
  commits, as the picker already does for a hash it cannot find.
- No polling. goreview fetches only when the reviewer presses `r`.

### Built (phase 1)
- `github` package: `Client` runs `gh` (`Program` swaps in a fake for
  tests), `Open` reads and fetches, `FindRemote` picks the remote,
  `Worktree.Prepare` makes or moves the worktree, `Prune` cleans up.
  `cmd/goreview/pull.go` has the header, description and reload.
- **Merged pull requests** (not in the plan): once merged, the head is in
  the base branch and `base...head` is empty. For a merged pull request the
  base side is the merge commit's first parent, the base as it was when
  merged. That holds for merge, squash and rebase merges. When that commit
  can't be found, the current base is used.
- **Remotes match by owner and name**, and the host only breaks ties: an SSH
  host alias (`work-github:owner/repo`) renames the host. Planned: match by
  URL.
- **Push between reading and fetching**: read again once by number. If the
  head still differs, the fetched commit is used. It is what the server has.
- **Header**: a row above the code view, empty without a pull request, so
  it takes no room. It ends with `i: description`. The description is shown
  as plain text, Markdown unrendered.
- **Navigation root**: when the root switches between checkout and
  worktree, the index and the opened source files are dropped, since their
  locations are under the old root. Changed Go files already come from the
  diff (the index overlay), so the worktree matters for the files the diff
  doesn't touch.
- **Worktree in the background**: `navigator.prepare` runs before the index
  is built, on the index's goroutine. The AI agent runs in the checkout until
  the worktree exists.
- **No `baseRefOid`**: older `gh` doesn't have the field, and asking for
  it fails the whole call. The base comes from the fetched branch, so it
  isn't needed. Found on the first real run.
- **Errors** from `goreview pr` are gh's own words, with no timestamp or
  exit status. For a branch with no pull request, goreview also suggests a
  number, or `goreview origin/<default>...HEAD` to review the branch
  without one.
- **`-prune`** asks `gh` for each fetched pull request's state and keeps any
  it can't read. It prints what it removed.
- **`goreview -- pr`** reaches a revision named `pr`, as planned.
- **Not tried against real `gh`**: it isn't installed where this was built.
  Tests and an end-to-end run use a fake `gh` script and a local origin
  serving `refs/pull/7/head`. The JSON field names come from `gh pr view
  --json`'s documentation.

### Pull request list (phase 2)
- `gh pr list --json number,title,author,isDraft,headRefName,updatedAt`,
  run twice: with `--search review-requested:@me` for the first group,
  then all open ones, without the first group's. Read in the background
  each time the list opens, so it's always current, with "Loading…" until
  then. No polling.
- `p` opens it as a panel under the code, like the references list: a
  filter input above the list. Typing filters by number, title, author or
  branch; Up / Down move; Enter or a click opens; Escape closes. Opened on
  the key's release, so the `p` doesn't land in the filter.
- Each row: `#123 Title · author · 3 h ago`, `draft` when it is one, and a
  mark on the one open now. The list is in a `fixedHeight`.
- Only in `goreview pr`. Plain `goreview` says `p` needs `goreview pr`: it
  reviews a local range, and the list would replace it.
- At startup, `goreview pr` on a branch with no pull request opens with an
  empty review and the list open, instead of stopping. `-export` still
  stops with the message, since there's no window to pick in.

### Switching (phase 2)
- Opening one fetches in the background, with `Fetching #123…` in the
  status. The review on show stays usable until the new one is ready, then
  it is swapped in the way reload swaps: files, picker, index, header,
  description. A failed fetch leaves the review as it was.
- Each pull request has its own worktree, so moving between them doesn't
  check anything out again.
- The place in each pull request, the file shown, is kept in memory for
  the session. Returning reopens it. The commit picked goes back to all.
- Checks and notes are keyed by content, so nothing is lost by switching.
- Not planned: how much of each pull request is reviewed, in the list. It
  would need every pull request's diff loaded. Maybe later, for those
  opened before.

### Since last review (phase 2)
- "Last reviewed" is the head on show when the reviewer last checked or
  unchecked a change in that pull request, not just opened it.
- It is kept as one ref, `refs/goreview/pr/<n>/seen`, and nothing else:
  the ref is the record, and it keeps the commit from being collected after
  a force-push. (Planned with a `pulls.json` beside it as well; the ref
  alone holds all that is used.) `-prune` removes it with the others.
- The ref moves on the first check after a new head is on show, not on
  every check.
- The commit picker gets `Since last review (abc1234)` right after "All",
  when that commit isn't the head on show. The diff is `seen..head`. After
  a rebase it holds the rebase's noise too, but content ids keep the
  unchanged parts checked. The entry is worked out at each load, so after
  the first check it stays until the next reload.

### Built (phase 2)
- `github.List` makes the two `gh pr list` calls (`--state open --limit
  200`) and merges them. `github.Seen` / `MarkSeen` read and move the seen
  ref; `-prune` now removes every ref under the pull request.
  `cmd/goreview/pulllist.go` is the panel, `pull.go` the switching.
- **The age in a row** is when the pull request last changed
  (`updatedAt`), with the picker's "3 h ago" wording.
- **Switching loads before it changes anything**: the review is loaded into
  a copy of the loader, and only once that works are the header, picker,
  worktree and review swapped. A failure leaves the old pull request on
  show. `r` waits while a fetch is under way.
- **Picking the one already open** says so instead of closing the list. The
  pick arrives inside the UI's update, where removing the panel isn't safe.
- **Seen moves on unchecking too**: it is any check made. Picking one
  commit and checking in it also counts, since the head on show is the same.
- **Fetching shows in the status**, where indexing shows, not as a footer
  notice that could fade first.
- **No-PR start**: an empty review, the list open, and a banner saying so.
  `r` says to use `p`. `-export` still stops with the message.

### Added in phase 2, asked for along the way
- **Resizable panes**: every pane under the code (description, Ask AI,
  references, pull request list) has a draggable top edge with a grip. It
  goes no lower than 80 px and always leaves 160 px of the code above, both
  scaled. A pane keeps its height while the tool runs.
- **Markdown descriptions**: the `markdown` package renders GitHub Markdown
  as BBCode colour tags. The text area has one font, so there are no sizes
  or weights, only colours. Covered: headings (a top one underlined), bold,
  italic, strikethrough, code spans and blocks, links (the address dimmed
  after the text), bare URLs, `@mentions` and `#123`, images as `[image:
  alt]`, bullets, task lists, numbered lists, quotes, rules, and aligned
  tables. HTML comments (PR templates) and tags are dropped. Line breaks are
  kept, as GitHub keeps them in descriptions.
- **BBCode in the text**: a literal `[color` or `[link` would be read as a
  tag. A no-break space after the bracket stops that, since the lexer trims
  spaces but not that one. The font has no zero-width character, so a
  zero-width joiner would draw as a box.
- Links aren't clickable. The text area could make them so, but opening a
  browser is a new kind of action, left for later.

### Threads and CI (phase 3)
- Threads: `gh api graphql` for `pullRequest.reviewThreads` (path, line,
  side, isResolved, isOutdated, comments with author, body and time). `gh pr
  view --json comments` lacks line positions, so GraphQL is needed.
- A thread is a row group under its line, like a note but in another
  colour, folded to one line (`author: first line… (3 replies)`). Resolved
  and outdated threads start folded. Clicking one unfolds it. A key shows or
  hides all threads.
- A thread's line is on the old side (`LEFT`) or the new (`RIGHT`). It is
  placed through the existing line maps. An outdated thread whose line is
  gone is listed at the top of the file.
- CI: `gh pr checks --json name,state,link` gives the header summary
  (`✓ 12  ✗ 1  ● 2`). Check-run annotations (`gh api
  repos/{o}/{r}/check-runs/{id}/annotations`) show on their lines with
  their level and message.
- Fetched with the pull request on load and reload, in the background. The
  code shows first.

### Detecting the branch's pull request (phase 3)
- Off by default: plain `goreview` stays git only, needs no `gh`, makes no
  network call, and works offline. `github.detect: true` in either config
  file turns it on.
- After the diff shows, `gh pr view --json ...` runs in the background for
  the current branch. No pull request, no `gh`, or a failure: nothing shows,
  and the failure is logged, not put in the footer.
- Found: the header line, CI summary, annotations and threads appear, as for
  `goreview pr`. The diff stays the one asked of git. Nothing is fetched,
  since the branch is already local.
- Threads are placed on the pull request's head. Where the local diff
  differs (uncommitted work, unpushed commits, being behind), a thread whose
  line can't be found through the line maps is listed at the top of its
  file, as outdated ones are. A line that moved but still matches by
  content keeps its thread.
- This is mainly the author's case: work on your own branch and see the
  reviewers' threads beside the code while addressing them.
- `r` looks the pull request up again with the diff.

### Ask AI context (phase 3)
- The prompt gains the title, the description, and the threads on the
  change in focus, ahead of the change itself. Capped: description at 4 kB,
  threads at 4 kB, so a long pull request doesn't swamp the change.

### Built (phase 3)
- **One GraphQL call** (`github.Client.Discussion`) reads threads, and the
  head's checks with their annotations through `statusCheckRollup`
  (differs from the plan's `gh pr checks` and REST annotations): one call,
  check runs and commit statuses alike, and no `gh pr checks` exit codes to
  read around. It reads the first 100 threads, 50 comments each, 100
  checks, 50 annotations each.
- **Annotations in the code view** are generic (`codeview.Annotation`):
  key, line, label, tone, summary, body, open. The app makes them from
  threads and check messages. They sit under the row showing their line,
  either side in the split layout, and keep that line out of folds. Labels
  are four letters, as `note` is: `talk`, `fail`, `warn`, `info`.
- **Open or closed**: a thread under discussion starts open, a resolved or
  outdated one closed, as does one at the top of its file. Failures start
  open, warnings and notices closed. A click toggles one; `t` opens all in
  the file, or closes all when all are open. The choice is kept by key
  across reloads.
- **Placing**: by number on its side, checked against the line's text from
  the first comment's diff hunk. A line that reads otherwise is looked for
  by its text up to 40 lines away, nearest first (the open question,
  settled for now). Not found, or outdated: the top of the file, with "was
  line N". Check messages have no text, so they go by number.
- **Checks** count in the header line: `checks: 1 failed, 1 running, 12
  passed`. Go Mono has no ✓ ✗, so words.
- **Read in the background** whenever the pull request is read: on open,
  reload and switch. A read for another pull request or head is dropped. A
  failure is a footer notice in `goreview pr`, and only logged with
  `github.detect`.
- **Ask AI** gets "The pull request:" (title and description, cut at 4 kB)
  first, and "Review threads on it:" (on the change's lines or the unit's,
  cut at 4 kB) last, after the code (differs: the plan put threads first;
  after the code they read as comments on it).
- **`github.detect`**: after the window opens, `gh pr view` for the branch
  runs in the background. Found, the header, description, threads and
  checks appear, and `p` works; the diff, navigation, picker and "last
  reviewed" are untouched. Opening another pull request from `p` turns it
  into `goreview pr`. `r` looks the pull request up again.
- `goreview.sample.yaml` has `github.detect`.

### Write back (phase 4)
- **Only in `goreview pr`.** With `github.detect` the diff is local and may
  not be the pull request's, so sending says to open it with `goreview pr`.
  Replies, resolving and viewed files work in both: they name a thread or a
  path, not a line.
- **Where a note goes**: the pull request's whole diff (`base...head`) is
  loaded again, and each note finds its change there by the change's
  content id, as checks do. So a note written while reviewing one commit, or
  "since last review", still lands on GitHub's line. A change with added
  lines gets the comment on the new side, over its added lines; one that
  only removes, on the old side, over its removed lines. A note whose change
  isn't in the pull request's diff (a commit's change undone later) is
  listed as not postable.
- **The panel is the dry run and the confirmation**: it lists each comment
  (path, lines, first line of the note), the notes it can't post, and those
  already posted. An input takes the overall message. Tab switches between
  comment, approve and request changes. Enter sends; Escape closes it and
  nothing is sent. A comment with no notes and no message is refused, as
  GitHub would.
- **One call**: `POST repos/{owner}/{repo}/pulls/{n}/reviews` with the head
  commit, the kind, the message and every comment. The review is submitted
  at once, never left pending.
- **Posted once**: each posted note is remembered by its change id and the
  note's text, in `.git/goreview/posted/<n>.json`. Sending again skips it.
  An edited note is new text, and is posted again.
- **Threads**: right-click a thread's row for Reply… (the note editor's row
  takes the reply; Enter sends) and Resolve or Unresolve. GraphQL
  `addPullRequestReviewThreadReply`, `resolveReviewThread`,
  `unresolveReviewThread`. The threads are read again after.
- **Viewed files**: `github.markViewed: true` marks a file viewed when its
  last change is checked and unmarks it when one is unchecked (GraphQL
  `markFileAsViewed`, `unmarkFileAsViewed`). Only you see GitHub's viewed
  marks, so this sends without asking. Off by default.
- **Sending blocks the window**, as fetching does, but Escape doesn't
  cancel: what is sent may already be on GitHub.

### Built (phase 4)
- `github.Client`: `SendReview` (REST, the body on gh's standard input),
  `Reply`, `Resolve` and `MarkViewed` (GraphQL mutations). Pull requests
  now read `id`, and threads their node id. gh's errors name the call
  without its flags.
- `github.Posted` in `.git/goreview/posted/<n>.json`: change id to a hash
  of the note's text. Unreadable is an error, so nothing is posted twice.
- `planReview` (cmd) loads the whole diff with the store's notes, so notes
  from every range of the pull request are found, not only the one on
  show. A change with added lines is commented over them on the new side
  (multi-line with `start_line`), else over its removed lines on the old
  side.
- **The panel**: title with the kind (`[comment] · approve · request
  changes`, ↑ ↓ to step; Tab was left alone, the UI may use it for focus),
  the preview, the message. Refused before sending: a comment with no notes
  and no message, and request changes with neither. GitHub may refuse more
  (approving your own pull request); its message shows in the footer and the
  panel stays open.
- **Background work**: `runBlocked` runs a send, reply or resolve with the
  window blocked and no Escape, then reads the threads again.
- **Replies** get their own row, like the note editor's, with its own
  placeholder. A click elsewhere only takes the keys away; only Enter sends,
  since a reply is public (differs from notes, which save on a click
  elsewhere). Empty sends nothing.
- **Viewed** marks go in the background without blocking; a failure is a
  notice. goreview unmarks only files it marked, so a file marked viewed on
  GitHub by hand stays so (not in the plan).
- `goreview.sample.yaml` has `github.markViewed`.
- **A posted note hides** once its thread is read back and holds a comment
  with the same text on the change's lines: the thread shows it. Edited
  since, or its thread not read yet, it shows (found on first use).
- **An open thread** is headed by its first comment's author and age, with
  every comment in full under it; closed, it is one row with the first
  line (found on first use: the first comment showed twice).

## Open questions
- Prune worktrees of closed pull requests automatically, on `goreview pr`
  with no number? Only with `-prune` for now.
- Does "last reviewed" mean the last check made, or the last time
  every change was checked? Proposed: last check made.
- Comments on lines outside GitHub's diff context aren't possible; every
  note is on a changed line, so this shouldn't arise. Check against real
  pull requests.
- Does GitHub take a comment review with line comments and no message?
  Allowed here; check.
- Placing threads by content: 40 lines for now. Check against real pull
  requests.

## Revision history
- v1 (2026-12-07): draft. Four phases proposed (fourth undecided), five open
  questions. Grew out of phase 10 of the review tool spec.
- v2 (2026-12-07): context detection. `goreview pr` alone opens the
  current branch's pull request (phase 1). The checkout is used when it is
  at the head (phase 1). Opt-in `github.detect` for plain `goreview`
  (phase 3). The picker moved to "no number and no branch pull request".
- v3 (2026-12-07): phase 1: `goreview pr`, fetch into `refs/goreview/`,
  header, `i` description, reload with "New push", checkout or worktree for
  navigation, `-prune`. Merged pull requests compare from the merge
  commit's first parent. Remotes match by owner and name. Subcommand and
  worktree questions closed as proposed. Not tried against real `gh`.
  `baseRefOid` dropped after the first real run: older `gh` lacks it.
- v4 (2026-12-07): phase 2 widened: `p` lists pull requests in the app and
  switches between them in place. The startup list moves into the app.
- v5 (2026-12-07): phase 2: `p` list with filter, switching in place with
  places kept, no-PR start with the list, "since last review" from one
  `seen` ref (no `pulls.json`).
- v6 (2026-12-07): resizable panes under the code; Markdown in
  descriptions (`markdown` package).
- v7 (2026-12-07): phase 3: threads and check messages under their lines,
  checks in the header, the pull request and threads in questions,
  `github.detect`. One GraphQL call for all of it; threads placed by text
  within 40 lines. Phase 4 still undecided.
- v8 (2026-12-07): phase 4 deferred; nothing is written to GitHub.
- v9 (2026-12-07): phase 4 back on, designed: one review per send,
  placed by change id on the whole diff, posted notes remembered, thread
  replies and resolving, opt-in viewed files.
- v10 (2026-12-07): phase 4: Ctrl+S sends notes as one review from a panel
  that shows what will be posted; replies and resolving from a thread's
  menu; `github.markViewed`. Not yet tried against real GitHub.
