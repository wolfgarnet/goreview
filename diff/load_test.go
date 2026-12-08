package diff

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func git(t *testing.T, directory string, arguments ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
}

// A textconv driver shows a file as something else: the diff must show the
// file itself, as GitHub does, or notes land on lines it doesn't have.
func TestLoadIgnoresTextconv(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repository := t.TempDir()
	git(t, repository, "init", "-q")
	git(t, repository, "config", "user.email", "a@example.com")
	git(t, repository, "config", "user.name", "a")
	git(t, repository, "config", "diff.shout.textconv", "tr a-z A-Z")
	require.NoError(t, os.WriteFile(filepath.Join(repository, ".gitattributes"), []byte("*.txt diff=shout\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "a.txt"), []byte("one\n"), 0o644))
	git(t, repository, "add", ".")
	git(t, repository, "commit", "-qm", "base")
	require.NoError(t, os.WriteFile(filepath.Join(repository, "a.txt"), []byte("one\ntwo\n"), 0o644))

	files, err := Load(repository, []string{"HEAD"})
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, []Line{
		{Kind: Context, Old: 1, New: 1, Text: "one"},
		{Kind: Added, New: 2, Text: "two"},
	}, files[0].Lines)
}
