package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"

	"github.com/wolfgarnet/pixframe"

	"github.com/wolfgarnet/goreview/ask"
	"github.com/wolfgarnet/goreview/codeview"
	"github.com/wolfgarnet/goreview/config"
	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
	"github.com/wolfgarnet/goreview/session"
	"github.com/wolfgarnet/goreview/themes"
)

// memoryNotes keeps notes in memory for the review.
type memoryNotes map[string]string

func (notes memoryNotes) Note(id string) string { return notes[id] }

func (notes memoryNotes) SetNote(id string, note string) error {
	notes[id] = note
	return nil
}

// askApp is just enough of the app to hold a conversation: a review of one
// changed file, the code view, and the Ask panel with agent.
func askApp(t *testing.T, agent ask.Agent) *app {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	face := text.Face(&text.GoTextFace{Source: source, Size: 12})
	file := &diff.File{NewPath: "a.go", OldPath: "a.go", Lines: []diff.Line{
		{Kind: diff.Context, Old: 1, New: 1, Text: "package a"},
		{Kind: diff.Added, New: 2, Text: "var x = 1"},
	}}
	reviewed := review.New([]*diff.File{file})
	reviewed.UseNotes(memoryNotes{})
	result := &app{scale: 1, title: "HEAD"}
	result.startTheme(themes.Dark)
	result.window = &pixframe.Window{Scale: 1}
	result.notices = &result.window.Notices
	result.view = codeview.New(reviewed, face.(*text.GoTextFace), 1, codeview.DefaultSettings)
	result.view.Notices = result.notices
	result.view.ShowFile(0)
	result.right = widget.NewContainer()
	result.loader = &session.Loader{Directory: t.TempDir()}
	result.newAskPanel(&face, agent, nil)
	result.editor = result.newNoteEditor(&face, notePlaceholder, func(string) {})
	result.search = newSearchBar(&face, 1, result.theme, func(string) {}, func(int) {})
	return result
}

// answer submits a question and waits for the agent to finish.
func answer(t *testing.T, application *app, question string) {
	t.Helper()
	application.submitQuestion(question)
	deadline := time.Now().Add(10 * time.Second)
	for application.asker.running {
		require.True(t, time.Now().Before(deadline), "the agent did not finish")
		application.pollAsk()
		time.Sleep(5 * time.Millisecond)
	}
}

// waitForAnswer waits for an answer under way to finish.
func waitForAnswer(t *testing.T, application *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for application.asker.running {
		require.True(t, time.Now().Before(deadline), "the agent did not finish")
		application.pollAsk()
		time.Sleep(5 * time.Millisecond)
	}
}

// echoAgent answers with the prompt it was given, keeping no conversation.
var echoAgent = ask.Agent{Name: "echo", Arguments: func(string) []string { return []string{"sh", "-c", "cat"} }}

func TestAskSendsTheWholeConversationToAnAgentWithoutMemory(t *testing.T) {
	application := askApp(t, echoAgent)
	file := application.view.Review().Files[0]
	application.startAsk(file, 0, "")

	answer(t, application, "Why one?")
	require.Len(t, application.asker.turns, 1)
	first := application.asker.turns[0].Answer
	assert.Contains(t, first, "+var x = 1", "the first prompt carries the change")
	assert.Contains(t, first, "Question:\nWhy one?")

	answer(t, application, "And two?")
	require.Len(t, application.asker.turns, 2)
	second := application.asker.turns[1].Answer
	assert.Contains(t, second, "Question: Why one?\nAnswer: ", "the follow-up resends the conversation")
	assert.Contains(t, second, "New question:\nAnd two?")
	assert.Contains(t, application.asker.area.GetText(), "› And two?")
}

// sessionParser reads "SESSION id" lines as the agent's session.
type sessionParser struct{}

func (sessionParser) Line(line string) []ask.Event {
	if id, ok := strings.CutPrefix(line, "SESSION "); ok {
		return []ask.Event{{Session: id}}
	}
	return []ask.Event{{Text: line + "\n"}}
}

