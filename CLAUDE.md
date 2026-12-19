# goreview

Desktop tool for reviewing git diffs. Shows changed files whole, folds the
rest, and lets the reviewer check changes off. Go, ebiten, and a fork of
ebitenui.

## Commands

```bash
GOWORK=off go build -o goreview ./cmd/goreview
GOWORK=off go test ./...
GOWORK=off go vet ./...
./goreview -C <repo> [git diff arguments]
```

Use `GOWORK=off`: a local `go.work` may point at a sibling `../ebitenui`.

## Layout

```
cmd/goreview/  the app: window, file list, panels, wiring
codeview/      the code view widget: rows, folds, keys, mouse, drawing
diff/          runs and parses git diff
review/        changes, checks and notes per file
scope/         finds the code unit around a change (Go, JSON, brackets, indentation)
session/       loads a review; commit ranges
store/         checks and notes in .git/goreview/
config/        YAML settings, user and repository
export/        notes as Markdown
navigate/      Go definitions and references (go/packages)
ask/           AI agent profiles, runner and prompts
groups/        changes grouped by what they do: prompt, answer, folders
activity/      what a team did: commits per person and period, for charts
github/        pull requests through gh: read, fetch, worktree
browse/        a repository's files at a revision, as a tree, to read
syntax/        highlighting: Go and JSON our own, the rest through chroma
themes/        goreview's colours on top of pixframe/look; the built-in themes
sample.go      embeds goreview.sample.yaml for the settings' comments
docs/          living specs
```

## Dependencies

- The window framework is pixframe (`github.com/wolfgarnet/pixframe`), a
  repository of its own, checked out beside this one. Its `GUIDE.md` and
  `CLAUDE.md` say how to build on it and change it; framework specs live
  there.
- To bump pixframe: push it, then
  `GOWORK=off go get github.com/wolfgarnet/pixframe@<commit>`. To try a
  change before it is pushed, point a local `go.work` at `../pixframe`;
  never commit it. Commands here keep `GOWORK=off`, so what is committed
  builds against what is pinned.
- ebitenui is a fork, pinned by commit with a `replace` in `go.mod`. It
  must match pixframe's `replace`.
- To bump it: push the fork, run
  `GOWORK=off go mod download -json github.com/wolfgarnet/ebitenui@<commit>`,
  and put its `Version` in the `replace` line.

## Conventions

- Standard Go naming. Short lowercase file names.
- Use real words for names. No single letters.
- Receiver names are one word, not one letter.
- Repeat the type on every parameter: `f(a string, b string)`.
- Wrap errors with `fmt.Errorf("context: %w", err)`. Never format an error
  with `%v` or `%s`.
- Comments say why, briefly.
- The project stands alone. Do not name other projects in code or docs.

## Settings

- `goreview.sample.yaml` lists every setting with its default and a short
  comment. Update it whenever a setting is added, removed, renamed or its
  default changes. `config/sample_test.go` fails when it falls behind.

## Testing

- Use testify: `assert`, and `require` when a test cannot go on.
- Prefer table-driven tests with `t.Run`.
- Git tests use a throwaway repository in `t.TempDir()`.
- Never call a real AI agent in a test. Use a fake shell agent.

## UI

- Never launch the window or touch the clipboard. The user checks visuals.
- ebitenui gotchas:
  - A hidden widget still takes space in a grid. Add and remove rows instead.
  - A `List` asks for the height of every entry. Wrap it in
    `widgets.FixedHeight`.
  - A typed character arrives a tick after its key press. Open text inputs
    on key release, or the key's letter lands in the input.
  - Ebiten keys are physical positions. Match characters like `/` and `<`
    with `typed`, so other keyboard layouts work.

## Git

- The main branch is `master`.
- Commit only when the user asks. Push only when asked.
- One-line summary, short body.

## Living specs

- Large work gets a spec in `docs/<topic>/spec.md`: goal, non-goals, phases,
  design notes, open questions, revision history.
- Small work gets no spec and one commit.
- Confirm each phase before starting it.
- After a phase: update the spec, report, and wait for the user to confirm.
  Then commit. One phase is one commit.
- Reports use short labelled bullets: what changed, what differed from the
  plan, what to verify.
