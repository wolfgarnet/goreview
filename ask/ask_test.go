package ask

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

// feed runs lines through a parser and collects the events.
func feed(parser Parser, lines ...string) []Event {
	var events []Event
	for _, line := range lines {
		events = append(events, parser.Line(line)...)
	}
	return events
}

func TestClaudeParser(t *testing.T) {
	events := feed(Claude.NewParser(),
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"It "}}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"It "},{"type":"tool_use","name":"Read","input":{"file_path":"/repo/x/main.go"}}]}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"works."}}}`,
		`not json`,
		`{"type":"result","subtype":"success","result":"It works.","session_id":"s1"}`,
	)
	assert.Equal(t, []Event{
		{Session: "s1"},
		{Text: "It "},
		{Activity: "read main.go"},
		{Text: "works."},
		{Session: "s1"},
		{Answer: "It works."},
	}, events, "streamed text is not repeated from the assistant message")
}

func TestClaudeParserWithoutStreaming(t *testing.T) {
	events := feed(Claude.NewParser(),
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Whole."}]}}`,
		`{"type":"result","subtype":"error_max_turns","is_error":true,"result":""}`,
	)
	assert.Equal(t, []Event{{Text: "Whole."}, {Error: "error_max_turns"}}, events)
}

func TestCodexParser(t *testing.T) {
	events := feed(Codex.NewParser(),
		`{"type":"thread.started","thread_id":"t1"}`,
		`{"type":"item.started","item":{"type":"command_execution","command":"rg Foo"}}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"First."}}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"Second."}}`,
		`{"type":"turn.failed","error":{"message":"quota"}}`,
	)
	assert.Equal(t, []Event{
		{Session: "t1"},
		{Activity: "running rg Foo"},
		{Text: "First."},
		{Text: "\n\nSecond."},
		{Error: "quota"},
	}, events)
}

func TestGeminiParser(t *testing.T) {
	events := feed(Gemini.NewParser(),
		`{"type":"init","session_id":"g1"}`,
		`{"type":"message","role":"user","content":"the question"}`,
		`{"type":"tool_use","tool_name":"read_file","parameters":{"absolute_path":"/r/a.go"}}`,
		`{"type":"message","role":"assistant","content":"Yes","delta":true}`,
		`{"type":"result","status":"error","error":{"message":"denied"}}`,
	)
	assert.Equal(t, []Event{
		{Session: "g1"},
		{Activity: "read_file a.go"},
		{Text: "Yes"},
		{Error: "denied"},
	}, events, "the user's own message is not part of the answer")
}

func TestArguments(t *testing.T) {
	testCases := []struct {
		name    string
		agent   Agent
		session string
		want    []string
	}{
		{name: "claude first", agent: Claude, want: []string{"claude", "-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--permission-mode", "plan", "--tools", "Read,Grep,Glob", "--allowedTools", "Read,Grep,Glob", "--setting-sources", "user", "--strict-mcp-config"}},
		{name: "claude follow-up resumes", agent: Claude, session: "s", want: []string{"claude", "-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages", "--permission-mode", "plan", "--tools", "Read,Grep,Glob", "--allowedTools", "Read,Grep,Glob", "--setting-sources", "user", "--strict-mcp-config", "--resume", "s"}},
		{name: "codex first", agent: Codex, want: []string{"codex", "exec", "--sandbox", "read-only", "--json", "-"}},
		{name: "codex follow-up: sandbox before resume", agent: Codex, session: "t", want: []string{"codex", "exec", "--sandbox", "read-only", "--json", "resume", "t", "-"}},
		{name: "gemini follow-up", agent: Gemini, session: "g", want: []string{"gemini", "--approval-mode", "plan", "--output-format", "stream-json", "-p", "Answer the code review question given on standard input.", "--resume", "g"}},
		{name: "custom ignores the session", agent: Custom([]string{"/usr/bin/llm", "-m", "x"}), session: "s", want: []string{"/usr/bin/llm", "-m", "x"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, testCase.agent.Arguments(testCase.session))
		})
	}
	assert.Equal(t, "llm", Custom([]string{"/usr/bin/llm"}).Name)
}

