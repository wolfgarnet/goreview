package store

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/review"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "checks.json")
	store, err := Open(path)
	require.NoError(t, err)
	store.now = func() time.Time { return time.Date(2026, 12, 6, 9, 30, 15, 500, time.UTC) }

	require.NoError(t, store.Mark("aaa", true))
	require.NoError(t, store.Mark("bbb", true))
	require.NoError(t, store.Mark("bbb", false))

	reopened, err := Open(path)
	require.NoError(t, err)
	assert.True(t, reopened.Reviewed("aaa"))
	assert.False(t, reopened.Reviewed("bbb"))
	assert.Equal(t, time.Date(2026, 12, 6, 9, 30, 15, 0, time.UTC), reopened.reviewed["aaa"])

	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(path), "checks-*.json"))
	require.NoError(t, err)
	assert.Empty(t, leftovers, "temporary files are cleaned up")
}

func TestOpen(t *testing.T) {
	testCases := []struct {
		name     string
		contents *string
		wantErr  bool
	}{
		{name: "missing file is an empty set"},
		{name: "empty document", contents: pointer(`{}`)},
		{name: "corrupt file is refused, not emptied", contents: pointer(`{"version":1,"rev`), wantErr: true},
		{name: "version 1 without notes", contents: pointer(`{"version":1,"reviewed":{"aaa":"2026-12-06T09:30:15Z"}}`)},
		{name: "version 2 with notes", contents: pointer(`{"version":2,"reviewed":{},"notes":{"aaa":"why?"}}`)},
		{name: "version 3 with range notes", contents: pointer(`{"version":3,"reviewed":{},"ranges":[{"id":"r1","path":"a.go","side":"new","first":1,"last":2,"text":"x\ny","note":"why?"}]}`)},
		{name: "current version with records", contents: pointer(`{"version":4,"reviewed":{},"notes":{"aaa":"why?"},"records":{"aaa":{"path":"a.go","where":"a.go:3","diff":"+x"}}}`)},
		{name: "newer format is refused", contents: pointer(`{"version":5,"reviewed":{}}`), wantErr: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "checks.json")
			if testCase.contents != nil {
				require.NoError(t, os.WriteFile(path, []byte(*testCase.contents), 0o644))
			}
			store, err := Open(path)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.NoError(t, store.Mark("zzz", true), "a fresh store can be written")
		})
	}
}

func TestLocateUsesTheCommonGitDirectory(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	runGit(t, repository, "init", "-q")
	runGit(t, repository, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "start")
	worktree := filepath.Join(t.TempDir(), "worktree")
	runGit(t, repository, "worktree", "add", "-q", worktree)

	fromRepository, err := Locate(repository)
	require.NoError(t, err)
	fromWorktree, err := Locate(worktree)
	require.NoError(t, err)

	resolved, err := filepath.EvalSymlinks(repository)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(resolved, ".git", "goreview", "checks.json"), evalDirectory(t, fromRepository))
	assert.Equal(t, evalDirectory(t, fromRepository), evalDirectory(t, fromWorktree), "worktrees share one set of checks")
}

func TestLocateOutsideARepository(t *testing.T) {
	_, err := Locate(t.TempDir())
	assert.Error(t, err)
}

func runGit(t *testing.T, directory string, arguments ...string) {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", directory}, arguments...)...).CombinedOutput()
	require.NoError(t, err, string(output))
}

// evalDirectory resolves symlinks in a path's existing directory part, so
// paths through /tmp symlinks compare equal.
func evalDirectory(t *testing.T, path string) string {
	t.Helper()
	gitDirectory := filepath.Dir(filepath.Dir(path))
	resolved, err := filepath.EvalSymlinks(gitDirectory)
	require.NoError(t, err)
	return filepath.Join(resolved, "goreview", "checks.json")
}

func pointer(value string) *string { return &value }

func TestNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checks.json")
	store, err := Open(path)
	require.NoError(t, err)

	require.NoError(t, store.SetNote("aaa", "why not a map?"))
	require.NoError(t, store.SetNote("bbb", "typo"))
	require.NoError(t, store.SetNote("bbb", ""))

	reopened, err := Open(path)
	require.NoError(t, err)
	assert.Equal(t, "why not a map?", reopened.Note("aaa"))
	assert.Equal(t, "", reopened.Note("bbb"), "an empty note removes it")
	assert.Equal(t, map[string]string{"aaa": "why not a map?"}, reopened.notes)
}

func TestRangeNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goreview", "checks.json")
	store, err := Open(path)
	require.NoError(t, err)
	assert.Empty(t, store.RangeNotes())

	note := review.RangeNote{ID: "r1", Path: "a.go", Side: review.SideNew, First: 3, Last: 4, Text: "x\ny", Note: "Why?"}
	require.NoError(t, store.SetRangeNote(note))
	require.NoError(t, store.SetRangeNote(review.RangeNote{ID: "r2", Path: "b.go", Side: review.SideOld, First: 1, Last: 1, Text: "z", Note: "Gone?"}))
	note.Note = "Why both?"
	require.NoError(t, store.SetRangeNote(note))

	reopened, err := Open(path)
	require.NoError(t, err)
	kept := reopened.RangeNotes()
	require.Len(t, kept, 2, "replaced by id, not added")
	assert.Equal(t, note, kept[0])

	require.NoError(t, reopened.DeleteRangeNote("r1"))
	again, err := Open(path)
	require.NoError(t, err)
	require.Len(t, again.RangeNotes(), 1)
	assert.Equal(t, "r2", again.RangeNotes()[0].ID)
}

func TestNoteRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goreview", "checks.json")
	store, err := Open(path)
	require.NoError(t, err)
	record := review.NoteRecord{Path: "a.go", Where: "a.go:3", Diff: "+x"}
	require.NoError(t, store.SetNoteRecord("aaa", record))
	require.NoError(t, store.SetNoteRecord("bbb", record))
	require.NoError(t, store.SetNoteRecord("bbb", review.NoteRecord{}))

	reopened, err := Open(path)
	require.NoError(t, err)
	assert.Equal(t, map[string]review.NoteRecord{"aaa": record}, reopened.NoteRecords(), "a zero record forgets")
}

// Two goreview windows share one file, as worktrees of a clone do: each
// write keeps what the other wrote, even at the same moment.
func TestTwoStoresKeepEachOthersWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goreview", "checks.json")
	first, err := Open(path)
	require.NoError(t, err)
	second, err := Open(path)
	require.NoError(t, err)

	require.NoError(t, first.Mark("a", true))
	require.NoError(t, second.SetNote("b", "Why?"))
	require.NoError(t, second.Mark("c", true))
	require.NoError(t, first.Mark("a", false))
	assert.True(t, first.Reviewed("c"), "the other's check, read back on writing")

	var group sync.WaitGroup
	// A store belongs to one goroutine, as it does in goreview; several at
	// once are several windows.
	for index := range 20 {
		group.Add(1)
		go func() {
			defer group.Done()
			store, err := Open(path)
			if assert.NoError(t, err) {
				assert.NoError(t, store.Mark(fmt.Sprintf("many%d", index), true))
			}
		}()
	}
	group.Wait()

	reopened, err := Open(path)
	require.NoError(t, err)
	assert.False(t, reopened.Reviewed("a"), "unchecked last")
	assert.True(t, reopened.Reviewed("c"))
	assert.Equal(t, "Why?", reopened.Note("b"))
	for index := range 20 {
		assert.True(t, reopened.Reviewed(fmt.Sprintf("many%d", index)), "many%d", index)
	}
}

func TestMarkMany(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goreview", "checks.json")
	first, err := Open(path)
	require.NoError(t, err)
	second, err := Open(path)
	require.NoError(t, err)

	require.NoError(t, second.Mark("theirs", true))
	require.NoError(t, first.MarkMany([]string{"a", "b", "c"}, true))
	require.NoError(t, first.MarkMany([]string{"a", "c", "missing"}, false))

	reopened, err := Open(path)
	require.NoError(t, err)
	for id, want := range map[string]bool{"a": false, "b": true, "c": false, "missing": false, "theirs": true} {
		assert.Equal(t, want, reopened.Reviewed(id), id)
	}
}
