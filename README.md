# goreview

A desktop tool for reviewing code changes, made for reviewing AI-written code.
It shows each changed file whole, folds the unchanged code around every
change, and lets you check changes off one by one. Checks survive restarts and
new commits, so after a fix only the changes that changed need another look.

- Works on any git repository.
- Notes on changes, or on any lines you select, export as Markdown, to hand
  back to the author.
- Go code gets go-to-definition and find-references.
- Ask an AI agent (Claude, Codex, Gemini) about a change.

## Install

Needs Go 1.26 and git. On Linux, also the X11 and OpenGL headers:

```bash
sudo apt install gcc libc6-dev libgl1-mesa-dev libxcursor-dev libxi-dev \
  libxinerama-dev libxrandr-dev libxxf86vm-dev libx11-dev pkg-config
```

Build from a clone. `go install ...@latest` does not work, because `go.mod`
pins a fork of [ebitenui](https://github.com/wolfgarnet/ebitenui) with a
`replace` line.

```bash
git clone git@github.com:wolfgarnet/goreview.git
cd goreview
go build -o goreview ./cmd/goreview
```

## Use

```bash
goreview -C ../some-repo                 # working tree vs HEAD, staged included
goreview -C ../some-repo master...HEAD   # a branch
goreview -C ../some-repo HEAD~3          # the last three commits
```

Arguments after the flags go to `git diff` unchanged; none means `HEAD`.
Untracked files are in no diff: `git add -N <file>` shows a new file without
staging it. `-fontsize` sets the code size before HiDPI scaling, over the
configuration's.

## Pull requests

```bash
goreview -C ../some-repo pr 123      # a GitHub pull request
goreview -C ../some-repo pr          # the current branch's pull request
goreview -C ../some-repo pr -prune   # remove what closed pull requests left behind
```

`pr` needs the [`gh`](https://cli.github.com) command, signed in, and a git
remote pointing at the pull request's repository. It takes a number, a URL
or a branch, as `gh pr view` does. The pull request's commits are fetched into
`refs/goreview/pr/<n>/`; your branches and working tree are left alone. The
review is GitHub's comparison, from the merge base, and has the commit picker
like any range. A line above the code shows the title, author, branches and
state; `i` shows the description, with its Markdown in colour: headings,
emphasis, code, links, lists, task lists, quotes and tables. `r` fetches again and says when the author
has pushed. While a pull request is fetched, on `r` or when opening
another, the window is dimmed and takes no input, so nothing you click
meanwhile lands when it is done; Escape cancels.

`p` lists the open pull requests, those asking for your review first. Type to
filter, ↑ ↓ to move, Enter to open one in place. Going back to one reopens the
file you were on, and checks are kept by content, so nothing is lost by
switching. When the branch has no pull request, `goreview pr` opens with the
list.

Review threads show under the lines they are on, with every comment, its
author and when. Resolved and outdated ones show as one line; click a
thread to open or close it, and `t` opens or closes them all in the file. A
thread whose line is gone, or no longer reads as it did, is listed at the
top of its file. The line above the code counts the checks (`checks: 1
failed, 12 passed`), and the messages checks leave on lines (a linter's,
a test's) show under them like threads. Ask AI gets the pull request's
title and description, and the threads on what you ask about.

**The whole discussion.** `d` lists everything said on the pull request,
oldest first: the comments in its conversation, each review with its state
and message, and every review thread with its file, line and state, wherever
it is. Click one to read it in full; a thread also takes you to its line,
opening its file at the pull request's head when it isn't in the review.
After them come the checks on the pull request's head, failing ones on top,
each with what ran it, how it went and how long it took, and how many
messages on lines it left. A check selected shows its output and a link to
its page, and lists its messages under it; a click on one goes to its line.
Two buttons on the panel filter it: "Unresolved only" leaves unresolved
threads, "Hide bots" leaves out what bots wrote (also when stepping
through threads with `.` and `,`). Bots are marked "(bot)". The header counts threads, unresolved ones and
comments. A bar beside the code marks the lines each thread is about (all of them, for
a comment on several lines), dim once resolved or outdated; an open thread,
or the one picked in the panel, also has its lines boxed. Right-click a
thread, in the panel or under its line, to reply,
resolve or unresolve it, or have the AI explain it or answer a question on
it: it is given the thread, the change or lines it is on, and the pull
request.

**Sending your review.** Ctrl+S opens a panel that lists exactly what will
be posted: each note as a line comment (file and lines), the notes that
can't go because their change isn't in the pull request's diff, and how many
were posted before. Write an overall message if you like, pick comment,
approve or request changes with Ctrl+↑ ↓, and Enter sends it all as one
review; the message can span lines, as notes do. Each send starts as a
comment; an approval or a request for changes asks for Enter again, and
editing the message or the choice asks again.
Escape closes the panel and sends nothing. A note goes on its change's added
lines, or its removed lines when it only removes, and is found on the pull
request's whole diff by its content, so notes written while reviewing one
commit, or since your last review, land on the right lines. A note is posted
once; edit it and it goes again as a new comment. A note on selected lines
becomes a line comment over exactly those lines when they lie in one of the
pull request's hunks (the changes and 3 lines around them). Otherwise — lines
further away, across two hunks, or in a file the pull request doesn't touch —
it goes in the review's message as a link to its lines, which GitHub shows as
a snippet, with the note under it; the panel lists which go where. A note on
a file the pull request doesn't touch goes only to the pull request it was
written for. Once posted, it is labelled `posted`, or hidden when a thread on
its lines shows it. Right-click a thread to
reply to it (Enter sends) or resolve it. With `github.markViewed: true`, a
file is marked viewed on GitHub when you check its last change, and unmarked
when you uncheck one, but only while the whole pull request is on show in
`goreview pr`: not with one commit picked, nor for a pull request
`github.detect` found. Nothing else is written to GitHub, and nothing at all
without you asking.

With `github.detect: true` in your configuration, plain `goreview` looks up
the current branch's pull request in the background and, when there is one,
shows its line, description, threads and checks beside your local diff. It
fetches nothing, and the diff stays the one you asked git for. Without `gh`,
or without a pull request, it shows nothing. This is for working on your own
branch with the reviewers' threads beside the code.

Each pull request remembers the head you last checked a change at. When the
author has pushed since, the commit picker offers "Since last review", the
diff from that head to the new one.

Go navigation and the AI agent work at the pull request's head: in your
checkout when it is at that commit, otherwise in a worktree goreview keeps
in `.git/goreview/pr/<n>/`. `pr -prune` removes the worktrees and refs of
pull requests that are no longer open. A revision named `pr` is reached with
`goreview -- pr`.

## Browse

`goreview browse [revision]` opens the repository to read it, not to
review: its files as a tree on the left, every folder folded, and
a file whole on the right. A click on a folder folds or unfolds it, on a
file shows it. Without a revision it shows the working tree, as on disk;
with one, that commit's files. `Shift Shift` finds a file and shows it;
`Alt+←` and `Alt+→` go between the files shown. Checks, notes and the
other review keys are off; Go navigation works in the working tree.

`B` switches between reviewing and browsing in the same window. From a
review it browses what you review (the commit picked, the range's last
commit, or the working tree when the review holds uncommitted changes), at
the file and line on show; `B` again returns to the review as you left it.
Started as `goreview browse`, `B` reviews the uncommitted changes.

`L` shows the branch's history in place of the tree, newest first: hash,
day, author and subject. `F` shows the history of the file or folder picked
in the tree, a file's followed through its renames. A click on a commit
shows its change as a review does, read only, with its message above the
code; `<` and `>` step to the older and newer commit, `[` `]` and `n` `N`
through its files and changes, and `Alt+←` goes back to where you were.
`L` again or Escape returns to the tree. The history is read 300 commits at
a time; its last line reads more. A file's history also says how many of its
lines each commit added and removed.

`b` shows who last changed each line beside a file browsed: the commit's
hash, day and author on the first line of each run, the older half of the
file's commits dimmed, and "not committed" for lines changed on disk.
Hovering a run shows the commit's whole message above the code; a click
shows its change at that line. `b` again hides it; while on, it follows you from file to file.

## Keys

**Anything, by name.** Tap `Shift` twice to open a box over the code that
finds actions by name, each with its key, so you needn't remember them, and
files and text. Type a few letters of a name in order (`nxf` finds "Next
file", `rowsgo` finds `codeview/rows.go`); ↑ ↓ pick, `Enter` runs, `Escape`
closes. `:40` goes to line 40 of the file on show, `rows.go:40` to a line of a file
named by its path or the end of it. It opens with what you typed last time,
selected: `Enter` runs that
again, typing replaces it. Files are the review's first, then the repository's. From three
letters on, lines holding what you typed show too, the review's first, then
the repository's (plain text, ignoring case, up to 200). Go functions,
methods, types, constants and variables are found by name once navigation
has read the module (`Client.FetchAll` for a method), and so are your notes
and the pull request's threads by what they say. Empty, it lists
what you ran last first. Only actions possible now are listed: no "Write a
note on the change" without a change in focus.

| Key | Does |
|---|---|
| `Shift` `Shift` | find any action, file, symbol, text, note, thread or setting, and go there |
| `n` / `N` | next / previous change, across files |
| `u` | next unreviewed change |
| `x` / `Enter` | mark the change reviewed and go to the next unreviewed one |
| `Space` | toggle the change in focus; checking it goes on to the next unchecked change |
| `Shift+Space` | check every change in the file, or uncheck them all when all are checked |
| `e` | open every fold / close them all |
| `s` | switch between the unified and the side-by-side layout |
| `[` / `]` | previous / next file |
| `r` | reload: run the diff again, keeping checks and your place |
| `c` | write or edit the note on the change, or with a selection, a note on the selected lines (Enter or a click elsewhere saves, Escape cancels, empty removes) |
| `m` | export every note as Markdown: copied, and written to `.git/goreview/notes.md` |
| `g` | list the changes by group or by file |
| `Shift`+`G` | group the changes by what they do, with the AI agent |
| `-` `+` | broader or finer groups |
| `a` | ask an AI agent about the change in focus (see below) |
| right-click, `Shift+F10` | the menu: explain or ask about the selection, the Go name, the change, or the function or block around the line; go to definition, references; mark, note, copy |
| `i` | show or hide the pull request's description |
| `d` | show or hide the discussion: the pull request's comments, reviews and every thread; click one to read it, a thread to go to its line |
| `.` `,` | go to the next or previous unresolved thread, file by file and line by line |
| `p` | list open pull requests and open one (in `goreview pr`) |
| `t` | open or close every thread and check message in the file |
| `Ctrl+S` | send your notes to the pull request as a review (in `goreview pr`) |
| `<` / `>` | review the previous / next commit of the range (see below) |
| `B` | browse the repository at what you review, and back (see Browse) |
| `/` or `Ctrl+F` | search this file: matches highlight as you type; Enter / Shift+Enter step through them |
| `F3` / `Shift+F3` | next / previous match — also after the search is closed, bringing the last query back |
| `Ctrl`+click | go to the definition (Go code); holding Ctrl underlines what can be clicked |
| `Ctrl+Shift`+click | list every reference; click one to go there |
| `Alt+←`, `Backspace`, mouse back | go back from a definition or reference — the header shows `alt+←` while there is somewhere to go back to, and the identifier you clicked is marked on return |
| `Alt+→`, mouse forward | go forward again to where you went back from (a new jump clears it, as in a browser) |
| drag in the code | select text |
| `Ctrl+C` | copy the selection, or with none the change in focus (its new lines) |
| `Ctrl+Shift+C` | copy the change in focus as Markdown — location, diff and its note, as in the export |
| `?` or `F1` | every key and what it does, in a window over the review; type to filter |
| `Ctrl`+`,` | the settings page |
| `Escape` | close the first open thing: the right-click menu, the note editor (dropping the edit), the search row, an AI answer under way, the AI panel, the pull request list, the description, the references list, search highlights, the selection, then the tool — checks and notes are already saved |
| `j` `k`, arrows, PgUp/PgDn, Home/End, wheel | scroll |
| `h` `l`, Shift+wheel | scroll sideways |

Click the box in front of a file in the list (`[ ]`, `[-]` part done, `[x]`
done) to check or uncheck the whole file without opening it. Click a
change's box to toggle it, a fold to open it, a thread to open or
close it, and the scrollbar (one tick per change, grey once reviewed) to
jump. Drag the top edge of a pane under the code (the description, the AI
panel, references, pull requests) to resize it, and the right edge of the
file list to widen or narrow it. The line at the bottom shows the keys,
as many as fit.

## Checks

Checks are saved as you make them, in the reviewed repository's
`.git/goreview/checks.json` (shared by its worktrees, never committed). Each
change is remembered by its content: the file path, its lines, and up to three
unchanged lines either side. After a new commit, changes that are still the
same stay checked even if they moved; changes that differ come back unchecked.

After a reload, changes that were not there before carry a yellow dot, a
yellow scrollbar tick and a `*` in the file list until checked, and the footer
says how many arrived and went.

## Notes

Notes show under their change and can be clicked to edit. Like checks, they
are saved at once and keyed by the change's content: a note stays on a change
that moves. When the change is reworked, or isn't in the range you're
reviewing, its note shows at the top of its file, saying where it was ("on
a.go:10-12, no longer in this diff"): click it to edit, empty it or
right-click to delete. The export lists it with the change as it was, and
the send panel among the notes not posted. (Only notes written since goreview
started recording where notes are; older ones stay in the store, unshown.)

To note other lines — unchanged code, removed lines, or a file opened by Go to
definition — select them and press `c`, or right-click the selection and
choose **Write note on selection…**. The note covers every line the selection
touches, on one side: in the split layout the pane you selected in; unified,
the new file, or the old when only removed lines are selected. A bar beside
the lines marks it. It keeps its lines' text and finds them again after a
reload or a push, up to 40 lines away; if they're gone it shows at the top of
the file, saying where it was. Click it to edit, or right-click it to edit or
delete. Notes on selections go into the export, in line order with change
notes (notes in files outside the review under "Other files"), and into what
the AI is told about those lines. Ctrl+S sends them too (see below). Notes on
files outside the review are listed at the end of the file list ("2 notes in
other files"); click it to list them, and one of them to go there.

`goreview -C ../some-repo -export [range]` prints the notes as Markdown
without opening a window — each with its `path:lines`, the change as a diff,
and the note — ready to paste to whoever wrote the code, or for a tool to read.

## Search and copy

Search ignores case unless the query has a capital letter, looks in folded
code too (opening the fold it jumps into), and follows you to the next file.
Clicking into the code gives the keys back to the view with the matches still
highlighted; `/` returns to the search.

Notes, replies and the review's message can span lines: `Shift+Enter` starts
a new line, `Enter` saves (or sends). A note shows as written, its line breaks
and indentation kept, so a pasted snippet keeps its shape. The editor grows to six lines, then scrolls. It
moves by word with `Ctrl+Left` and `Ctrl+Right`, by row with the arrows,
`Home` and `End` (with `Ctrl`, the whole text), selects with `Shift` or the
mouse (double-click for a word), and `Tab` types spaces to the next tab
stop. `Ctrl+A`, `Ctrl+X`, `Ctrl+C` and `Ctrl+V` select all, cut, copy and
paste, a paste keeping its line breaks; `Ctrl+Z` undoes, `Ctrl+Shift+Z` or
`Ctrl+Y` redoes. On Linux the clipboard
goes through X11 (Wayland via XWayland). Text copied on X11 is served by the
tool, so it is gone when the tool exits unless a clipboard manager keeps it.
If the clipboard cannot be reached, copying says so in the footer.

## Commit by commit

When the range spans several commits — `HEAD~3`, `master..feature`,
`master...HEAD` — a list above the files picks what to review: all of it,
one commit (against its parent), or the uncommitted changes when the range
reaches the working tree. Each commit shows when it was written ("3 h ago",
"yesterday", then the date). `<` and `>` step through it. Other arguments
(paths, flags, two revisions) review the diff as given, with no list.

Checks and notes are kept by content, so a change that is the same in one
commit and in the whole range is checked in both; one that a later commit
reworked is checked separately, being different code. Reloading keeps the
commit picked while it is still in the range.

## Ask AI

Press `a` on a change to ask an AI agent about it. Your question goes with the
change's diff, its location, the code around it, its note and your selection,
and the agent runs read-only in the repository, so it can read other files
but changes nothing. The answer streams into a panel under the code, the title
saying what the agent is doing. Ask again in the same panel to follow up — the
conversation continues — and use **Save answer as note** or **Copy answer**.
Answers show their Markdown in colour; copying and saving keep it as text.
Escape stops an answer under way, and closes the panel when none is.

Every question, and grouping by what changes do, also names the
repository's documents likeliest to say what the change is for, for the
agent to read before it answers: those changed under review, those the
commit messages or pull request name, those beside the code asked about,
those on its topic (`docs/browse/` for `browse/tree.go`, or for a word of
the commit messages), and those beside the other changes. Only their paths
go in the prompt, at most six. The Ask panel lists them under your first
question, each with why it was picked; grouping lists them on its progress
screen. `ai.docs.patterns` says which files are
documents, `ai.docs.most` how many are named; 0 names none.

Right-click a change for a menu: **Explain this change** asks at once, **Ask
about this change…** opens the question box, and below them are mark
reviewed, note and copy. Right-click any line, changed or not, also in a file
opened by Go to definition, to explain or ask about what it is in: **Explain
func fetch**, **Explain type Pull**, a JSON object by its key (**Explain
scripts.test**), or an indented block by its first line. The question goes
with that unit's code and the changes under review in it. On a Go name, such
as a function called in a change, **Explain helper** sends its declaration and
where it is used, and the menu also offers go to definition and find
references. Inside a selection, **Explain the selection** asks about just
that, with the change or unit around it. **Explain the selection's
mechanics** asks how the selected code works inside its function alone,
step by step: a loop's conditions, what it changes, when it stops, its edge
cases. It goes with that function's code and nothing else (no commit
messages, pull request or documents), so the answer stays with the code,
not the product; it is offered while browsing too. Shift+F10 or the menu key opens the
menu for the change in focus. Questions you ask often go in the configuration, each becoming an
entry in the menu. The label is what the menu shows; the question can be as
long as you like, over several lines with `|`. Quick questions ask about the
selection when you right-click inside one, else the change, else the name,
else the unit. `ai.explain` rewords what each Explain entry asks, their
labels staying the same:

```yaml
ai:
  explain:
    change: |
      Explain what this change does and why it might have been made.
      Name the tests that cover it, and point out anything that looks wrong.
    unit: Explain what this code does, for someone new to the repository.
    identifier: Explain what this does and why it is called here.
    selection: Explain the selected code line by line.
  quick:
    - label: What could break?
      question: What could this change break elsewhere in the repository?
```

The agent is the first of `claude`, `codex` and `gemini` found on your PATH,
or the one `ai.agent` names, run as:

- **claude**: `claude -p` in plan mode, with the Read, Grep and Glob tools
  and no others, and only your own settings and MCP servers: a project's
  hooks and servers don't load, since the code under review may be a
  stranger's. Follow-ups use `--resume`.
- **codex**: `codex exec` in its `read-only` sandbox; follow-ups use
  `codex exec resume`. Built from Codex's documentation, not yet tried.
- **gemini**: `gemini -p` with `--approval-mode plan` (a recent Gemini CLI);
  follow-ups use `--resume`. Built from Gemini CLI's documentation, not yet
  tried. Unlike claude's, its run still reads the project's
  `.gemini/settings.json`, so ask it only about code you trust.

Any other agent works through `ai.command`, given the prompt on standard
input, its output taken as the answer; a follow-up sends the whole
conversation again. For example:

```yaml
ai:
  command: [llm, -m, gpt-4o]        # simonw/llm
  # command: [ollama, run, qwen2.5-coder]
```

`ai.agent`, `ai.command` and `ai.environment` decide what runs on your
machine, so only your own files may set them: the user file, or the
repository's private one. The repository's shared `.goreview.yaml` can be
changed by any branch, and goreview refuses it when it sets them. For
the same reason it can't turn on `github.markViewed`, which writes to
GitHub in your name.

`ai.environment` sets variables for the agent. Set in the repository's
private file, it picks the account the agent signs in with there:

```yaml
ai:
  environment:
    CLAUDE_CONFIG_DIR: ~/.claude-work   # sign it in once: CLAUDE_CONFIG_DIR=~/.claude-work claude auth login
```

## Changes by group

A large change is easier to read by what it does than file by file. Above
the file list, **By group** lists the changes in groups instead, each with
how many of its changes are checked:

- `Shift`+`G` asks the AI agent to group the changes by the functionality
  they serve. The window waits, saying how it goes; `Enter` lets it work
  on behind while you keep reviewing, with its progress above the list,
  and `Escape` stops it. It is sent every
  change, the function or type around it, its diff (up to
  `ai.groups.maxDiffLines` lines), the pull request's description and the
  commit messages. The groups nest up to three levels, in the order they
  are best read.
- A review whose prompt would pass `ai.groups.maxPrompt` bytes is
  described file by file in batches first, then grouped from those
  descriptions.
- With `ai.groups.byCommit`, each change is sent with the commit it came
  from: a strong hint in a tidy history, a misleading one in a messy one.
- Until then, and without an agent, changes are grouped by folder and file.
- After a new push or a reload, the groups stay; new changes go under
  Ungrouped, counted under the toggle until `Shift`+`G` groups again.
- `g` switches between files and groups.
- A click on a group shows its title and the AI's summary above the code,
  and goes to its first unchecked change. A click on ▼ or ► closes or opens
  it.
- While a group is selected, `n`, `N`, `u`, `Space` and `x` keep to it, in
  its order across files. Once it is all checked, `Space`, `x` and `u` go
  on to the next group with changes left.
- `-` and `+` zoom out to fewer, broader groups or in to finer ones;
  deeper groups fold into theirs.
- The selected group's changes have a coloured bar beside them; other
  changes fade. **Approve group** above the code checks all of them, and
  **Explain** and **Ask about it…** ask the agent about the group as a
  whole.
- A group the AI calls mechanical (renames, formatting, moves, generated
  code) is checked without AI. A change in it that is none of these gets a
  red bar, and the group says how many: a real change can't hide among
  tidy-ups.

The agent's groups are kept in `.git/goreview/groups/` for the range under
review, so opening it again costs nothing. A change the groups don't hold,
such as one pushed since, is listed under Ungrouped. A summary is the AI's
reading of the code, not a fact: checking the changes is still what counts.

## Go to definition

In a Go module, Ctrl+click an identifier to jump to where it is defined, and
Ctrl+Shift+click to list every use of it, the definition included, across the
module and its tests. A definition in a changed file opens in the review; one
elsewhere opens read-only ("not in the diff" in the header) — the review keys
`n`, `u`, `x`, `[`, `]` take you back to the review where you left it.

The module is type-checked in the background when the tool starts and after
each reload (`indexing Go code…` in the footer; seconds on a large module).
Changed files are read as the review shows them; files outside the diff are
read from disk, so when reviewing a commit range with other edits in the
working tree, those can be a little off. Removed lines are in no file, so
they cannot be navigated from.

## Context around a change

Unchanged code folds away, except the code unit each change sits in:

- **Go**: the whole top-level declaration — function, method, `type`,
  `var`/`const` block or imports — with its doc comment. A deleted function
  shows whole too.
- **JSON** (any file whose content parses as JSON, whatever its extension):
  the innermost object or array around the change, widened a level at a time
  while the wider one stays short.
- **Anything else**: the indentation block — up to the nearest line above
  indented less, and down to where the indentation returns to it.

A unit too long to show whole shows its first line (and for Go its last),
with fixed lines around the change. A change outside any unit gets fixed lines.

## Generated files

Files a tool made are marked `gen` in the file list, and the header says
which tool when the file names it ("generated by go-swagger"). They stay in
their place in the list. A file counts as generated when its first lines say
so (Go's `// Code generated … DO NOT EDIT.`, `@generated`, `auto-generated`,
swagger and OpenAPI headers), when `.gitattributes` marks it
`linguist-generated`, as GitHub reads it, or when it matches a pattern in
the `generated` setting.

## Configuration

Three optional YAML files, each read when present, a later one winning over
an earlier one, and all over the defaults. `.yml` works too; having both
`.yaml` and `.yml` of one is an error. Unknown keys are errors, so a typo
never silently does nothing; in the repository's shared file they are
warnings instead, so a teammate's newer goreview doesn't stop yours.

- `~/.config/goreview/config.yaml` — yours, for every repository.
- `.goreview.yaml` in the reviewed repository's root — the project's, and
  can be committed. It may not set `ai.agent`, `ai.command` or
  `ai.environment`, or turn on `github.markViewed`.
- `.git/goreview/config.yaml` — yours, for this repository alone, never
  committed: for example `ai.environment` picking a work account.

`Ctrl`+`,` shows the settings page in a window over the review, 90% of its
size: every setting's
value, where it comes from (the default, a file, or the command line), the values it
overrides, and the files themselves. Type to filter; `Escape`, `Ctrl`+`,`
or a click outside closes it.

A click on a setting, or `Enter`, edits it in a window over the page. Pick
the file it goes in (the private one at first), then
its value: one of its choices (`←` `→`), or typed. A list or a map, such as
`ai.quick` or `ai.environment`, is typed as YAML: `Shift`+`Enter` adds a
line, `Tab` indents with spaces. **Save** writes it, **Remove** takes it
out of that file so the one below decides it, and `Escape` cancels. When
that file decides the setting, it takes effect at once; when a file above
sets it, the window says so. A file is
made when missing; its other settings and comments stay as they are. A
value is checked with all the files before anything is written, and is put
to use at once.

Every setting, with its default and what it does, is in
[`goreview.sample.yaml`](goreview.sample.yaml). Copy the parts you want to
change.

`display.theme` colours the window: `dark`, the default, `light`,
`retro`, neon on an eighties night, or `salary`, light text on deep green. It switches at once, keeping everything else as it is.

You can make your own under `themes` in a settings file: a built-in base
and the colours you change, then pick it with `display.theme`. The sample
file lists every colour's name. This one is navy with gold keywords; in
`~/.config/goreview/config.yaml` it is yours in every repository:

```yaml
themes:
  dusk:
    base: dark
    colours:
      background: "#202a44"
      syntax: {keyword: "#ffd700"}
display:
  theme: dusk
```

To start from the theme you have, tap `Shift` twice and run **Copy the
theme to the settings**: it writes the theme in use, every colour of it,
into the private settings file as a theme of its own, say `retro-copy`,
and picks it. Change its colours on the settings page, under `themes`;
the window follows as you save.

To try a setting, tap `Shift` twice and type part of its key (`tabw` finds
`display.tabWidth`; "settings" offers them all). Each shows its value, and
what it does under the list. `Enter` flips a switch, offers a choice's
values, or edits a number or text in the box; once set, the box closes and
the change takes effect at once, until goreview exits. The font size and
`github.detect` are read only at start: they show, but are set in a file.
Lists and maps are edited on the settings page. `activity.people` is edited there
with buttons: Add person, and for each person Add address; a click on a
name or an address changes it.