func TestChoose(t *testing.T) {
	found := func(names ...string) func(string) (string, error) {
		return func(file string) (string, error) {
			for _, name := range names {
				if name == file {
					return "/bin/" + file, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	testCases := []struct {
		name    string
		agent   string
		command []string
		path    func(string) (string, error)
		want    string
		wantErr bool
	}{
		{name: "the first profile on PATH", path: found("gemini", "codex"), want: "codex"},
		{name: "claude comes first", path: found("gemini", "claude"), want: "claude"},
		{name: "a named profile, found or not", agent: "gemini", path: found(), want: "gemini"},
		{name: "a command wins over everything", agent: "codex", command: []string{"llm"}, path: found("claude"), want: "llm"},
		{name: "an unknown name", agent: "chatgpt", path: found("claude"), wantErr: true},
		{name: "nothing found", path: found(), wantErr: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			agent, err := Choose(testCase.agent, testCase.command, testCase.path)
			if testCase.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.want, agent.Name)
		})
	}
}

// collect drains a run's events.
func collect(events <-chan Event) []Event {
	var all []Event
	for event := range events {
		all = append(all, event)
	}
	return all
}

func shellAgent(t *testing.T, script string) Agent {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	return Custom([]string{"sh", "-c", script})
}

func TestRunStreamsTheAnswerFromStandardInput(t *testing.T) {
	agent := shellAgent(t, `read question; echo "you asked: $question"; echo done`)
	events := collect(Run(context.Background(), agent, t.TempDir(), "", "why?\n"))
	assert.Equal(t, []Event{{Text: "you asked: why?\n"}, {Text: "done\n"}}, events)
}

func TestRunReportsAFailureWithStandardError(t *testing.T) {
	agent := shellAgent(t, `echo "first" >&2; echo "not logged in" >&2; exit 3`)
	events := collect(Run(context.Background(), agent, t.TempDir(), "", ""))
	require.Len(t, events, 1)
	assert.Contains(t, events[0].Error, "exit status 3")
	assert.Contains(t, events[0].Error, "first / not logged in")
}

func TestRunReportsAMissingProgram(t *testing.T) {
	agent := Custom([]string{"no-such-agent-program"})
	events := collect(Run(context.Background(), agent, t.TempDir(), "", ""))
	require.Len(t, events, 1)
	assert.Contains(t, events[0].Error, "cannot start no-such-agent-program")
}

func TestRunStopsWhenCancelled(t *testing.T) {
	agent := shellAgent(t, `echo started; sleep 30`)
	ctx, cancel := context.WithCancel(context.Background())
	events := Run(ctx, agent, t.TempDir(), "", "")
	assert.Equal(t, Event{Text: "started\n"}, <-events)
	cancel()
	done := make(chan []Event)
	go func() { done <- collect(events) }()
	select {
	case rest := <-done:
		assert.Empty(t, rest, "a stop is not reported as a failure")
	case <-time.After(5 * time.Second):
		t.Fatal("the agent was not stopped")
	}
}

// changedFile is a file of twenty lines, line 10 changed, with the view
// keeping lines 5-14 around it.
func changedFile() *review.File {
	file := &diff.File{NewPath: "a.go", OldPath: "a.go"}
	number := 0
	for index := 0; index < 21; index++ {
		switch index {
		case 9:
			file.Lines = append(file.Lines, diff.Line{Kind: diff.Removed, Old: 10, Text: "old line"})
		case 10:
			number++
			file.Lines = append(file.Lines, diff.Line{Kind: diff.Added, New: number, Text: "new line"})
		default:
			number++
			file.Lines = append(file.Lines, diff.Line{Kind: diff.Context, Old: number, New: number, Text: "line"})
		}
	}
	reviewed := review.New([]*diff.File{file}).Files[0]
	reviewed.Keep = []review.Range{{First: 5, Last: 14}, {First: 18, Last: 19}}
	return reviewed
}

func TestChangeContext(t *testing.T) {
	file := changedFile()
	context := ChangeContext(file, 0, "HEAD~1", "picked")

	assert.Contains(t, context.Change, "-old line\n+new line\n")
	lines := strings.Split(strings.TrimSuffix(context.Code, "\n"), "\n")
	assert.Len(t, lines, 9, "the kept range around the change, the removed line left out")
	assert.Equal(t, "    6  line", lines[0])
	assert.Contains(t, context.Code, "   10  new line")
	assert.NotContains(t, context.Code, "old line")

	prompt := FirstPrompt(context, "Is this right?")
	for _, part := range []string{"do not change anything", "Under review: HEAD~1", "+new line", "   10  new line", "selected this text:\npicked", "Question:\nIs this right?"} {
		assert.Contains(t, prompt, part)
	}
}

func TestFollowUpPrompts(t *testing.T) {
	context := ChangeContext(changedFile(), 0, "", "")
	assert.Equal(t, "And then?\n", FollowUpPrompt("And then?"))

	transcript := TranscriptPrompt(context, []Turn{{Question: "Why?", Answer: "Because."}}, "And then?")
	assert.Contains(t, transcript, "+new line", "an agent with no memory gets the change again")
	assert.Contains(t, transcript, "Question: Why?\nAnswer: Because.")
	assert.True(t, strings.HasSuffix(transcript, "New question:\nAnd then?\n"))
}

func TestUnitContext(t *testing.T) {
	file := changedFile()

	context := UnitContext(file, 5, 14, 12, "func sample", "HEAD~1", "")
	assert.Equal(t, "func sample in a.go, lines 6–14", context.Subject)
	assert.False(t, context.Old)
	lines := strings.Split(strings.TrimSuffix(context.Code, "\n"), "\n")
	assert.Len(t, lines, 9, "the new side, the removed line left out")
	assert.Contains(t, context.Code, "   10  new line")
	assert.Contains(t, context.Change, "-old line\n+new line\n", "the change in it goes along")

	prompt := FirstPrompt(context, "What does it do?")
	for _, part := range []string{"The question is about func sample in a.go, lines 6–14.", "Its code, as it is now", "The changes under review in it:", "Question:\nWhat does it do?"} {
		assert.Contains(t, prompt, part)
	}
	assert.NotContains(t, prompt, "The change:\n")

	old := UnitContext(file, 5, 14, 9, "func sample", "", "")
	assert.True(t, old.Old, "asked from a removed line: the old side")
	assert.Contains(t, old.Code, "   10  old line")
	assert.NotContains(t, old.Code, "new line")
	assert.Contains(t, FirstPrompt(old, "?"), "as it was before the changes under review")

	outside := UnitContext(file, 18, 19, 18, "func other", "", "")
	assert.Empty(t, outside.Change, "no changes in it")
	assert.NotContains(t, FirstPrompt(outside, "?"), "changes under review in it")
}

func TestUnitContextIsCapped(t *testing.T) {
	file := &diff.File{NewPath: "big.go", OldPath: "big.go"}
	for number := 1; number <= 1000; number++ {
		file.Lines = append(file.Lines, diff.Line{Kind: diff.Context, Old: number, New: number, Text: "x"})
	}
	reviewed := review.New([]*diff.File{file}).Files[0]
	context := UnitContext(reviewed, 0, 999, 700, "func big", "", "")
	lines := strings.Split(strings.TrimSuffix(context.Code, "\n"), "\n")
	assert.Len(t, lines, maxUnitLines)
	assert.Equal(t, "  501  x", lines[0], "centred on the line asked about")
	assert.Contains(t, context.Subject, "lines 501–900 (cut to the lines around the one asked about)")
}

func TestPullAndThreadsInThePrompt(t *testing.T) {
	context := ChangeContext(changedFile(), 0, "", "")
	assert.NotContains(t, FirstPrompt(context, "?"), "The pull request:", "none outside a pull request")

	context.Pull, context.Threads = "#7 Add x\n\nIt adds x.", "On the line \"x\":\nana: Why?"
	prompt := FirstPrompt(context, "?")
	assert.Contains(t, prompt, "The pull request:\n#7 Add x\n\nIt adds x.\n")
	assert.Contains(t, prompt, "Review threads on it:\nOn the line \"x\":\nana: Why?\n")
	assert.Less(t, strings.Index(prompt, "The pull request:"), strings.Index(prompt, "The change:"), "the pull request first")
}

// A line longer than goreview reads stops the agent with a failure: left
// unread, the agent would block writing, and the answer never end.
func TestRunStopsOnALineTooLong(t *testing.T) {
	previous := maxLine
	maxLine = 1 << 16
	t.Cleanup(func() { maxLine = previous })
	agent := shellAgent(t, `echo short; head -c 200000 /dev/zero | tr '\0' a; echo; sleep 30`)
	done := make(chan []Event)
	go func() { done <- collect(Run(context.Background(), agent, t.TempDir(), "", "")) }()
	select {
	case events := <-done:
		require.Len(t, events, 2)
		assert.Equal(t, Event{Text: "short\n"}, events[0])
		assert.Contains(t, events[1].Error, "reading sh's output: bufio.Scanner: token too long")
	case <-time.After(5 * time.Second):
		t.Fatal("the agent was not stopped")
	}
}
