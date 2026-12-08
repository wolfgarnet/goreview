# Hardening — Living Spec

## Goal
Make goreview safe to point at code written by others, and trustworthy
when it writes to GitHub or to its own files. A review of the whole tool
found that content in the repository, or in a pull request, can make
goreview run commands, that GitHub can be told more than the reviewer
meant, and that checks and notes can be lost. This spec fixes those
findings, phase by phase.

## Non-goals
- New features. Every phase keeps behaviour as it is, except where the
  behaviour is the finding.
- Sandboxing agents goreview doesn't know. A custom `ai.command` is the
  reviewer's own program, run as they configured it.
- Splitting the `app` type or the large files. That is worth doing, but
  it's a refactor of its own.

## Assumptions & constraints
- A pull request's code, description, commits and threads are untrusted.
  So is the repository's shared `.goreview.yaml`: anyone with a branch can
  change it.
- The agent runs where the code under review is: the checkout, or the pull
  request's worktree. In the worktree, every file is the author's.
- Claude Code skips its workspace-trust prompt in print mode (`-p`), so
  project settings, including hooks and MCP servers, load without asking.
- Codex runs in its own read-only OS sandbox. Its project config loads only
  for folders the reviewer trusted.

## Phases
1. **Agents and settings can't run the author's code.**
   - Claude runs with `--tools Read,Grep,Glob`, so it has no other tools,
     and with `--setting-sources user --strict-mcp-config`, so the
     project's settings, hooks and MCP servers don't load.
   - The repository's shared file may not set `ai.agent`, `ai.command` or
     `ai.environment`. A file that does is refused when it loads, saying
     where to put the setting instead.
   - Quitting stops any agent still running, and waits briefly for it to
     go.
2. **GitHub is told only what the reviewer meant.**
   - The send panel starts at "comment" each time it opens. Approve and
     request changes take a second Enter to confirm. An approval with
     nothing in it still goes, but only once confirmed.
   - Files are marked viewed on GitHub only when the whole pull request is
     on show: not with one commit picked, and not for a pull request only
     detected for a local diff.
   - Marks for one file go to GitHub in order: one at a time, the last
     wish winning.
   - The diff is read without textconv, so lines are numbered as GitHub
     numbers them.
3. **Checks, notes and answers stay intact.**
   - The checks file is locked while it is read and written, and every
     write merges with what is on disk, so two goreview windows don't
     overwrite each other.
   - Two changes in one file that read the same get identities of their
     own.
   - An agent's output line that is too long stops the agent and says so,
     rather than hanging.
   - The agent waits for the pull request's worktree to be ready, and the
     worktree isn't moved while an agent is reading it.
   - A setting the shared file has but this build doesn't know is a
     warning, not a reason to exit.
   - All of goreview's files are written through one atomic-write helper.
4. **Cleanup.**
   - The `github` package doc says what it writes.
   - Error wrapping follows CLAUDE.md (`errors.As`, `%w`).
   - Fix the misplaced doc comments.
   - File names are cut by character, not byte, and can't inject BBCode.
   - The discussion reads the newest comments.
   - Grouping answers are parsed from the JSON object that decodes.

## Built
- **Phase 1:**
  - `ask.Claude` adds `--tools Read,Grep,Glob`, `--setting-sources user`
    and `--strict-mcp-config`. The Gemini profile now says, in its doc
    comment and in the README, that its project settings still load.
  - `config.Load` takes `[]Layer`. `decodeLayer` refuses `ai.agent`,
    `ai.command` and `ai.environment` in the `Shared` layer. `Load`,
    `Layer.Read` (the settings page) and `Set`/`Remove` (its writes) all
    use it.
  - `config.Files` is gone: nothing but its tests used it, and the layers
    say more.
  - `app.stopAgents` cancels the answer and the grouping under way, then
    waits for their events to close, at most two seconds. `main` calls it
    once `RunGame` returns, so it covers Escape, the quit command and the
    window's close button alike.
  - README and `goreview.sample.yaml` say which file may set what.
- **Phase 2:**
  - The send panel sets the kind to comment on every open. `sendPanel.armed`
    holds the message a verdict was asked to send with. Enter again with
    that message sends it. An edit, a change of kind, or reopening disarms
    it, and the title says which.
  - The second Enter counts only after Enter was let go: the message box
    repeats a held key, and a repeat confirmed the verdict on its own.
    `sendPanel.held` is set on arming and cleared by the panel's update.
  - `viewMarks` replaces the per-mark goroutines: `want` and `sent` by
    path, a queue, and one mark on its way. A failed mark is reported and
    taken as not made. Switching pull requests starts the marks afresh;
    before, they carried over to the next pull request's files.
  - `syncViewed` does nothing for a detected pull request or with a commit
    picked (`loader.Selected`).
  - `diff.Load` passes `--no-textconv`.
