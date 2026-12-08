// Package ask puts a reviewer's question about a change to an AI agent's
// command-line tool and streams the answer back. The agent runs read-only in
// the repository, so it can read the code around the change but not alter
// it. Claude Code, Codex and Gemini CLI have built-in profiles; any other
// command that reads a prompt on standard input and prints an answer works
// as a custom agent.
package ask

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Event is something the agent reported while answering.
type Event struct {
	// Text is more of the answer, to append.
	Text string
	// Activity says what the agent is doing, such as reading a file.
	Activity string
	// Session names the conversation, for following up in it.
	Session string
	// Answer is the whole answer, from agents that report it only at the
	// end; it is used when no Text arrived.
	Answer string
	// Error is a failure the agent reported.
	Error string
}

// Parser turns the agent's output, line by line, into events.
type Parser interface {
	Line(line string) []Event
}

// Agent is how to run one agent CLI.
type Agent struct {
	// Name is how the reviewer knows it: claude, codex, gemini, or the
	// custom command's program.
	Name string
	// Arguments is the command line for a question: session is "" for the
	// first, else the conversation to continue.
	Arguments func(session string) []string
	// NewParser reads the agent's output; nil means plain text, all of it
	// the answer.
	NewParser func() Parser
	// Environment are variables set for the agent, "NAME=value", besides
	// goreview's own.
	Environment []string
}

// WithEnvironment is the agent run with variables set, such as the config
// folder that picks which account it signs in with. A value may start
// with ~/ for the home folder and name other variables as $NAME.
func (agent Agent) WithEnvironment(variables map[string]string) Agent {
	names := make([]string, 0, len(variables))
	for name := range variables {
		names = append(names, name)
	}
	sort.Strings(names)
	agent.Environment = nil
	for _, name := range names {
		agent.Environment = append(agent.Environment, name+"="+expandValue(variables[name]))
	}
	return agent
}

// expandValue reads ~/ and $NAME in a variable's value.
func expandValue(value string) string {
	value = os.ExpandEnv(value)
	if home, err := os.UserHomeDir(); err == nil && (value == "~" || strings.HasPrefix(value, "~/")) {
		value = home + value[1:]
	}
	return value
}

// Profiles are the agents with built-in support, in the order they are
// looked for on PATH.
var Profiles = []Agent{Claude, Codex, Gemini}

// readOnlyTools are the only tools Claude may use: reading and searching.
const readOnlyTools = "Read,Grep,Glob"

// Claude runs Claude Code in print mode, in plan mode with only reading
// tools allowed, streaming JSON with partial messages so the answer arrives
// as it is written. A follow-up resumes the session.
//
// The code under review may be a stranger's, and print mode loads project
// settings without asking whether the folder is trusted. So the reading
// tools are the only tools there are (--tools), not just the ones allowed
// without asking (--allowedTools), and only the reviewer's own settings and
// MCP servers load: a project's hooks and servers would run its commands.
var Claude = Agent{
	Name: "claude",
	Arguments: func(session string) []string {
		arguments := []string{
			"claude", "-p",
			"--output-format", "stream-json", "--verbose", "--include-partial-messages",
			"--permission-mode", "plan",
			"--tools", readOnlyTools,
			"--allowedTools", readOnlyTools,
			"--setting-sources", "user",
			"--strict-mcp-config",
		}
		if session != "" {
			arguments = append(arguments, "--resume", session)
		}
		return arguments
	},
	NewParser: func() Parser { return &claudeParser{} },
}

// Codex runs codex exec in its read-only sandbox, the prompt on standard
// input ("-"), events as JSON lines. A follow-up resumes the thread; the
// sandbox flag goes before "resume", as Codex's documentation says.
// Built from the documentation, not tried.
var Codex = Agent{
	Name: "codex",
	Arguments: func(session string) []string {
		arguments := []string{"codex", "exec", "--sandbox", "read-only", "--json"}
		if session != "" {
			arguments = append(arguments, "resume", session)
		}
		return append(arguments, "-")
	},
	NewParser: func() Parser { return &codexParser{} },
}

// Gemini runs Gemini CLI headless in plan (read-only) approval mode,
// streaming JSON. Its -p prompt is short; standard input, which Gemini
// appends to it, carries the question. A follow-up resumes the session.
// Built from the documentation, not tried; plan mode needs a recent version.
// Unlike Claude's, its project settings still load: see
// docs/hardening/spec.md.
var Gemini = Agent{
	Name: "gemini",
	Arguments: func(session string) []string {
		arguments := []string{
			"gemini", "--approval-mode", "plan", "--output-format", "stream-json",
			"-p", "Answer the code review question given on standard input.",
		}
		if session != "" {
			arguments = append(arguments, "--resume", session)
		}
		return arguments
	},
	NewParser: func() Parser { return &geminiParser{} },
}

// Custom is an agent run as command, the prompt on standard input and its
// standard output the answer. It keeps no conversation, so a follow-up
// sends the whole conversation again.
func Custom(command []string) Agent {
	return Agent{
		Name:      filepath.Base(command[0]),
		Arguments: func(string) []string { return command },
	}
}

// ErrNoAgent is returned by Choose when no agent is configured or found.
var ErrNoAgent = errors.New("no AI agent found: install claude, codex or gemini, or set ai.command in the configuration")