func TestAskFollowsUpInTheAgentsSession(t *testing.T) {
	var sessions []string
	agent := ask.Agent{
		Name: "remembering",
		Arguments: func(session string) []string {
			sessions = append(sessions, session)
			return []string{"sh", "-c", "echo SESSION s1; cat"}
		},
		NewParser: func() ask.Parser { return sessionParser{} },
	}
	application := askApp(t, agent)
	application.startAsk(application.view.Review().Files[0], 0, "")

	answer(t, application, "Why one?")
	answer(t, application, "And two?")

	assert.Equal(t, []string{"", "s1"}, sessions, "the follow-up continues the session")
	assert.Equal(t, "And two?", application.asker.turns[1].Answer, "and sends the question alone")
}

func TestAskSavesTheAnswerAfterTheNote(t *testing.T) {
	agent := ask.Agent{Name: "short", Arguments: func(string) []string { return []string{"sh", "-c", "cat >/dev/null; echo It is fine."} }}
	application := askApp(t, agent)
	reviewed := application.view.Review()
	file := reviewed.Files[0]
	require.NoError(t, reviewed.SetNote(file, 0, "Check this."))
	application.startAsk(file, 0, "")
	answer(t, application, "Is it?")

	application.saveAnswerAsNote()

	assert.Equal(t, "Check this.\n\nIt is fine.", file.Notes[0])
}

func TestAskAboutAnotherChangeStartsAfresh(t *testing.T) {
	application := askApp(t, echoAgent)
	file := application.view.Review().Files[0]
	application.startAsk(file, 0, "")
	answer(t, application, "Why?")
	require.Len(t, application.asker.turns, 1)

	application.startAsk(file, 0, "")
	assert.Len(t, application.asker.turns, 1, "the same change again continues the conversation")

	application.resetAsk()
	assert.Empty(t, application.asker.turns)
	assert.Empty(t, application.asker.area.GetText())
}

func TestAnswersShowAsMarkdown(t *testing.T) {
	agent := ask.Agent{Name: "fixed", Arguments: func(string) []string {
		return []string{"sh", "-c", "cat > /dev/null; printf 'It adds **one** \\140x\\140.'"}
	}}
	application := askApp(t, agent)
	application.startAsk(application.view.Review().Files[0], 0, "")

	answer(t, application, "What is [link]?")
	shown := application.asker.area.GetText()
	assert.Contains(t, shown, "[color="+application.markdownStyle().Strong+"]one[/color]", "the answer's Markdown in colour")
	assert.Contains(t, shown, "[color="+application.markdownStyle().Code+"]x[/color]")
	assert.Contains(t, shown, "› What is [ link]?", "the question as typed, kept from reading as BBCode")
	require.Len(t, application.asker.turns, 1)
	assert.Equal(t, "It adds **one** `x`.", application.asker.turns[0].Answer, "the answer kept as Markdown, to copy and save")
}

// An agent's process group would outlive goreview: quitting kills it,
// helpers included.
func TestStopAgentsKillsTheAgent(t *testing.T) {
	marker := t.TempDir() + "/pid"
	// The helper writes its pid, then outlives the agent unless killed.
	application := askApp(t, ask.Custom([]string{"sh", "-c", "sleep 30 & echo $! > " + marker + "; wait"}))
	application.startAsk(application.view.Review().Files[0], 0, "")
	application.submitQuestion("why?")
	var pid string
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(marker)
		pid = strings.TrimSpace(string(data))
		return err == nil && pid != ""
	}, 5*time.Second, 10*time.Millisecond)

	started := time.Now()
	application.stopAgents()
	assert.Less(t, time.Since(started), stopWait, "it went before the wait ran out")
	// Killed, it may take a moment to be reaped.
	assert.Eventually(t, func() bool { return exec.Command("kill", "-0", pid).Run() != nil },
		time.Second, 10*time.Millisecond, "the helper is gone")
}