- **Phase 3:**
  - `atomicfile.Write` writes through a temporary file of its own, synced
    before the rename. The checks, recent entries, posted notes, groups,
    settings and the notes export all use it. Before, posted notes were
    written in place, and groups and settings used a fixed `.tmp` name.
  - `store.update` takes a `flock` on `checks.json.lock`, reads the file
    again, makes the one change there, and writes it only if it changed;
    the store then holds what is on disk. Without `flock` (not Unix) it
    still re-reads, with no lock.
  - Checking a whole file, or a group's changes in a file, records them
    in one write (`Store.MarkMany`, `Review.SetCheckedMany`): each write
    locks, reads and syncs the file, about 2.5 ms, so 300 changes checked
    one at a time froze the window for most of a second. A change whose
    check can't be saved no longer stops the rest from being checked on
    screen, as a single check never did.
  - A change that reads the same as an earlier one in its file, context
    and all, gets `again(id, count)`. The first keeps the plain identity,
    so checks saved before stay.
  - `ask.Run` checks the scanner's error: it reports it and kills the
    agent, which no longer hangs.
  - `github.Worktree.Hold` makes the worktree ready at a commit and keeps
    it there until released; `Prepare` waits for holders at another commit.
    The app's `runAgent`, used for questions and grouping, holds it in the
    background while the agent runs. `agentDirectory`, which fell back to
    the checkout while the worktree was missing, is gone.
  - `config.Load` returns a `Report`: the files read and the warnings. An
    unknown key in the shared file is a warning, shown in the footer and
    on standard error; the refused agent settings are still checked
    behind it.
- **Phase 4:**
  - The `github` package doc lists what it writes.
  - Errors are no longer formatted with `%v`; `diff.Load` and
    `store.Locate` use `errors.As` and keep the error wrapped; the diff's
    read error and `navigate.Load`'s are wrapped with context.
  - `newButton`'s doubled doc comment is one; `fileLabel`'s sits on it
    again, not on `fileBox`.
  - `fileLabel` counts and cuts paths in characters. File paths, group
    titles and commit subjects are escaped in the lists that read colour
    tags.
  - The discussion reads the latest 100 comments and reviews; threads are
    still read from the first, as they sit on the code. The panel's title
    says which.
  - `groups.decodeAnswer` tries each JSON object in the answer in turn
    and reads the one with its key, for groups and for file descriptions.

- **Loose ends:**
  - The shared file may not turn on `github.markViewed`: a branch could
    otherwise make every reviewer's goreview write viewed marks to GitHub.
    Turning it off there is still allowed.
  - When a push moves the pull request's worktree while an agent reads it,
    the move, and the index with it, waits for the agent. The status line
    and a Ctrl+click now say so. `Worktree.Waiting` reads a counter, not
    the mutex, which a checkout holds throughout.
  - `pickerEntry.text` has one doc comment again, below its type.
  - The wait's status clears when no worktree is in use any more: before,
    a switch to a pull request checked out at its head left it, and a
    Ctrl+click said navigation waited for an agent.

## Design notes
- The shared file is checked by what it sets once decoded, not by the keys
  it spells. A YAML anchor or merge key can't slip a setting past the
  check.
- `config.Load` takes the layers rather than file names, so it knows which
  file is the shared one. The settings page's writes are checked the same
  way, so it can't write a refused setting into the shared file.
- Claude keeps `--allowedTools` beside `--tools`: `--tools` says what
  exists, `--allowedTools` that it runs without asking.

## Open questions
- **Gemini.** Its workspace `.gemini/settings.json` can define MCP servers
  and hooks. Its docs disagree on whether folder trust is on by default,
  and no flag ignores workspace settings. In a folder it doesn't trust, a
  headless run exits with an error. The docs also say leaving plan mode
  headless switches to YOLO mode. Until this is tried on a real install,
  the Gemini profile stays as it is, and the spec says it isn't hardened.

- **GitHub's hunks.** A reviewer's `diff.algorithm` can draw hunks other
  than GitHub's, and GitHub then refuses the whole review (422) when one
  comment's line isn't in its diff. It's rare, and GitHub's algorithm isn't
  documented. Pinning one, or retrying with the refused comments moved into
  the message, is open.

## Decisions
- A shared file that sets a refused key is an error, not a warning. The
  settings are strict elsewhere too, and a silently ignored setting would
  leave the team wondering why it does nothing.

## Revision history
- v1 (2026-12-08): goal, phases and design, from a review of the whole
  tool.
- v2 (2026-12-08): phase 1 built.
- v3 (2026-12-08): phase 2 built.
- v4 (2026-12-08): phase 3 built.
- v5 (2026-12-08): phase 4 built; the hardening is done, but for the open
  questions.
- v6 (2026-12-08): a held Enter no longer confirms a verdict.
- v7 (2026-12-08): many checks recorded in one write.
- v8 (2026-12-08): the shared file can't turn on github.markViewed.
- v9 (2026-12-08): navigation says when it waits for an agent.
- v10 (2026-12-08): the wait's status clears without a worktree.
