package session

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/scope"
)

type memoryChecks map[string]bool

func (checks memoryChecks) Reviewed(id string) bool { return checks[id] }

func (checks memoryChecks) MarkMany(ids []string, reviewed bool) error {
	for _, id := range ids {
		if reviewed {
			checks[id] = true
		} else {
			delete(checks, id)
		}
	}
	return nil
}

func git(t *testing.T, directory string, arguments ...string) {
	t.Helper()
	command := append([]string{"-C", directory, "-c", "user.name=t", "-c", "user.email=t@t"}, arguments...)
	output, err := exec.Command("git", command...).CombinedOutput()
	require.NoError(t, err, string(output))
}

func writeLines(t *testing.T, path string, lines ...string) {
	t.Helper()
	contents := ""
	for _, line := range lines {
		contents += line + "\n"
	}
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))
}

func TestReload(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	git(t, repository, "init", "-q")
	file := filepath.Join(repository, "notes.txt")
	writeLines(t, file, "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l")
	git(t, repository, "add", ".")
	git(t, repository, "commit", "-qm", "base")

	writeLines(t, file, "a", "B", "c", "d", "e", "f", "g", "h", "i", "j", "K", "l")
	checks := memoryChecks{}
	loader := &Loader{Directory: repository, Scope: scope.DefaultSettings, Checks: checks}

	first, summary, err := loader.Load(nil)
	require.NoError(t, err)
	require.Len(t, first.Files, 1)
	require.Len(t, first.Files[0].Changes, 2)
	assert.Equal(t, Summary{}, summary)
	assert.NotNil(t, first.Files[0].Keep, "context is shaped on every load")
	require.NoError(t, first.SetChecked(first.Files[0], 0, true))
	require.NoError(t, first.SetChecked(first.Files[0], 1, true))

	// The author reworks the second change and adds a file.
	writeLines(t, file, "a", "B", "c", "d", "e", "f", "g", "h", "i", "j", "KK", "l")
	writeLines(t, filepath.Join(repository, "extra.txt"), "new")
	git(t, repository, "add", "extra.txt")

	second, summary, err := loader.Load(first)
	require.NoError(t, err)
	assert.Equal(t, Summary{Fresh: 2, Gone: 1}, summary)
	require.Len(t, second.Files, 2)
	extra, notes := second.Files[0], second.Files[1]
	assert.Equal(t, "extra.txt", extra.Diff.Path())
	assert.Equal(t, []bool{true}, extra.Fresh)
	assert.Equal(t, []bool{false, true}, notes.Fresh)
	assert.Equal(t, []bool{true, false}, notes.Checked, "the untouched change keeps its check")
}

func TestReloadFailureLeavesNothing(t *testing.T) {
	loader := &Loader{Directory: t.TempDir(), Scope: scope.DefaultSettings}
	reviewed, _, err := loader.Load(nil)
	assert.Error(t, err)
	assert.Nil(t, reviewed)
}

func TestSummaryString(t *testing.T) {
	testCases := []struct {
		summary Summary
		want    string
	}{
		{Summary{}, "Reloaded: nothing changed"},
		{Summary{Fresh: 1}, "Reloaded: 1 new change, 0 gone"},
		{Summary{Fresh: 3, Gone: 2}, "Reloaded: 3 new changes, 2 gone"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.want, func(t *testing.T) {
			assert.Equal(t, testCase.want, testCase.summary.String())
		})
	}
}

func TestNoArgumentsIncludesStagedWork(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	git(t, repository, "init", "-q")
	writeLines(t, filepath.Join(repository, "a.txt"), "a")
	git(t, repository, "add", ".")
	git(t, repository, "commit", "-qm", "base")
	writeLines(t, filepath.Join(repository, "a.txt"), "staged")
	git(t, repository, "add", "a.txt")
	writeLines(t, filepath.Join(repository, "b.txt"), "also staged")
	git(t, repository, "add", "b.txt")

	reviewed, _, err := (&Loader{Directory: repository, Scope: scope.DefaultSettings}).Load(nil)
	require.NoError(t, err)
	assert.Len(t, reviewed.Files, 2)
}

type memoryNotes map[string]string

func (notes memoryNotes) Note(id string) string { return notes[id] }

func (notes memoryNotes) SetNote(id string, note string) error {
	notes[id] = note
	return nil
}

func TestLoadAppliesNotes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	git(t, repository, "init", "-q")
	writeLines(t, filepath.Join(repository, "a.txt"), "a")
	git(t, repository, "add", ".")
	git(t, repository, "commit", "-qm", "base")
	writeLines(t, filepath.Join(repository, "a.txt"), "b")

	notes := memoryNotes{}
	loader := &Loader{Directory: repository, Scope: scope.DefaultSettings, Notes: notes}
	first, _, err := loader.Load(nil)
	require.NoError(t, err)
	require.NoError(t, first.SetNote(first.Files[0], 0, "why b?"))

	second, _, err := loader.Load(first)
	require.NoError(t, err)
	assert.Equal(t, []string{"why b?"}, second.Files[0].Notes)
}