// In a pull request's worktree, the agent runs once it is held, and lets go
// when done; a worktree that can't be made is the answer's failure.
func TestRunAgentHoldsTheWorktree(t *testing.T) {
	worktree := t.TempDir()
	tests := []struct {
		name    string
		failure error
	}{
		{name: "held and released"},
		{name: "not made", failure: errors.New("making the pull request's worktree: no space")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			application := askApp(t, ask.Custom([]string{"sh", "-c", "pwd"}))
			holds, releases := 0, 0
			application.navigator = &navigator{root: worktree, hold: func() (func(), error) {
				holds++
				if test.failure != nil {
					return nil, test.failure
				}
				return func() { releases++ }, nil
			}}
			application.startAsk(application.view.Review().Files[0], 0, "")
			answer(t, application, "where?")

			assert.Equal(t, 1, holds)
			if test.failure != nil {
				assert.Equal(t, "no space", strings.TrimPrefix(application.asker.failed, "making the pull request's worktree: "))
				return
			}
			assert.Equal(t, 1, releases, "let go once the agent is done")
			resolved, err := filepath.EvalSymlinks(worktree)
			require.NoError(t, err)
			assert.Equal(t, resolved, strings.TrimSpace(application.lastAnswer()), "run in the worktree")
		})
	}
}

// After a push the worktree waits for an agent reading it, and navigation
// with it: the status line says why.
func TestNavigationSaysItWaits(t *testing.T) {
	application := askApp(t, echoAgent)
	waiting := true
	application.navigator = &navigator{root: t.TempDir(), sources: map[string]*review.File{}, results: make(chan indexResult, 1), waiting: func() bool { return waiting }}

	application.pollIndex()
	assert.Equal(t, navigationWaits, application.view.Status())
	application.navigate(codeview.Request{})
	assert.Contains(t, application.notices.Notice(), navigationWaits, "a click is told too")

	waiting = false
	application.pollIndex()
	assert.Equal(t, "indexing Go code…", application.view.Status(), "the wait is over, the indexing not")

	// The checkout comes to be at the head: no worktree, so no wait.
	waiting = true
	application.pollIndex()
	require.Equal(t, navigationWaits, application.view.Status())
	application.navigator.waiting = nil
	application.pollIndex()
	assert.Equal(t, "indexing Go code…", application.view.Status(), "no worktree to wait for")
	application.navigate(codeview.Request{})
	assert.NotContains(t, application.notices.Notice(), navigationWaits)
}

func TestAskNamesTheDocuments(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	application := askApp(t, echoAgent)
	repository := t.TempDir()
	for name, content := range map[string]string{"README.md": "# a\n", "a.go": "package a\n", "docs/a/spec.md": "# spec\n"} {
		full := filepath.Join(repository, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	output, err := exec.Command("git", "-C", repository, "init", "-q").CombinedOutput()
	require.NoError(t, err, string(output))
	application.navigator = &navigator{root: repository}
	application.settings = config.Default()

	application.startAsk(application.view.Review().Files[0], 0, "")
	answer(t, application, "Why one?")
	prompt := application.asker.turns[0].Answer
	assert.Contains(t, prompt, "- README.md (beside the code asked about)\n")
	assert.NotContains(t, prompt, "docs/a/spec.md", "a is too short a word to name a topic")
	var shown []string
	for _, part := range application.asker.transcript {
		shown = append(shown, part.text)
	}
	assert.Contains(t, shown, "Documents named for the agent to read first:\n  README.md (beside the code asked about)", "the panel says which, under the question")

	application.settings.AI.Docs.Most = 0
	application.resetAsk()
	application.startAsk(application.view.Review().Files[0], 0, "")
	answer(t, application, "Why one?")
	assert.NotContains(t, application.asker.turns[0].Answer, "documentation", "turned off")
}
