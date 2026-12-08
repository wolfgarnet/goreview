# Change groups — Living Spec

## Goal
A large pull request, AI-written ones especially, is several pieces of
functionality woven through many files. Read file by file, the reviewer has
to rebuild that structure in their head. Instead, the configured AI sorts
the changes into groups by what they do. Each group gets a title and a
short summary. Groups nest, from broad themes down to single behaviours.

The reviewer then:
- picks a group and sees its changes highlighted across files;
- steps through them, and approves the group as a whole;
- zooms out to fewer, larger groups or in to more, smaller ones.

## Non-goals
- Trusting the AI. A summary is a claim to check against the code.
  Approving a group means its changes were reviewed, as checking them
  does today. Nothing is approved on the AI's word.
- Splitting a change. A change (what `n` steps to and a check marks) is the
  smallest thing grouped. One holding two concerns goes to the group it
  serves most.
- Grouping across pull requests or commits. One review is grouped at a time.
- Editing groups by hand: renaming, moving a change, merging. See open
  questions.
- Sending groups to GitHub. They are the reviewer's own map.

## Assumptions & constraints
- **The AI:**
  - The configured agent (`ai.agent` or `ai.command`) is run as Ask AI
    runs it, in the repository's folder, without a window of its own.
  - It is asked for JSON and its answer is checked. An answer that doesn't
    parse, or leaves changes out, is repaired where it can be (below) and
    otherwise said to have failed. It never half-applies.
  - Never called in tests: a fake shell agent answers there.
- **Identity:** a change's `ID` comes from its content, so a group's
  changes are found again after a reload, and mostly after a push. Checks
  already work this way.
- **Saving:** grouping a large pull request takes the agent a minute or
  more. The result is kept in `.git/goreview/groups/<key>.json`, and
  opening the review again costs nothing. The key is the range under
  review, the commit picked included (not the head: see phase 1 built).
- **Responsiveness:** grouping runs in the background and can be
  cancelled. The window stays usable, and the file list works as now until
  groups arrive.
- **Without an agent:** groups are made by Go package and folder. The view
  works the same, without summaries.

## Affected areas
- `groups/` (new):
  - the model: a tree of groups, changes by ID;
  - building the prompt and reading the answer;
  - checking and repairing the answer;
  - grouping by package and folder;
  - saving.

  Uses `review` and `ask`, not ebiten.
- `cmd/goreview/`:
  - the file list's By group view;
  - the group header, stepping and approving;
  - zoom;
  - the background run and its progress.
- `codeview/`:
  - a coloured bar beside the changes of the group in focus, as scopes
    have;
  - dimming the other changes;
  - stepping limited to a set of changes.
- `store/`: groups saved per key.
- `config/`, `goreview.sample.yaml`: `ai.groups.prompt` (the instructions,
  replaceable) and `ai.groups.maxDiffLines` (how much diff per change is
  sent).
- `README.md`.

## Phases
- [x] **Phase 1 — Group and show**:
  - "Group changes" (command line, and a key) asks the agent in the
    background, with a progress line.
  - The answer is checked and saved.
  - The file list gets a "By group" toggle: groups with their title and
    their changes checked out of all, nested.
  - Selecting a group shows its summary above the code, and goes to its
    first change.
  - Without an agent, the same view is grouped by package and folder.
  - The AI is given the commit messages (subjects and bodies) as the
    author's account: for a range as its description, for a pull request
    after its description. Ask AI's questions get them too.