// Choose picks the agent: the custom command when there is one, else the
// named profile, else the first profile whose program lookPath finds.
func Choose(name string, command []string, lookPath func(file string) (string, error)) (Agent, error) {
	if len(command) > 0 {
		return Custom(command), nil
	}
	if name != "" {
		for _, profile := range Profiles {
			if profile.Name == name {
				return profile, nil
			}
		}
		return Agent{}, fmt.Errorf("ai.agent is %q; use claude, codex or gemini, or set ai.command", name)
	}
	for _, profile := range Profiles {
		if _, err := lookPath(profile.Name); err == nil {
			return profile, nil
		}
	}
	return Agent{}, ErrNoAgent
}

// plainParser takes every line as answer text.
type plainParser struct{}

func (plainParser) Line(line string) []Event { return []Event{{Text: line + "\n"}} }

// claudeParser reads Claude Code's stream-json: the session from the init
// and result messages, text deltas from partial messages, tool calls as
// activity, and the result's text when nothing streamed.
type claudeParser struct{ streamed bool }

func (parser *claudeParser) Line(line string) []Event {
	var message struct {
		Type      string `json:"type"`
		Subtype   string `json:"subtype"`
		SessionID string `json:"session_id"`
		Result    string `json:"result"`
		IsError   bool   `json:"is_error"`
		Event     struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
		} `json:"event"`
		Message struct {
			Content []struct {
				Type  string          `json:"type"`
				Text  string          `json:"text"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal([]byte(line), &message) != nil {
		return nil
	}
	var events []Event
	if message.SessionID != "" {
		events = append(events, Event{Session: message.SessionID})
	}
	switch message.Type {
	case "stream_event":
		if message.Event.Type == "content_block_delta" && message.Event.Delta.Type == "text_delta" {
			parser.streamed = true
			events = append(events, Event{Text: message.Event.Delta.Text})
		}
	case "assistant":
		for _, block := range message.Message.Content {
			switch {
			case block.Type == "tool_use":
				events = append(events, Event{Activity: describeTool(block.Name, block.Input)})
			case block.Type == "text" && !parser.streamed:
				events = append(events, Event{Text: block.Text})
			}
		}
	case "result":
		if message.IsError {
			events = append(events, Event{Error: firstNonEmpty(message.Result, message.Subtype)})
		} else {
			events = append(events, Event{Answer: message.Result})
		}
	}
	return events
}

// codexParser reads codex exec --json: the thread id, agent messages as
// they complete, other items as activity, and failures.
type codexParser struct{ messages int }

func (parser *codexParser) Line(line string) []Event {
	var message struct {
		Type     string `json:"type"`
		ThreadID string `json:"thread_id"`
		Message  string `json:"message"`
		Error    struct {
			Message string `json:"message"`
		} `json:"error"`
		Item struct {
			Type    string `json:"type"`
			Text    string `json:"text"`
			Command string `json:"command"`
		} `json:"item"`
	}
	if json.Unmarshal([]byte(line), &message) != nil {
		return nil
	}
	switch message.Type {
	case "thread.started":
		return []Event{{Session: message.ThreadID}}
	case "item.started":
		if message.Item.Command != "" {
			return []Event{{Activity: "running " + message.Item.Command}}
		}
		if message.Item.Type != "" && message.Item.Type != "agent_message" {
			return []Event{{Activity: strings.ReplaceAll(message.Item.Type, "_", " ")}}
		}
	case "item.completed":
		if message.Item.Type == "agent_message" && message.Item.Text != "" {
			text := message.Item.Text
			if parser.messages > 0 {
				text = "\n\n" + text
			}
			parser.messages++
			return []Event{{Text: text}}
		}
	case "turn.failed":
		return []Event{{Error: firstNonEmpty(message.Error.Message, "the turn failed")}}
	case "error":
		return []Event{{Error: firstNonEmpty(message.Message, message.Error.Message, "error")}}
	}
	return nil
}

// geminiParser reads Gemini CLI's stream-json: the session from init,
// assistant message deltas, tool calls as activity, and errors.
type geminiParser struct{}

func (geminiParser) Line(line string) []Event {
	var message struct {
		Type       string          `json:"type"`
		SessionID  string          `json:"session_id"`
		Role       string          `json:"role"`
		Content    string          `json:"content"`
		ToolName   string          `json:"tool_name"`
		Parameters json.RawMessage `json:"parameters"`
		Status     string          `json:"status"`
		Message    string          `json:"message"`
		Error      struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(line), &message) != nil {
		return nil
	}
	var events []Event
	if message.SessionID != "" {
		events = append(events, Event{Session: message.SessionID})
	}
	switch message.Type {
	case "message":
		if message.Role == "assistant" && message.Content != "" {
			events = append(events, Event{Text: message.Content})
		}
	case "tool_use":
		events = append(events, Event{Activity: describeTool(message.ToolName, message.Parameters)})
	case "error":
		events = append(events, Event{Error: firstNonEmpty(message.Message, message.Error.Message, "error")})
	case "result":
		if message.Status == "error" {
			events = append(events, Event{Error: firstNonEmpty(message.Error.Message, "the agent failed")})
		}
	}
	return events
}

// describeTool says what a tool call does, naming the file or pattern it
// works on when its input has one.
func describeTool(name string, input json.RawMessage) string {
	var fields map[string]any
	_ = json.Unmarshal(input, &fields)
	for _, key := range []string{"file_path", "path", "absolute_path", "pattern", "query", "command"} {
		if value, ok := fields[key].(string); ok && value != "" {
			if strings.Contains(key, "path") {
				value = filepath.Base(value)
			}
			return strings.ToLower(name) + " " + value
		}
	}
	return strings.ToLower(name)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
