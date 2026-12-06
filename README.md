# codereview

Review a git diff file by file: each file shown whole, unchanged code folded
around the changes, and every change checkable as reviewed. Built on
[ebitenui](https://github.com/wolfgarnet/ebitenui) (fork, `pixelmaster` branch).

```bash
go build -o codereview ./cmd/codereview
./codereview -C ../some-repo                 # working tree vs HEAD
./codereview -C ../some-repo master...HEAD   # a branch
./codereview -C ../some-repo HEAD~3          # the last three commits
```

Arguments after the flags go to `git diff` unchanged. `-fontsize` sets the code
size before HiDPI scaling.

| Key | Does |
|---|---|
| `n` / `N` | next / previous change, across files |
| `u` | next unreviewed change |
| `x` / `Enter` | mark the change reviewed and go to the next unreviewed one |
| `Space` | toggle the change in focus |
| `e` | open every fold / close them all |
| `[` / `]` | previous / next file |
| `j` `k`, arrows, PgUp/PgDn, Home/End, wheel | scroll |
| `h` `l`, Shift+wheel | scroll sideways |

Click a change's box to toggle it, a fold to open it, and the scrollbar (one
tick per change, grey once reviewed) to jump.

Checks are saved as you make them, in the reviewed repository's
`.git/codereview/checks.json` (shared by its worktrees, never committed). Each
change is remembered by its content: the file path, its lines, and up to three
unchanged lines either side. After a new commit, changes that are still the
same stay checked even if they moved; changes that differ come back unchecked.