- [x] **Phase 2 — Step and approve**:
  - With a group selected:
    - its changes have a coloured bar in the gutter, and the others are
      dimmed;
    - `n`, `N` and `u` step through its changes only, across files.
  - "Approve group" checks every change in it. Unapprove unchecks them.
  - A group shows done when all its changes are checked, part-done
    otherwise.
  - Ask AI on a group: "Explain this group" and "Ask about this group…",
    given its summary and changes.
  - Mechanical groups are checked without AI. A group the AI marks
    mechanical should hold only changes that are whitespace-only, pure
    renames (the same tokens apart from one identifier) or moved code.
    Any other change in it is flagged on the group ("2 changes here are
    not mechanical") and on the change itself.
- [x] **Phase 3 — Zoom**:
  - `+` and `-` show one level more or less of the tree: from a handful of
    themes down to single behaviours.
  - The selection stays on the group holding the change in focus.
  - The file list, the header and stepping all follow the level shown.
- [x] **Phase 4 — Large pull requests and new pushes**:
  - **Too large for one request:** the AI first describes each file in a
    line or two, in batches, then groups from those descriptions and the
    changes' places.
  - **A new push** offers "Regroup". The old groups stay meanwhile. A
    change gone from the review is dropped from its group; a new one goes
    to "Ungrouped" until regrouped.
  - **Changes tagged by commit** (setting `ai.groups.byCommit`, off): each
    change is sent with the commit that introduced its lines. It's a
    strong hint in a clean history and a misleading one in a messy history
    ("wip", "fix", a squash), hence off by default.

## Built (phase 1)
- `groups/`:
  - `Prompt` names changes `c1`, `c2`, … and gives each its place, the
    unit around it (`in func fetch`) and its diff, cut to
    `ai.groups.maxDiffLines`.
  - `Parse` reads the answer and repairs it as designed.
  - `Place` puts a saved set on a review: changes gone are left out,
    groups left empty dropped, and changes no group holds go to Ungrouped.
  - `ByFolder` makes the groups without an agent.
  - `Read` and `Write` save the groups.
- **Settings:** `ai.groups.prompt` (how to group; the answer's format is
  fixed) and `ai.groups.maxDiffLines` (40).
- **Commit messages:**
  - `session.Commit` gained `Body`.
  - `Range.Messages` writes the messages for an AI: subjects whole, bodies
    sharing what is left of 4 kB.
  - Ask AI's questions and grouping both get them, for the whole range
    even when one commit is picked.
- **The window:**
  - A "By file | By group" row sits above the file list, with a status
    line under it: the grouping under way and its time, how the groups
    were made and what was repaired, or why it failed.
  - Group rows show `[x] 3/4` like files, then the title, indented; ▼ or
    ► on a group of groups opens or closes it.
  - A click selects the group: its path of titles, count and "mechanical,
    the AI says" show above the code, with "AI summary: …" under them. It
    then goes to its first unchecked change.
  - The selection follows the change in focus. When Space, `n` or `u`
    takes it out of the selected group, the group holding it is selected:
    its row (opening the groups above it) and its summary. Within the
    selected group, or a group under it, the selection stays.
  - `g` switches files and groups, and `Shift`+`G` groups by the agent.
    Both are in the command line, as is "Stop grouping" while it runs;
    `Escape` stops it too.
- **Differs from the plan:**
  - **The key** is the range under review, not the head commit, so groups
    outlast a push. Changes new since go to Ungrouped, and those gone are
    left out. This already does phase 4's "A new push" part, except
    offering to regroup.
  - **Groups by folder** are made again on every load, so new files land
    in their folders.
  - **Following the focus** was planned for zoom (phase 3), but is
    needed now: Space and `n` leave the group until phase 2.
  - **Commit messages for a picked commit:** the whole range's are sent,
    as they say what the whole is for.

## Built (phase 2)
- **Stepping in a group:** while a group is selected in By group, `n`, `N`,
  `u`, Space and `x` follow the group's order (its groups in turn) across
  files, wrapping round within it.
  - Once every change in it is checked, Space, `x` and `u` go on to the
    next group with changes left, at the same depth, in the order listed
    ("x done · on to y"). With every change checked, they stay and say so.
  - With no group selected, or By file, stepping is by file as before.
  - The view asks a `Stepper` hook first; `FocusChange` puts a change in
    focus. Clicking a group now focuses its change too, so stepping starts
    from it.
- **Highlighting:** the selected group's changes get a bar in the gutter,
  right of the focus bar, in a colour picked by the group's place in the
  list. The code of other changes fades as checked code does, but their
  backgrounds stay, so they don't read as checked. The view asks an
  `OnGroupMark` hook.
- **Approving:** the header gains "Approve group" (or "Unapprove group"
  once all are checked), "Explain" and "Ask about it…". Approve and
  unapprove are in the command line too. The view's new `CheckChanges`
  checks changes in any file.
- **Ask AI on a group:** the target is the group's title path and change
  count, its summary as a claim to check, and its changes (up to 40), with
  the description and commit messages. "Explain" asks
  `ai.explain.group`, a new setting.
- **Mechanical check** (`groups.Mechanics`), without AI. A change is
  mechanical when it:
  - changes only whitespace or line breaks;
  - renames one name the same way throughout;
  - or moves code: every line it adds is removed elsewhere in the review,
    or every line it removes is added elsewhere.

  In a group the AI marks mechanical (or one inside such a group), a
  change that is none of these is flagged: a red bar instead of the
  group's colour, "· 2 not mechanical!" on the group's row, and "2 changes
  here are not mechanical" in its header.
- **Differs from the plan:**
  - Dimming fades the code only, not the line backgrounds.
  - A flagged change is marked by its bar's colour rather than a message
    on the change.

## Built (phase 3)
- `-` and `+` show one level less or more, typed as characters so any
  keyboard layout works. Deeper groups fold into their group at the level
  shown: its row has no arrow, and its count, header, highlight and
  stepping cover everything in it.
- **The selection:** zooming out selects the group the selected one folds
  into. Zooming in selects the group under it that holds the change in
  focus. Following the focus and moving on to the next group use the
  groups at the level shown.
- "Level 2 of 3 · - +" shows beside By file and By group when the groups
  nest. New groups, by the agent or for another range, show every level;
  a reload keeps the level.
- Zooming in By file switches to By group. Both are in the command line.
- **Differs from the plan:** nothing.

## Built (phase 4)
- **Too large for one prompt** (over `ai.groups.maxPrompt` bytes, 300,000
  by default, about 75,000 tokens): the files are described in batches,
  files whole where they fit and a file too large alone cut, one batch
  after another. Then the changes are grouped from the descriptions and
  their places and units, without diffs. The line under the toggle says
  "describing files, 2 of 5". A batch that fails stops the grouping and
  keeps the groups on show.
- **A new push**, or any reload, keeps the groups: changes gone drop out,
  and new ones go under Ungrouped. The line under the toggle counts them,
  "3 changes new since grouping, under Ungrouped · Shift+G groups again",
  until the next grouping.
- **By commit** (`ai.groups.byCommit`, off): each change is sent with the
  subject of the commit most of its added lines came from, read with
  `git blame` once per file. Only with all of a range of two or more
  commits on show.
- **Differs from the plan:**
  - Batches run one after another, not side by side: simpler to follow
    and stop, slower on a very large review.
  - "Regroup" is offered on the line under the toggle, not as a button.
  - Blame runs as grouping starts, before the agent; a range of many
    files may pause the window briefly.

## Revised after use
- **Grouping waits in a modal**, as fetching and sending do, since its
  result replaces the list: it says how long, what the agent is at, and
  which batch of files it describes. Grouping a large pull request can
  take minutes, so `Enter` sets it aside and gives the window back, the
  progress staying on the line above the list; `Escape` stops it. The
  window comes back by itself when the grouping ends or fails.
- Every modal that waits on work shows a small ghost beside the
  text, looking at it, blinking now and then, its hem fluttering and
  its body rippling.

## Design notes

### What the AI is given
For each change:
- an ID, short and only for this request: `c1`, `c2`, …, mapped back to
  change IDs;
- its place: `path:first-last`;
- the code unit around it, named as Ask AI names it: `func fetch`,
  `type Client`;
- its diff, cut to `ai.groups.maxDiffLines` (default 40), saying so when
  cut.

With them:
- the pull request's title and description;
- the commit messages, oldest first, subjects whole and bodies cut so the
  whole stays under 4 kB. For a range with no pull request they are the
  only description;
- the list of files;
- the instructions.

The description and the commit messages are labelled as the author's
account of intent, not proof of what the code does.

### What it is asked for
```json
{"groups": [
  {"title": "Retry layer for the HTTP client",
   "summary": "Adds retries with backoff around every outgoing request…",
   "groups": [
     {"title": "Backoff policy and its settings", "summary": "…",
      "groups": [
        {"title": "Exponential backoff with jitter", "summary": "…", "changes": ["c3", "c7"]},
        {"title": "New retry.* settings", "summary": "…", "changes": ["c4"]}]},
     {"title": "Wrapping existing calls", "summary": "…", "changes": ["c1", "c2", "c9"]}]}
]}
```
- **The tree:** up to three levels deep. Changes sit only in the deepest
  groups; a group holds either groups or changes. Every change appears
  exactly once.
- **Titles:** at most 60 characters, naming the functionality, not the
  files.
- **Summaries:** two or three sentences, saying what the group does and
  anything a reviewer should look at closely.
- **Order:** groups in the order they are best read: what others build on
  first, tests and mechanical changes (renames, formatting, generated
  code) last.
- **Mechanical:** `"mechanical": true` on a group of renames, formatting,
  moves or generated code. Phase 2 checks that claim.

### Reading the answer
- The JSON is taken from the answer's first `{` to its last `}`, so prose
  or a code fence around it doesn't matter.
- Repairs, each counted and said in the progress line ("3 changes placed
  in Ungrouped"):
  - a change listed twice stays in the first group;
  - an unknown ID is dropped;
  - a change not listed goes to a last group, "Ungrouped";
  - an empty group is dropped;
  - a group holding both groups and changes gets its changes moved to a
    child named after it;
  - deeper than three levels is folded into the third.
- An answer with no JSON, or none of whose IDs are known, fails, keeping
  any earlier groups.

### Without an agent
One level per Go package (or folder, for other files), a group per file
under it, titled by path. That is enough to step and approve by area.

### The By group view
```
By file | By group                            zoom ▸ 2 of 3
▾ Retry layer for the HTTP client           12/31
   ▸ Backoff policy and its settings         8/8   √
   ▸ Wrapping existing calls                 4/23
▾ Configuration loading                       0/9
   ▸ …
  Tests and fixtures                          0/40
  Ungrouped                                   0/2
```
- A group shows checked/total of its changes, √ when all are checked.
- A click selects. A group with children opens and closes on its arrow.
- Selecting shows above the code:
  - the group's title, and its summary (from the AI, marked so);
  - its count, and "Approve group".
- The file view stays available: the toggle switches, keeping checks.

### Highlighting
- The selected group's changes get a bar in the gutter in the group's
  colour, which is picked from the group's place in a fixed palette.
- Other changes' lines are drawn dimmed. Unchanged lines and folds stay as
  they are, so context still reads.
- In split rows, the bar is on the side that changed.

### Saving
- `.git/goreview/groups/<key>.json` holds:
  - the tree, with change IDs;
  - the agent's name, when it was made, and the counts of repairs.
- One file per key; older keys are kept, as they are small.
- "Regroup" replaces the file for the key.

### What the AI may get wrong
Approving checks changes, and every change is in some group, so a mistake
can't hide code. What it can do is steer attention:
- **A change in the wrong group:** mostly harmless.
- **The wrong size:** one huge group, or many tiny ones. Zoom helps only
  within the tree given.
- **A summary of intent, not of code:** "wraps every call" when one call
  isn't wrapped. The summary is marked as the AI's, and the description is
  sent as a claim.
- **A real change filed as mechanical:** the dangerous one. Phase 2's check
  flags it.

## Open questions
1. Should the reviewer be able to correct the AI by hand: "Move to group…",
   "Rename group"? It keeps the map right once a misfile is seen, but
   doesn't prevent the misfile from steering attention first. Left for
   later.

## Decided
- Commit messages are given to the AI: for a range as the description,
  for a pull request after it. Ask AI gets them too.
- Approving a group posts nothing to GitHub beyond what
  `github.markViewed` already does.

## Revision history
- v1 (2026-12-07): draft. Four phases: group and show, step and approve,
  zoom, large pull requests and new pushes.
- v2 (2026-12-07): commit messages given as the author's account (phase
  1); mechanical groups checked without AI (phase 2); changes tagged by
  commit as a setting (phase 4); what the AI may get wrong; question 3
  decided: nothing more on GitHub.
- v3 (2026-12-07): phase 1 built. Groups are kept by range, not head
  commit.
- v4 (2026-12-07): the selected group follows the change in focus.
- v5 (2026-12-07): phase 2 started: stepping in a group.
- v6 (2026-12-08): phase 2 built.
- v7 (2026-12-08): phase 3 built.
- v8 (2026-12-08): phase 4 built.
- v9 (2026-12-08): grouping waits in a modal; Enter sets it aside.
