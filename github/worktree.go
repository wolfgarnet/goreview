package github

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Worktree is a detached worktree at a pull request's head, for navigation
// and the AI agent when the reviewer's checkout is elsewhere. It lives in
// goreview's folder in git's common directory and belongs to goreview, so
// it is moved by force.
type Worktree struct {
	Path       string
	repository string
	// mutex keeps a preparation from overlapping the next, as when a
	// reload starts one while the last is still checking out.
	mutex sync.Mutex
	// holders are the agents reading the worktree, at commit held; it is
	// not moved under them. released says one let go.
	holders  int
	held     string
	released *sync.Cond
	// waiting counts the preparations waiting for holders to let go. It is
	// read without the mutex, which a checkout holds for its whole length.
	waiting atomic.Int32
}

// NewWorktree is the worktree for a pull request; folder is goreview's
// folder in git's common directory.
func NewWorktree(repository string, folder string, number int) *Worktree {
	worktree := &Worktree{Path: worktreePath(folder, number), repository: repository}
	worktree.released = sync.NewCond(&worktree.mutex)
	return worktree
}

// Hold makes the worktree ready at a commit, as Prepare does, and keeps it
// there until release is called: an agent reading it would otherwise read
// half one commit, half another. It waits for those holding it at another
// commit to let go.
func (worktree *Worktree) Hold(commit string) (release func(), err error) {
	worktree.mutex.Lock()
	defer worktree.mutex.Unlock()
	if err := worktree.prepare(commit); err != nil {
		return nil, err
	}
	worktree.holders++
	worktree.held = commit
	var once sync.Once
	return func() {
		once.Do(func() {
			worktree.mutex.Lock()
			defer worktree.mutex.Unlock()
			worktree.holders--
			worktree.released.Broadcast()
		})
	}, nil
}

// Waiting says whether a preparation waits for an agent reading the
// worktree at another commit to finish.
func (worktree *Worktree) Waiting() bool {
	return worktree.waiting.Load() > 0
}

func worktreePath(folder string, number int) string {
	return filepath.Join(folder, "pr", strconv.Itoa(number))
}

// Prepare makes the worktree, or moves it, to a commit, once no one holds
// it at another.
func (worktree *Worktree) Prepare(commit string) error {
	worktree.mutex.Lock()
	defer worktree.mutex.Unlock()
	return worktree.prepare(commit)
}

// prepare is Prepare, the mutex held.
func (worktree *Worktree) prepare(commit string) error {
	if worktree.holders > 0 && worktree.held != commit {
		worktree.waiting.Add(1)
		for worktree.holders > 0 && worktree.held != commit {
			worktree.released.Wait()
		}
		worktree.waiting.Add(-1)
	}
	if _, err := os.Stat(filepath.Join(worktree.Path, ".git")); err == nil {
		if AtHead(worktree.Path, commit) {
			return nil
		}
		if _, err := git(worktree.Path, "checkout", "--quiet", "--detach", "--force", commit); err != nil {
			return fmt.Errorf("moving the pull request's worktree: %w", err)
		}
		return nil
	}
	// A folder git forgot, or git still listing a folder that is gone.
	if err := os.RemoveAll(worktree.Path); err != nil {
		return fmt.Errorf("clearing the pull request's worktree: %w", err)
	}
	if _, err := git(worktree.repository, "worktree", "prune"); err != nil {
		return err
	}
	if _, err := git(worktree.repository, "worktree", "add", "--quiet", "--detach", "--force", worktree.Path, commit); err != nil {
		return fmt.Errorf("making the pull request's worktree: %w", err)
	}
	return nil
}

// Prune removes the worktrees and refs of pull requests that are no longer
// open, and reports their numbers. A pull request whose state can't be read
// is kept.
func Prune(client Client, folder string) ([]int, error) {
	numbers, err := fetched(client.Directory, folder)
	if err != nil {
		return nil, err
	}
	var pruned []int
	for _, number := range numbers {
		state, err := client.State(number)
		if errors.Is(err, ErrNoGH) {
			return pruned, err
		}
		if err != nil || state == "OPEN" {
			continue
		}
		path := worktreePath(folder, number)
		if _, err := os.Stat(path); err == nil {
			if _, err := git(client.Directory, "worktree", "remove", "--force", path); err != nil {
				return pruned, err
			}
		}
		refs, err := git(client.Directory, "for-each-ref", "--format=%(refname)", fmt.Sprintf("refs/goreview/pr/%d/", number))
		if err != nil {
			return pruned, err
		}
		for _, ref := range strings.Fields(refs) {
			if _, err := git(client.Directory, "update-ref", "-d", ref); err != nil {
				return pruned, err
			}
		}
		pruned = append(pruned, number)
	}
	return pruned, nil
}

// fetched lists the pull requests with refs or a worktree, in order.
func fetched(directory string, folder string) ([]int, error) {
	seen := map[int]bool{}
	output, err := git(directory, "for-each-ref", "--format=%(refname)", "refs/goreview/pr/")
	if err != nil {
		return nil, err
	}
	for _, ref := range strings.Fields(output) {
		parts := strings.Split(ref, "/")
		if len(parts) == 5 {
			if number, err := strconv.Atoi(parts[3]); err == nil {
				seen[number] = true
			}
		}
	}
	entries, err := os.ReadDir(filepath.Join(folder, "pr"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("listing pull request worktrees: %w", err)
	}
	for _, entry := range entries {
		if number, err := strconv.Atoi(entry.Name()); err == nil && entry.IsDir() {
			seen[number] = true
		}
	}
	numbers := make([]int, 0, len(seen))
	for number := range seen {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	return numbers, nil
}
